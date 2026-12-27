package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/naveenachyuta/simple-factory/internal/agent"
	"github.com/naveenachyuta/simple-factory/internal/load"
	"github.com/naveenachyuta/simple-factory/internal/state"
	"github.com/naveenachyuta/simple-factory/internal/watch"
)

// fakeAgent stands in for a real model. fn may change the run folder the way a real agent would.
type fakeAgent struct {
	fn   func(job agent.Job) (agent.Result, error)
	jobs []agent.Job
}

func (f *fakeAgent) Name() string { return "fake" }
func (f *fakeAgent) Run(_ context.Context, job agent.Job) (agent.Result, error) {
	f.jobs = append(f.jobs, job)
	return f.fn(job)
}

func TestStartRunMakesAnAutonomousVerifiedRun(t *testing.T) {
	root := t.TempDir()
	run, err := startRun(root, "add a thing", true)
	if err != nil {
		t.Fatal(err)
	}
	if !run.Meta.Autonomous || !run.Meta.VerifyRequired {
		t.Errorf("a run started for the agent must be autonomous and held to verify: %+v", run.Meta)
	}
	if _, err := os.Stat(run.Path("source.json")); err != nil {
		t.Errorf("the source should be saved: %v", err)
	}
}

func TestStartingTheSameRunTwiceIsRefused(t *testing.T) {
	root := t.TempDir()
	run, err := startRun(root, "add a thing", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureNewRun(root, run.Slug); err == nil || !strings.Contains(err.Error(), "resume") {
		t.Errorf("an existing run must not be overwritten, and the error should say how to continue: %v", err)
	}
}

func TestAnAutonomousRunCannotWaiveVerify(t *testing.T) {
	auto := &state.Run{Meta: state.Meta{Autonomous: true}}
	if err := refuseWaiverWhenAutonomous(auto); err == nil || !strings.Contains(err.Error(), "verify-fallback.md") {
		t.Errorf("an autonomous run has nobody to agree to a waiver and should be pointed at the fallback: %v", err)
	}
	if err := refuseWaiverWhenAutonomous(&state.Run{}); err != nil {
		t.Errorf("a person's run may still waive: %v", err)
	}
}

func TestThePromptNamesTheRunAndTheLimits(t *testing.T) {
	p := buildPrompt("gh-7-add-a-thing")
	for _, want := range []string{
		`run "gh-7-add-a-thing"`, "simple-factory status gh-7-add-a-thing", "simple-factory pr gh-7-add-a-thing",
		"--agent-judgment", "verify-fallback.md", "Never merge", "Never use --waive-verify", "STOPPED:",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q:\n%s", want, p)
		}
	}
}

func TestDriveRunReportsTheDraftPRTheAgentOpened(t *testing.T) {
	root := t.TempDir()
	run, _ := startRun(root, "add a thing", true)
	ag := &fakeAgent{fn: func(job agent.Job) (agent.Result, error) {
		r, err := state.LoadRun(root, run.Slug)
		if err != nil {
			return agent.Result{}, err
		}
		r.Meta.Status = state.PROpened
		r.Meta.PRURL = "https://example/pr/9"
		return agent.Result{Output: "done"}, r.Save()
	}}
	out := driveRun(context.Background(), root, run, ag, load.DefaultWatch(), io.Discard, nil)
	if !out.Done() || out.PRURL != "https://example/pr/9" || out.Slug != run.Slug {
		t.Errorf("outcome = %+v", out)
	}
	job := ag.jobs[0]
	if job.Dir != root || job.Timeout != 2*time.Hour || !strings.Contains(job.Prompt, run.Slug) {
		t.Errorf("job = %+v", job)
	}
	if len(job.AddDirs) != 1 || job.AddDirs[0] != filepath.Dir(root) {
		t.Errorf("the agent must be allowed into the folder that holds worktrees, got %v", job.AddDirs)
	}
}

func TestDriveRunReadsTheRunFolderNotTheExitCode(t *testing.T) {
	root := t.TempDir()
	run, _ := startRun(root, "add a thing", true)
	// The agent crashed with a non-zero exit, but only after it had really opened the PR.
	ag := &fakeAgent{fn: func(agent.Job) (agent.Result, error) {
		r, _ := state.LoadRun(root, run.Slug)
		r.Meta.Status, r.Meta.PRURL = state.PROpened, "https://example/pr/1"
		_ = r.Save()
		return agent.Result{ExitCode: 1}, nil
	}}
	if out := driveRun(context.Background(), root, run, ag, load.DefaultWatch(), io.Discard, nil); !out.Done() {
		t.Errorf("the run is finished whatever the exit code says: %+v", out)
	}
}

