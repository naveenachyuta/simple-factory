package watch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSource stands in for GitHub.
type fakeSource struct {
	issues   []Issue
	trusted  map[int]bool
	trustErr error
	checks   int
	comments map[int][]string
	prStates map[string]string
	closedAt time.Time
	prChecks int
	labeled  map[int]time.Time
	labelErr error
	// labelReads counts LabeledAt calls per issue.
	labelReads map[int]int
}

func (f *fakeSource) LabeledAt(_ context.Context, i Issue) (time.Time, error) {
	if f.labelReads == nil {
		f.labelReads = map[int]int{}
	}
	f.labelReads[i.Number]++
	return f.labeled[i.Number], f.labelErr
}

func (f *fakeSource) List(context.Context) ([]Issue, error) { return f.issues, nil }
func (f *fakeSource) Trusted(_ context.Context, i Issue) (bool, string, error) {
	f.checks++
	if f.trustErr != nil {
		return false, "", f.trustErr
	}
	return f.trusted[i.Number], "no write access", nil
}
func (f *fakeSource) Comment(_ context.Context, i Issue, body string) error {
	if f.comments == nil {
		f.comments = map[int][]string{}
	}
	f.comments[i.Number] = append(f.comments[i.Number], body)
	return nil
}

func (f *fakeSource) PRState(_ context.Context, url string) (string, time.Time, error) {
	f.prChecks++
	if s, ok := f.prStates[url]; ok {
		return s, f.closedAt, nil
	}
	return "OPEN", time.Time{}, nil
}

func newWatcher(t *testing.T, src *fakeSource, h Handler) *Watcher {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "watch-state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &Watcher{Source: src, Store: store, Handle: h, MaxAttempts: 2, PausedPath: filepath.Join(t.TempDir(), "paused")}
}

func prOpened(slug string) Handler {
	return func(_ context.Context, i Issue, _ Entry) Outcome {
		return Outcome{Slug: slug, Status: StatusPROpened, PRURL: "https://example/pr/1"}
	}
}

func TestATrustedIssueIsDrivenAndCommentedOn(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 7, Title: "add a thing"}}, trusted: map[int]bool{7: true}}
	w := newWatcher(t, src, prOpened("gh-7"))
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	e, ok := w.Store.Get(7)
	if !ok || e.Status != StatusPROpened || e.Slug != "gh-7" || e.Attempts != 1 {
		t.Errorf("entry = %+v, %v", e, ok)
	}
	if c := src.comments[7]; len(c) != 1 || !strings.Contains(c[0], "https://example/pr/1") || !strings.Contains(c[0], "review and merge") {
		t.Errorf("comment = %q", c)
	}
}

func TestAnIssueLabelledByAnUntrustedPersonIsIgnored(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 8}}, trusted: map[int]bool{}}
	called := false
	w := newWatcher(t, src, func(context.Context, Issue, Entry) Outcome { called = true; return Outcome{} })
	for i := 0; i < 3; i++ {
		if err := w.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if called {
		t.Fatal("an untrusted issue must never reach the agent")
	}
	if src.checks != 1 {
		t.Errorf("an ignored issue should be checked once, not on every tick: %d checks", src.checks)
	}
	if len(src.comments[8]) != 0 {
		t.Error("the watcher should not talk to people it ignores")
	}
}

func TestATrustCheckThatFailsIsRetriedNextTick(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 9}}, trusted: map[int]bool{9: true}, trustErr: errors.New("network down")}
	called := 0
	w := newWatcher(t, src, func(context.Context, Issue, Entry) Outcome {
		called++
		return Outcome{Slug: "s", Status: StatusPROpened}
	})
	_ = w.Tick(context.Background())
	if called != 0 {
		t.Fatal("an issue whose trust could not be checked must not run")
	}
	src.trustErr = nil
	_ = w.Tick(context.Background())
	if called != 1 {
		t.Errorf("after the outage the issue should run once, ran %d times", called)
	}
}

func TestAFinishedIssueIsNeverStartedAgain(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 1}}, trusted: map[int]bool{1: true}}
	runs := 0
	w := newWatcher(t, src, func(context.Context, Issue, Entry) Outcome {
		runs++
		return Outcome{Slug: "s", Status: StatusPROpened}
	})
	for i := 0; i < 3; i++ {
		_ = w.Tick(context.Background())
	}
	if runs != 1 {
		t.Errorf("a finished issue ran %d times", runs)
	}
}

