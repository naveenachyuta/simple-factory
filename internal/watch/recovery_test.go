package watch

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestACrashAfterOpeningAPRIsRecoveredEvenWhenTheIssueDisappears(t *testing.T) {
	const url = "https://example/pr/1"
	src := &fakeSource{prStates: map[string]string{url: "MERGED"}}
	w := newWatcher(t, src, nil)
	at := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	prev := Entry{Attempts: 1, LabeledAt: at, Problems: []string{"attempt 1: stopped"}}
	if err := w.Store.Begin(1, prev, "gh-1", "plan_draft"); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(w.Store.path)
	if err != nil {
		t.Fatal(err)
	}
	w.Store = store
	w.OpenedPR = func(slug string) (string, error) {
		if slug != "gh-1" {
			t.Fatalf("recovered wrong slug: %s", slug)
		}
		return url, nil
	}
	cleaned := 0
	w.Cleanup = func(context.Context, string) error { cleaned++; return nil }
	for range 2 {
		if err := w.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	e, _ := store.Get(1)
	if e.InFlight || e.Attempts != 2 || !e.LabeledAt.Equal(at) || e.Status != StatusPRMerged || e.PRURL != url || cleaned != 1 {
		t.Fatalf("recovered entry: %+v, cleanups: %d", e, cleaned)
	}
	if c := src.comments[1]; len(c) != 2 || !strings.Contains(c[0], "attempt 1: stopped") || !strings.Contains(c[1], "was merged") {
		t.Errorf("expected one recovered PR announcement and one merge: %q", c)
	}
}

func TestAnExhaustedRunFinishedByHandIsReconciledBeforeConsideringTheLabel(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 1}}, trusted: map[int]bool{1: true}}
	w := newWatcher(t, src, nil)
	if err := w.Store.Put(1, Entry{Slug: "gh-1", Attempts: 2, Status: "review_approved"}); err != nil {
		t.Fatal(err)
	}
	w.OpenedPR = func(string) (string, error) { return "https://example/pr/1", nil }
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e, _ := w.Store.Get(1); e.Attempts != 2 || e.Status != StatusPROpened || src.checks != 0 {
		t.Fatalf("manual completion must not consume another attempt: %+v", e)
	}
}

func TestAFailedCheckpointStopsTheTickWithoutCountingOrCommenting(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 1}}, trusted: map[int]bool{1: true}}
	fail := errors.New("disk full")
	w := newWatcher(t, src, func(context.Context, Issue, Entry) Outcome {
		return Outcome{Slug: "gh-1", CheckpointErr: fail}
	})
	if err := w.Tick(context.Background()); !errors.Is(err, fail) {
		t.Fatalf("checkpoint error: %v", err)
	}
	if _, ok := w.Store.Get(1); ok || len(src.comments) != 0 {
		t.Fatal("a failed checkpoint is not an agent failure")
	}
}

func TestARelabelAfterClosureSurvivesATrustOutageWithoutAnotherIssueChange(t *testing.T) {
	for _, state := range []string{"MERGED", "CLOSED"} {
		t.Run(state, func(t *testing.T) {
			// All events predate this poll. The relabel followed closure between polls.
			closed := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
			label := closed.Add(time.Second)
			src := &fakeSource{
				issues: []Issue{{Number: 1, UpdatedAt: label}}, trusted: map[int]bool{1: true},
				prStates: map[string]string{"old": state}, closedAt: closed,
				labeled: map[int]time.Time{1: label}, trustErr: errors.New("outage"),
			}
			w := newWatcher(t, src, func(_ context.Context, _ Issue, prev Entry) Outcome {
				if prev.Slug != "" || prev.Attempts != 0 || !prev.LabeledAt.Equal(label) {
					t.Fatalf("fresh run: %+v", prev)
				}
				return Outcome{Slug: "new", Status: StatusPROpened, PRURL: "new"}
			})
			if err := w.Store.Put(1, Entry{Slug: "old", Status: StatusPROpened, PRURL: "old", Attempts: 2}); err != nil {
				t.Fatal(err)
			}
			if err := w.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if e, _ := w.Store.Get(1); e.Slug != "old" || !e.PRClosedAt.Equal(closed) || e.Attempts != 2 {
				t.Fatalf("unverified label changed old run: %+v", e)
			}
			src.trustErr = nil
			if err := w.Tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if e, _ := w.Store.Get(1); e.Slug != "new" || e.Attempts != 1 || src.checks != 2 {
				t.Fatalf("request lost: %+v after %d trust checks", e, src.checks)
			}
		})
	}
}

func TestADeniedRelabelDoesNotMaskALaterTrustedRequest(t *testing.T) {
	at := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	src := &fakeSource{
		issues: []Issue{{Number: 1, UpdatedAt: at}}, trusted: map[int]bool{},
		labeled: map[int]time.Time{1: at},
	}
	w := newWatcher(t, src, prOpened("new"))
	if err := w.Store.Put(1, Entry{Slug: "old", LabeledAt: at.Add(-time.Minute), Attempts: 2}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := w.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if e, _ := w.Store.Get(1); e.Slug != "old" || src.checks != 1 {
		t.Fatalf("untrusted relabel: %+v, trust checks: %d", e, src.checks)
	}
	src.trusted[1] = true
	src.labeled[1] = at.Add(time.Minute)
	src.issues[0].UpdatedAt = src.labeled[1]
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e, _ := w.Store.Get(1); e.Slug != "new" || src.checks != 2 {
		t.Fatalf("trusted relabel: %+v, trust checks: %d", e, src.checks)
	}
}

func TestServerEventLookupFailureNeverSeedsTheBaselineWithLocalTime(t *testing.T) {
	at := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	src := &fakeSource{
		issues: []Issue{{Number: 1, UpdatedAt: at.Add(time.Minute)}}, trusted: map[int]bool{1: true},
		labeled: map[int]time.Time{1: at}, labelErr: errors.New("outage"),
	}
	w := newWatcher(t, src, prOpened("new"))
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.Store.Get(1); ok {
		t.Fatal("a failed lookup must not create an entry with a local baseline")
	}
	src.labelErr = nil
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e, _ := w.Store.Get(1); !e.LabeledAt.Equal(at) {
		t.Fatalf("expected the actual label event, got %+v", e)
	}
}

func TestPublicGitHubOverridesAnInheritedEnterpriseHost(t *testing.T) {
	t.Setenv("GH_HOST", "github.example.com")
	for _, host := range []string{"", "github.com"} {
		g, err := NewGitHub(host, "o", "r", "agent", nil)
		if err != nil {
			t.Fatal(err)
		}
		if env := g.env(); len(env) != 1 || env[0] != "GH_HOST=github.com" {
			t.Errorf("public host %q: %v", host, env)
		}
	}
}