func TestDriveRunExplainsWhyARunStopped(t *testing.T) {
	cases := []struct {
		name string
		res  agent.Result
		err  error
		want []string
		stat string
	}{
		{"timed out", agent.Result{TimedOut: true, Duration: 2 * time.Hour}, nil, []string{"time limit"}, "sourced"},
		{"crashed", agent.Result{ExitCode: 2}, nil, []string{"exited with code 2"}, "sourced"},
		{"gave a reason", agent.Result{Output: "working\nSTOPPED: the issue asks for two unrelated things\n"}, nil, []string{"The agent said: the issue asks for two unrelated things."}, "sourced"},
		{"finished without a PR", agent.Result{}, nil, []string{"without opening a PR"}, "sourced"},
		{"could not start", agent.Result{}, errors.New("no such file"), []string{"could not be started", "no such file"}, "error"},
	}
	for _, c := range cases {
		root := t.TempDir()
		run, _ := startRun(root, "add a thing", true)
		ag := &fakeAgent{fn: func(agent.Job) (agent.Result, error) { return c.res, c.err }}
		out := driveRun(context.Background(), root, run, ag, load.DefaultWatch(), io.Discard, nil)
		if out.Done() || out.Status != c.stat || out.Next == "" {
			t.Errorf("%s: outcome = %+v", c.name, out)
		}
		for _, w := range c.want {
			if !strings.Contains(out.Note, w) {
				t.Errorf("%s: note %q should contain %q", c.name, out.Note, w)
			}
		}
	}
}

func TestDriveRunKeepsTheAgentsOutputInTheRunFolder(t *testing.T) {
	root := t.TempDir()
	run, _ := startRun(root, "add a thing", true)
	ag := &fakeAgent{fn: func(job agent.Job) (agent.Result, error) {
		_, _ = io.WriteString(job.Log, "step one\n")
		return agent.Result{}, nil
	}}
	driveRun(context.Background(), root, run, ag, load.DefaultWatch(), io.Discard, nil)
	log, err := os.ReadFile(run.Path("agent.log"))
	if err != nil || !strings.Contains(string(log), "step one") {
		t.Errorf("agent.log = %q, %v", log, err)
	}
}

func TestRefusedToolsAreLoggedAndReportedEvenWhenThePRIsOpened(t *testing.T) {
	root := t.TempDir()
	run, _ := startRun(root, "add a thing", true)
	ag := &fakeAgent{fn: func(agent.Job) (agent.Result, error) {
		r, _ := state.LoadRun(root, run.Slug)
		r.Meta.Status, r.Meta.PRURL = state.PROpened, "https://example/pr/1"
		return agent.Result{Output: "done", Denials: []string{"Task: review the diff"}}, r.Save()
	}}
	var logged []string
	out := driveRun(context.Background(), root, run, ag, load.DefaultWatch(), io.Discard, func(s string) { logged = append(logged, s) })
	if !out.Done() || len(out.Problems) != 1 || out.Problems[0] != "refused Task: review the diff" {
		t.Errorf("outcome = %+v", out)
	}
	if !strings.Contains(strings.Join(logged, "\n"), "agent was refused Task: review the diff") {
		t.Errorf("the refusal should be logged as it is found: %q", logged)
	}
}