func TestAStoppedRunIsResumedUntilTheAttemptsRunOut(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 2}}, trusted: map[int]bool{2: true}}
	var prevSlugs []string
	w := newWatcher(t, src, func(_ context.Context, _ Issue, prev Entry) Outcome {
		prevSlugs = append(prevSlugs, prev.Slug)
		return Outcome{Slug: "gh-2", Status: "plan_draft", Note: "the agent timed out"}
	})
	for i := 0; i < 4; i++ {
		_ = w.Tick(context.Background())
	}
	if len(prevSlugs) != 2 {
		t.Fatalf("with 2 attempts the issue should run twice, ran %d times", len(prevSlugs))
	}
	if prevSlugs[0] != "" || prevSlugs[1] != "gh-2" {
		t.Errorf("the second attempt must resume the first run, got previous slugs %q", prevSlugs)
	}
	c := src.comments[2]
	if len(c) != 2 || !strings.Contains(c[0], "will be tried again") || !strings.Contains(c[1], "will not be tried again") {
		t.Errorf("comments = %q", c)
	}
	if !strings.Contains(c[0], "the agent timed out") {
		t.Errorf("the comment should say why: %q", c[0])
	}
}

func TestTheLogSaysWhereEachAttemptEndedAndWhatHappensNext(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 2, Title: "add a thing"}}, trusted: map[int]bool{2: true}}
	w := newWatcher(t, src, func(context.Context, Issue, Entry) Outcome {
		return Outcome{Slug: "gh-2", Status: "plan_draft", Note: "the agent timed out"}
	})
	var lines []string
	w.Log = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	_ = w.Tick(context.Background())
	_ = w.Tick(context.Background())
	all := strings.Join(lines, "\n")
	for _, want := range []string{
		"#2: stopped at plan_draft", "attempt 1 of 2, will try again at the next check", "the agent timed out",
		"(continuing run gh-2 from plan_draft)", "attempt 2 of 2, will not try again",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("log missing %q:\n%s", want, all)
		}
	}
}

func TestEveryCheckSaysWhatItFoundAndWhyItSkipsIssues(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 4}, {Number: 2}, {Number: 9}}, trusted: map[int]bool{2: true}}
	w := newWatcher(t, src, prOpened("gh-2"))
	w.Label = "agent"
	if err := w.Store.Put(4, Entry{Slug: "gh-4", Status: "code_draft", Attempts: 2}); err != nil {
		t.Fatal(err)
	}
	var lines []string
	w.Log = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	_ = w.Tick(context.Background())
	first := strings.Join(lines, "\n")
	for _, want := range []string{
		`found 3 open issues with label "agent": #2, #4, #9`,
		"#4: nothing to do: gave up after 2 attempts, stopped at code_draft",
		"#9: ignored: no write access",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("first check missing %q:\n%s", want, first)
		}
	}
	if strings.Contains(first, "no new runs started this check") {
		t.Errorf("#2 was started, so the check started a run:\n%s", first)
	}

	lines = nil
	_ = w.Tick(context.Background())
	second := strings.Join(lines, "\n")
	for _, want := range []string{
		"#2: nothing to do: draft PR https://example/pr/1 is waiting for review",
		"#9: nothing to do: ignored: no write access",
		"no new runs started this check",
	} {
		if !strings.Contains(second, want) {
			t.Errorf("second check missing %q:\n%s", want, second)
		}
	}

	lines = nil
	src.issues = nil
	_ = w.Tick(context.Background())
	if got := strings.Join(lines, "\n"); !strings.Contains(got, `found no open issues with label "agent"`) || !strings.Contains(got, "no new runs started this check") {
		t.Errorf("an empty check should still say so:\n%s", got)
	}
}

func TestThePRCommentListsTheProblemsOfEveryAttempt(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 3}}, trusted: map[int]bool{3: true}}
	attempt := 0
	w := newWatcher(t, src, func(context.Context, Issue, Entry) Outcome {
		attempt++
		if attempt == 1 {
			return Outcome{Slug: "gh-3", Status: "plan_draft", Note: "the agent timed out", Problems: []string{"refused WebFetch: https://x"}}
		}
		return Outcome{Slug: "gh-3", Status: StatusPROpened, PRURL: "https://example/pr/3", Problems: []string{"refused Task: review"}}
	})
	_ = w.Tick(context.Background())
	_ = w.Tick(context.Background())
	c := src.comments[3]
	if len(c) != 2 {
		t.Fatalf("comments = %q", c)
	}
	if strings.Contains(c[0], "attempt 1: stopped at") {
		t.Errorf("a stop comment already says why it stopped and should not list it twice: %q", c[0])
	}
	for _, want := range []string{"https://example/pr/3", "attempt 1: refused WebFetch: https://x", "attempt 1: stopped at plan_draft: the agent timed out", "attempt 2: refused Task: review"} {
		if !strings.Contains(c[1], want) {
			t.Errorf("PR comment missing %q:\n%s", want, c[1])
		}
	}
}

func TestAMergedPRIsCleanedUpOnceEvenAfterItsIssueIsClosed(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 7}}, trusted: map[int]bool{7: true}, prStates: map[string]string{}}
	w := newWatcher(t, src, prOpened("gh-7"))
	var cleaned []string
	w.Cleanup = func(_ context.Context, slug string) error { cleaned = append(cleaned, slug); return nil }
	_ = w.Tick(context.Background())
	if len(cleaned) != 0 {
		t.Fatal("an open PR must not be cleaned up")
	}
	// Merging with "Closes #7" closes the issue, so it is no longer in the list.
	src.issues = nil
	src.prStates["https://example/pr/1"] = "MERGED"
	_ = w.Tick(context.Background())
	_ = w.Tick(context.Background())
	if len(cleaned) != 1 || cleaned[0] != "gh-7" {
		t.Errorf("cleanup should run once for the merged run, got %q", cleaned)
	}
	if e, _ := w.Store.Get(7); e.Status != StatusPRMerged {
		t.Errorf("entry = %+v", e)
	}
	if c := src.comments[7]; len(c) != 2 || !strings.Contains(c[1], "was merged") || !strings.Contains(c[1], "removed") {
		t.Errorf("comments = %q", c)
	}
}

func TestAPRClosedWithoutMergingStopsTheIssueAndKeepsTheWorktree(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 7}}, trusted: map[int]bool{7: true}, prStates: map[string]string{}}
	runs := 0
	w := newWatcher(t, src, func(ctx context.Context, i Issue, e Entry) Outcome { runs++; return prOpened("gh-7")(ctx, i, e) })
	w.Cleanup = func(context.Context, string) error { t.Error("a closed PR must not be cleaned up"); return nil }
	_ = w.Tick(context.Background())
	src.prStates["https://example/pr/1"] = "CLOSED"
	_ = w.Tick(context.Background())
	_ = w.Tick(context.Background())
	if e, _ := w.Store.Get(7); e.Status != StatusPRClosed || runs != 1 {
		t.Errorf("entry = %+v after %d runs; the still-open, still-labelled issue must not be run again", e, runs)
	}
	if c := src.comments[7]; len(c) != 2 || !strings.Contains(c[1], "closed without merging") || !strings.Contains(c[1], "will not try") {
		t.Errorf("comments = %q", c)
	}
}

func TestAFailedCleanupIsReportedOnTheIssue(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 7}}, trusted: map[int]bool{7: true}, prStates: map[string]string{"https://example/pr/1": "MERGED"}}
	w := newWatcher(t, src, prOpened("gh-7"))
	w.Cleanup = func(context.Context, string) error { return errors.New("worktree has changes") }
	_ = w.Tick(context.Background())
	_ = w.Tick(context.Background())
	if c := src.comments[7]; len(c) != 2 || !strings.Contains(c[1], "by hand") || !strings.Contains(c[1], "worktree has changes") {
		t.Errorf("comments = %q", c)
	}
}