func watchStore(t *testing.T, root string) *watch.Store {
	t.Helper()
	store, err := watch.OpenStore(filepath.Join(state.PipelineDir(root), "watch-state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestTheWatchHandlerStartsAnIssueThenResumesItsRun(t *testing.T) {
	root := t.TempDir()
	ag := &fakeAgent{fn: func(job agent.Job) (agent.Result, error) {
		entry, ok := watchStore(t, root).Get(5)
		if !ok || !entry.InFlight || entry.Slug == "" || !strings.Contains(job.Prompt, entry.Slug) {
			t.Fatalf("the run must be on disk before the agent starts: %+v", entry)
		}
		return agent.Result{}, nil
	}}
	h := handlerFor(root, watchStore(t, root), ag, load.DefaultWatch(), io.Discard, func(string, ...any) {})

	first := h(context.Background(), watch.Issue{Number: 5, URL: "add a thing"}, watch.Entry{})
	if first.Slug == "" || first.Status == "error" {
		t.Fatalf("first attempt = %+v", first)
	}
	// Restart without recording the outcome of the first launch.
	store := watchStore(t, root)
	prev, ok := store.Get(5)
	if !ok || prev.Attempts != 0 {
		t.Fatalf("unfinished launch: %+v", prev)
	}
	h = handlerFor(root, store, ag, load.DefaultWatch(), io.Discard, func(string, ...any) {})
	again := h(context.Background(), watch.Issue{Number: 5, URL: "add a thing"}, prev)
	if again.Slug != first.Slug {
		t.Errorf("a second attempt must continue the same run, got %q then %q", first.Slug, again.Slug)
	}
	slugs, _ := state.ListSlugs(root)
	if len(slugs) != 1 {
		t.Errorf("resuming must not create another run: %v", slugs)
	}
	if !strings.Contains(ag.jobs[1].Prompt, first.Slug) {
		t.Error("the second attempt should be told which run to continue")
	}
}

func TestTheWatchHandlerNeverLaunchesWithoutSavingTheSlug(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "watch-state.json")
	store, err := watch.OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	ag := &fakeAgent{}
	h := handlerFor(root, store, ag, load.DefaultWatch(), io.Discard, func(string, ...any) {})
	out := h(context.Background(), watch.Issue{Number: 5, URL: "add a thing"}, watch.Entry{})
	if _, ok := store.Get(5); ok || out.CheckpointErr == nil || len(ag.jobs) != 0 {
		t.Fatalf("failed checkpoint: stored=%v jobs=%d outcome=%+v", ok, len(ag.jobs), out)
	}
}

func TestAnOpenedRunReportsItsPRWithoutLaunchingAnAgentOrChangingTheRun(t *testing.T) {
	root := commandRepo(t, "")
	run, err := startRun(root, "add a thing", false)
	if err != nil {
		t.Fatal(err)
	}
	run.Meta.Status, run.Meta.PRURL = state.PROpened, "https://example/pr/8"
	if err := run.Save(); err != nil {
		t.Fatal(err)
	}
	ag := &fakeAgent{}
	h := handlerFor(root, watchStore(t, root), ag, load.DefaultWatch(), io.Discard, func(string, ...any) {})
	out := h(context.Background(), watch.Issue{Number: 5}, watch.Entry{Slug: run.Slug})
	if !out.Done() || out.PRURL != run.Meta.PRURL || len(ag.jobs) != 0 {
		t.Fatalf("watch resume: %+v", out)
	}
	if url, err := openedPRFor(root)(run.Slug); err != nil || url != run.Meta.PRURL {
		t.Fatalf("recorded PR: %q, %v", url, err)
	}
	if out := mustCLI(t, "run", "--resume", run.Slug, "--agent", "custom"); !strings.Contains(out, "draft PR: "+run.Meta.PRURL) {
		t.Errorf("run --resume: %s", out)
	}
	if saved, err := state.LoadRun(root, run.Slug); err != nil || saved.Meta.Autonomous {
		t.Fatalf("resume changed an already completed run: %+v, %v", saved, err)
	}
	if _, err := os.Stat(run.Path("agent.log")); !os.IsNotExist(err) {
		t.Fatalf("unexpected agent log: %v", err)
	}
}

func TestTheWatchHandlerLogsThePhaseTheRunReached(t *testing.T) {
	root := t.TempDir()
	var mu sync.Mutex
	var lines []string
	logf := func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(format, args...))
	}
	var slug string
	ag := &fakeAgent{fn: func(job agent.Job) (agent.Result, error) {
		slugs, _ := state.ListSlugs(root)
		slug = slugs[0]
		r, _ := state.LoadRun(root, slug)
		r.Meta.Status = state.ProblemApproved
		return agent.Result{}, r.Save()
	}}
	handlerFor(root, watchStore(t, root), ag, load.DefaultWatch(), io.Discard, logf)(context.Background(), watch.Issue{Number: 5, URL: "add a thing"}, watch.Entry{})
	all := strings.Join(lines, "\n")
	for _, want := range []string{
		"#5 " + slug + ": agent fake working, run is in problem phase",
		"#5 " + slug + ": now in planning phase: writing the plan (status problem_approved",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("log missing %q:\n%s", want, all)
		}
	}
}