func TestReaddingTheLabelStartsAFinishedIssueOverWithAFreshRun(t *testing.T) {
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	src := &fakeSource{
		issues: []Issue{{Number: 7, UpdatedAt: start}}, trusted: map[int]bool{7: true},
		prStates: map[string]string{}, labeled: map[int]time.Time{7: start},
	}
	var prevs []Entry
	w := newWatcher(t, src, func(ctx context.Context, i Issue, e Entry) Outcome {
		prevs = append(prevs, e)
		return prOpened("gh-7")(ctx, i, e)
	})
	w.Label = "agent"
	_ = w.Tick(context.Background())

	// An open PR is never started over, even when the label is put back.
	src.labeled[7] = start.Add(time.Minute)
	src.issues[0].UpdatedAt = src.labeled[7]
	_ = w.Tick(context.Background())
	if len(prevs) != 1 {
		t.Fatalf("a relabel while the PR is open must not start a second run, ran %d times", len(prevs))
	}

	src.prStates["https://example/pr/1"] = "CLOSED"
	src.closedAt = start.Add(2 * time.Minute)
	_ = w.Tick(context.Background())
	if c := src.comments[7]; !strings.Contains(c[len(c)-1], "remove the `agent` label and add it again") {
		t.Errorf("the closed-PR comment should say how to try again: %q", c[len(c)-1])
	}
	if len(prevs) != 1 {
		t.Fatal("a closed PR with no new label must not start again")
	}

	src.labeled[7] = start.Add(3 * time.Minute)
	src.issues[0].UpdatedAt = src.labeled[7]
	src.trusted[7] = true
	checks := src.checks
	_ = w.Tick(context.Background())
	if len(prevs) != 2 || prevs[1].Slug != "" || prevs[1].Attempts != 0 {
		t.Fatalf("re-adding the label should start a fresh run, got previous entries %+v", prevs)
	}
	if src.checks != checks+1 {
		t.Error("whoever re-added the label must be checked for write access again")
	}
}

func TestTheLabelIsReadOnlyWhenTheIssueChanged(t *testing.T) {
	quiet := time.Now()
	src := &fakeSource{issues: []Issue{{Number: 3, UpdatedAt: quiet}}, trusted: map[int]bool{3: true}}
	w := newWatcher(t, src, prOpened("gh-3"))
	if err := w.Store.Put(3, Entry{Slug: "gh-3", Status: "plan_draft", Attempts: 2, UpdatedAt: quiet}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		_ = w.Tick(context.Background())
	}
	if src.labelReads[3] != 1 {
		t.Errorf("an issue that has not changed should have its label read once, read %d times", src.labelReads[3])
	}
}

func TestReaddingTheLabelGivesAnIgnoredIssueAnotherTrustCheck(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 8}}, trusted: map[int]bool{}}
	runs := 0
	w := newWatcher(t, src, func(context.Context, Issue, Entry) Outcome {
		runs++
		return Outcome{Slug: "gh-8", Status: StatusPROpened}
	})
	_ = w.Tick(context.Background())
	// A maintainer removes the outsider's label and adds it back.
	src.trusted[8] = true
	src.labeled = map[int]time.Time{8: time.Now().Add(time.Hour)}
	src.issues[0].UpdatedAt = time.Now().Add(time.Hour)
	_ = w.Tick(context.Background())
	if runs != 1 {
		t.Errorf("the issue should run once a trusted person re-adds the label, ran %d times", runs)
	}
}

func TestIssuesAreDrivenOneAtATimeInOrder(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 30}, {Number: 10}, {Number: 20}}, trusted: map[int]bool{10: true, 20: true, 30: true}}
	var order []int
	active := 0
	w := newWatcher(t, src, func(_ context.Context, i Issue, _ Entry) Outcome {
		active++
		if active > 1 {
			t.Error("two issues were driven at the same time")
		}
		order = append(order, i.Number)
		active--
		return Outcome{Slug: fmt.Sprint(i.Number), Status: StatusPROpened}
	})
	_ = w.Tick(context.Background())
	if fmt.Sprint(order) != "[10 20 30]" {
		t.Errorf("order = %v", order)
	}
}

func TestThePausedFileStopsEverything(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 1}}, trusted: map[int]bool{1: true}}
	called := false
	w := newWatcher(t, src, func(context.Context, Issue, Entry) Outcome { called = true; return Outcome{} })
	if err := os.WriteFile(w.PausedPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_ = w.Tick(context.Background())
	if called {
		t.Error("a paused watcher must not start anything")
	}
}

func TestTheStoreSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, _ := OpenStore(path)
	if err := s.Put(5, Entry{Slug: "gh-5", Status: StatusPROpened, Attempts: 1}); err != nil {
		t.Fatal(err)
	}
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := again.Get(5); !ok || e.Slug != "gh-5" || e.Status != StatusPROpened {
		t.Errorf("entry after restart = %+v, %v", e, ok)
	}
}

func TestOnlyOneWatcherCanHoldTheLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "watch.lock")
	release, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(path); err == nil {
		t.Error("a second watcher on the same checkout must be refused")
	}
	release()
	if release2, err := Lock(path); err != nil {
		t.Errorf("the lock should be free after release: %v", err)
	} else {
		release2()
	}
}

// ghScript answers `gh` calls from a table keyed by the second word of the command.
func ghScript(answers map[string]string, errs map[string]error) Exec {
	return func(_ context.Context, _ []string, name string, args ...string) ([]byte, error) {
		key := args[0]
		if key == "api" || key == "--paginate" {
			// The API path is the first argument that looks like a repos/ path.
			for _, a := range args {
				if strings.HasPrefix(a, "repos/") {
					key = a[strings.LastIndex(a, "/")+1:]
				}
			}
		}
		if err := errs[key]; err != nil {
			return nil, err
		}
		return []byte(answers[key]), nil
	}
}

func TestGitHubListReadsIssues(t *testing.T) {
	g, _ := NewGitHub("github.example.com", "o", "r", "agent", ghScript(map[string]string{
		"issue": `[{"number":3,"title":"fix it","url":"https://github.example.com/o/r/issues/3","author":{"login":"sam"}}]`,
	}, nil))
	issues, err := g.List(context.Background())
	if err != nil || len(issues) != 1 || issues[0].Number != 3 || issues[0].Author != "sam" {
		t.Errorf("issues = %+v, err %v", issues, err)
	}
	if env := g.env(); len(env) != 1 || env[0] != "GH_HOST=github.example.com" {
		t.Errorf("an enterprise host must be passed to gh, got %v", env)
	}
}

func TestGitHubTrustsOnlyWriteAccessLabellers(t *testing.T) {
	cases := []struct {
		name    string
		events  string
		perm    string
		permErr error
		want    bool
		reason  string
	}{
		{"maintainer", "sam\n", "write", nil, true, ""},
		{"admin who labelled last", "kim\nsam\n", "admin", nil, true, ""},
		{"read-only user", "pat\n", "read", nil, false, `"read"`},
		{"not a collaborator", "pat\n", "", errors.New("gh: Not Found (HTTP 404)"), false, "no access"},
		{"label has no recorded actor", "", "", nil, false, "no one is recorded"},
		{"login that is not a login", "a\";rm\n", "", nil, false, "not a valid login"},
	}
	for _, c := range cases {
		g, _ := NewGitHub("", "o", "r", "agent", ghScript(
			map[string]string{"events": c.events, "permission": c.perm},
			map[string]error{"permission": c.permErr}))
		ok, reason, err := g.Trusted(context.Background(), Issue{Number: 4})
		if err != nil || ok != c.want || !strings.Contains(reason, c.reason) {
			t.Errorf("%s: ok=%v reason=%q err=%v", c.name, ok, reason, err)
		}
	}
}

func TestGitHubReportsRealOutagesInsteadOfDistrusting(t *testing.T) {
	g, _ := NewGitHub("", "o", "r", "agent", ghScript(
		map[string]string{"events": "sam\n"}, map[string]error{"permission": errors.New("gh: 502 Bad Gateway")}))
	if _, _, err := g.Trusted(context.Background(), Issue{Number: 4}); err == nil {
		t.Error("a server error is not an answer; it must be returned so the tick is retried")
	}
}

func TestGitHubAsksForTheConfiguredNumberOfIssues(t *testing.T) {
	var limits []string
	exec := func(_ context.Context, _ []string, _ string, args ...string) ([]byte, error) {
		for i, a := range args {
			if a == "--limit" {
				limits = append(limits, args[i+1])
			}
		}
		return []byte("[]"), nil
	}
	g, _ := NewGitHub("", "o", "r", "agent", exec)
	_, _ = g.List(context.Background())
	g.Limit = 200
	_, _ = g.List(context.Background())
	if strings.Join(limits, ",") != "50,200" {
		t.Errorf("limits passed to gh = %v, want the default then the configured one", limits)
	}
}