func TestFollowPhasesSaysARunIsStillGoingWhenNothingChanges(t *testing.T) {
	root := t.TempDir()
	run, _ := startRun(root, "add a thing", true)
	first := make(chan string, 1)
	stop := followPhases(root, run.Slug, run.Meta.Status, time.Millisecond, 5*time.Millisecond, func(s string) {
		select {
		case first <- s:
		default:
		}
	})
	defer stop()
	select {
	case line := <-first:
		if !strings.Contains(line, "still in problem phase") {
			t.Errorf("unexpected heartbeat: %q", line)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("an unchanged run did not get a heartbeat")
	}
}

func TestTheWatchHandlerStartsAFreshRunBesideAnOldOne(t *testing.T) {
	root := t.TempDir()
	ag := &fakeAgent{fn: func(agent.Job) (agent.Result, error) { return agent.Result{}, nil }}
	h := handlerFor(root, watchStore(t, root), ag, load.DefaultWatch(), io.Discard, func(string, ...any) {})
	// GitHub issues have stable slugs; text runs intentionally get random names.
	dir := t.TempDir()
	script := `#!/bin/sh
echo '{"number":5,"title":"Add a thing"}'
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	issue := watch.Issue{Number: 5, URL: "https://github.com/acme/shop/issues/5"}
	first := h(context.Background(), issue, watch.Entry{})
	fresh := h(context.Background(), issue, watch.Entry{})
	if fresh.Status == "error" || fresh.Slug != first.Slug+"-2" {
		t.Errorf("starting over should make %s-2 and leave the old run, got %+v", first.Slug, fresh)
	}
	if _, err := startRun(root, issue.URL, false); err == nil {
		t.Error("starting by hand must still refuse a run that exists")
	}
}

func TestTheWatchHandlerReportsARunThatCannotBeStarted(t *testing.T) {
	root := t.TempDir()
	h := handlerFor(root, watchStore(t, root), &fakeAgent{fn: func(agent.Job) (agent.Result, error) { return agent.Result{}, nil }}, load.DefaultWatch(), io.Discard, func(string, ...any) {})
	out := h(context.Background(), watch.Issue{Number: 1, URL: "-"}, watch.Entry{})
	if out.Status != "error" || !strings.Contains(out.Note, "could not be started") {
		t.Errorf("outcome = %+v", out)
	}
}

func TestParseRemote(t *testing.T) {
	for _, remote := range []string{
		"git@github.example.com:acme/widgets.git\n",
		"https://github.example.com/acme/widgets.git",
		"https://github.example.com:8443/acme/widgets/",
		"ssh://git@github.example.com/acme/widgets",
		"ssh://git@github.example.com:22/acme/widgets.git",
	} {
		host, owner, repo, ok := parseRemote(remote)
		if !ok || host != "github.example.com" || owner != "acme" || repo != "widgets" {
			t.Errorf("parseRemote(%q) = %q %q %q %v", remote, host, owner, repo, ok)
		}
	}
	for _, bad := range []string{"nonsense", "/local/repo.git", ""} {
		if _, _, _, ok := parseRemote(bad); ok {
			t.Errorf("parseRemote(%q) should not parse", bad)
		}
	}
}

func TestOutcomeOfMarksCanceledRunsSeparatelyFromTimeouts(t *testing.T) {
	run, err := state.CreateRun(t.TempDir(), "canceled-run", "src", "")
	if err != nil {
		t.Fatal(err)
	}
	out := outcomeOf(run, agent.Result{Canceled: true, ExitCode: -1}, nil)
	if !out.Canceled || !strings.Contains(out.Note, "interrupted") {
		t.Fatalf("expected canceled outcome, got %+v", out)
	}
}

func TestAgentForUsesTheConfiguredKindUnlessOverridden(t *testing.T) {
	w := load.DefaultWatch()
	if ag, err := agentFor(w, ""); err != nil || ag.Name() != "claude" {
		t.Errorf("default agent = %v, %v", ag, err)
	}
	if ag, err := agentFor(w, "cursor"); err != nil || ag.Name() != "cursor" {
		t.Errorf("override agent = %v, %v", ag, err)
	}
	w.Agent = "nope"
	if _, err := agentFor(w, ""); err == nil {
		t.Error("an unknown agent in config must be refused")
	}
}