func TestGitHubReadsWhenTheLabelWasLastAdded(t *testing.T) {
	g, _ := NewGitHub("", "o", "r", "agent", ghScript(map[string]string{
		"events": "2026-12-08T19:00:00Z\n2026-12-08T20:00:00Z\n",
		"issue":  `[{"number":1,"updatedAt":"2026-12-08T20:00:01Z"}]`,
	}, nil))
	at, err := g.LabeledAt(context.Background(), Issue{Number: 1})
	if err != nil || !at.Equal(time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)) {
		t.Errorf("labeled at = %v, %v", at, err)
	}
	issues, _ := g.List(context.Background())
	if len(issues) != 1 || issues[0].UpdatedAt.IsZero() {
		t.Errorf("List should read updatedAt: %+v", issues)
	}
}

func TestGitHubReadsThePRState(t *testing.T) {
	g, _ := NewGitHub("github.com", "o", "r", "agent", ghScript(map[string]string{"pr": "MERGED\t2026-12-08T20:00:00Z\n"}, nil))
	s, at, err := g.PRState(context.Background(), "https://github.com/o/r/pull/2")
	if err != nil || s != "MERGED" || !at.Equal(time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)) {
		t.Errorf("state = %q at %v, %v", s, at, err)
	}
}

func TestNewGitHubRefusesALabelThatCouldBreakTheFilter(t *testing.T) {
	if _, err := NewGitHub("", "o", "r", `agent" or true or "`, nil); err == nil {
		t.Error("a label with quotes must be refused")
	}
}

func TestCleanShutdownDoesNotBurnAnAttemptOrPostAFailure(t *testing.T) {
	src := &fakeSource{issues: []Issue{{Number: 12, Title: "add it"}}, trusted: map[int]bool{12: true}}
	ctx, cancel := context.WithCancel(context.Background())
	var prevs []Entry
	w := newWatcher(t, src, func(c context.Context, _ Issue, prev Entry) Outcome {
		prevs = append(prevs, prev)
		if len(prevs) == 1 {
			cancel()
			return Outcome{Slug: "gh-12-add-it", Status: "plan_draft", Canceled: true}
		}
		return Outcome{Slug: prev.Slug, Status: StatusPROpened, PRURL: "https://example/pr/12"}
	})
	w.MaxAttempts = 1
	_ = w.Tick(ctx)
	if len(src.comments[12]) != 0 {
		t.Errorf("an interrupted run must not post a failure comment: %q", src.comments[12])
	}
	if e, ok := w.Store.Get(12); !ok || e.Attempts != 0 || e.Slug != "gh-12-add-it" {
		t.Fatalf("interrupted run should keep slug without burning attempts: %+v, %v", e, ok)
	}
	// After restart with a fresh context, the saved slug is continued as attempt 1 of 1.
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(prevs) != 2 || prevs[1].Slug != "gh-12-add-it" || prevs[1].Attempts != 0 {
		t.Fatalf("restart should resume the saved slug without losing an attempt: %+v", prevs)
	}
	if e, _ := w.Store.Get(12); e.Status != StatusPROpened || e.Attempts != 1 {
		t.Errorf("after restart entry = %+v", e)
	}
}

func TestServerClockAheadOfLocalClockDoesNotFalselyRestartAFinishedIssue(t *testing.T) {
	// GitHub's clock is 10 minutes ahead of the local machine when the issue was labeled.
	serverLabeled := time.Now().Add(10 * time.Minute)
	src := &fakeSource{
		issues:   []Issue{{Number: 15, UpdatedAt: serverLabeled}},
		trusted:  map[int]bool{15: true},
		labeled:  map[int]time.Time{15: serverLabeled},
		prStates: map[string]string{},
	}
	runs := 0
	w := newWatcher(t, src, func(context.Context, Issue, Entry) Outcome {
		runs++
		return Outcome{Slug: "gh-15", Status: StatusPROpened, PRURL: "https://example/pr/15"}
	})
	_ = w.Tick(context.Background())
	// PR closes without merging.
	src.prStates["https://example/pr/15"] = "CLOSED"
	_ = w.Tick(context.Background())
	// Someone comments on the issue later (UpdatedAt advances, LabeledAt stays serverLabeled).
	src.issues[0].UpdatedAt = serverLabeled.Add(time.Minute)
	_ = w.Tick(context.Background())
	if runs != 1 {
		t.Fatalf("commenting when server clock is ahead of local clock must not restart the issue; ran %d times", runs)
	}
}
