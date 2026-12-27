package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/naveenachyuta/simple-factory/internal/eval"
	"github.com/naveenachyuta/simple-factory/internal/load"
	"github.com/naveenachyuta/simple-factory/internal/repoutil"
	"github.com/naveenachyuta/simple-factory/internal/state"
	"github.com/spf13/cobra"
)

// These tests run the real commands, the way a person or an agent types them, inside a throwaway
// git repository. `gh` is replaced by a script, so nothing leaves the machine.

// commandRepo makes a git repository with one commit, an origin to push to and the given
// config.toml, and moves the test into it. It returns the repository root as git reports it.
func commandRepo(t *testing.T, config string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	parent := t.TempDir()
	root := filepath.Join(parent, "shop")
	origin := filepath.Join(parent, "origin.git")
	mustWrite(t, filepath.Join(root, "README.md"), "shop\n")
	// Runs and config are kept out of git, as `simple-factory load` arranges in a real repository.
	mustWrite(t, filepath.Join(root, ".gitignore"), ".simple-factory/\n")
	runGit(t, root, "init", "-b", "main")
	runGit(t, root, "config", "user.email", "t@example.com")
	runGit(t, root, "config", "user.name", "t")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-m", "init")
	runGit(t, parent, "init", "--bare", origin)
	runGit(t, root, "remote", "add", "origin", origin)
	mustWrite(t, filepath.Join(root, ".simple-factory", "config.toml"), config)
	t.Chdir(root)
	top, err := repoutil.GitRoot("")
	if err != nil {
		t.Fatal(err)
	}
	return top
}

// Use a recognizable repository for gh but keep all Git pushes on disk.
func localPushOrigin(t *testing.T, root string) string {
	t.Helper()
	bare, err := repoutil.GitOutput(root, "remote", "get-url", "origin")
	if err != nil {
		t.Fatal(err)
	}
	bare = strings.TrimSpace(bare)
	runGit(t, root, "remote", "set-url", "origin", "https://github.example.com/acme/shop.git")
	runGit(t, root, "remote", "set-url", "--push", "origin", bare)
	return bare
}

// fakeGH puts a stand-in `gh` first on PATH. It answers the few calls the CLI makes and writes
// every argument it was given, one per line, to the returned log file.
func fakeGH(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "gh.log")
	script := `#!/bin/sh
for a in "$@"; do printf '%s\n' "$a" >> "$FAKE_GH_LOG"; done
case "$1 $2" in
  "api user") echo tester ;;
  "api repos/acme/shop/compare/"*) ref=${2##*/}; echo "${FAKE_MERGE_BASE:-${ref%%...*}}" ;;
  "pr list") echo "${FAKE_PRS:-[]}" ;;
  "pr create") test -z "$FAKE_CREATE_INTERRUPTED" || exit 1; echo "https://example.com/acme/shop/pull/7" ;;
  "auth token") echo tok ;;
  "issue list") echo "[]" ;;
  "api repos/acme/shop") echo 42 ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_GH_LOG", log)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// cli runs one command line and returns everything it printed.
func cli(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := NewRoot()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

// mustCLI is cli for a command that has to work.
func mustCLI(t *testing.T, args ...string) string {
	t.Helper()
	out, err := cli(t, args...)
	if err != nil {
		t.Fatalf("simple-factory %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// refused runs a command that has to fail and checks the error says why.
func refused(t *testing.T, want string, args ...string) {
	t.Helper()
	out, err := cli(t, args...)
	if err == nil {
		t.Fatalf("simple-factory %s should be refused, printed:\n%s", strings.Join(args, " "), out)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("simple-factory %s: error should mention %q, got: %v", strings.Join(args, " "), want, err)
	}
}

func latestRun(t *testing.T, root string) *state.Run {
	t.Helper()
	slug, err := state.LatestSlug(root)
	if err != nil {
		t.Fatal(err)
	}
	run, err := state.LoadRun(root, slug)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// toPlanApproved takes a freshly started run through the problem and plan gates.
func toPlanApproved(t *testing.T, run *state.Run, problemType, approveFlag string) {
	t.Helper()
	mustWrite(t, run.Path("problem.md"), "# Summary\n\n**Type:** "+problemType+"\n\nPeople can export orders.\n")
	mustCLI(t, "submit", "problem")
	mustCLI(t, "approve", "problem", approveFlag)
	mustWrite(t, run.Path("plan.md"), "# Approach\n\nAdd an export button.\n")
	mustCLI(t, "submit", "plan")
	mustCLI(t, "approve", "plan", approveFlag)
}

func TestCommandsTakeAFeatureFromStartToADraftPR(t *testing.T) {
	root := commandRepo(t, "check_command = \"test -f export.txt\"\n")
	bare := localPushOrigin(t, root)
	ghLog := fakeGH(t)

	out := mustCLI(t, "start", "add", "csv", "export")
	for _, want := range []string{"status: sourced", "autonomous: false", "next: "} {
		if !strings.Contains(out, want) {
			t.Errorf("start should print %q:\n%s", want, out)
		}
	}
	run := latestRun(t, root)
	slug := run.Slug

	// Problem gate: no artifact, then no approval flag, then the wrong kind of approval.
	refused(t, "missing artifact problem.md", "submit", "problem")
	mustWrite(t, run.Path("problem.md"), "# Summary\n\n**Type:** feature\n\nPeople can export orders.\n")
	if out := mustCLI(t, "submit", "problem"); !strings.Contains(out, "problem_draft") {
		t.Errorf("submit problem:\n%s", out)
	}
	refused(t, "--user-said-yes or --agent-judgment", "approve", "problem")
	refused(t, "only one of", "approve", "problem", "--user-said-yes", "--agent-judgment")
	refused(t, "requires autonomous mode", "approve", "problem", "--agent-judgment")
	refused(t, "illegal submit plan", "submit", "plan")
	mustCLI(t, "approve", "problem", "--user-said-yes")

	mustWrite(t, run.Path("plan.md"), "# Approach\n\nAdd an export button.\n")
	mustCLI(t, "submit", "plan", slug)
	refused(t, "--fast only applies to the problem gate", "approve", "plan", "--user-said-yes", "--fast")
	mustCLI(t, "approve", "plan", slug, "--user-said-yes")

	// The work happens in a worktree beside the checkout.
	out = mustCLI(t, "worktree")
	if !strings.Contains(out, "worktree: created") {
		t.Fatalf("worktree:\n%s", out)
	}
	run = latestRun(t, root)
	wt := run.Meta.WorktreePath
	if filepath.Dir(wt) != filepath.Dir(root) || run.Meta.Branch != "tester/simple-factory/"+slug {
		t.Fatalf("worktree %q branch %q", wt, run.Meta.Branch)
	}
	if out := mustCLI(t, "worktree"); !strings.Contains(out, "worktree: reused") {
		t.Errorf("a second call should reuse the worktree:\n%s", out)
	}
	if out := mustCLI(t, "status"); !strings.Contains(out, "worktree: "+wt) || !strings.Contains(out, "branch: "+run.Meta.Branch) {
		t.Errorf("status should show the worktree and branch:\n%s", out)
	}

	// Code gate: the check runs in the worktree, and verify holds the gate until the proof exists.
	refused(t, "check failed", "check")
	mustWrite(t, filepath.Join(wt, "export.txt"), "id,total\n")
	runGit(t, wt, "add", "export.txt")
	runGit(t, wt, "commit", "-m", "add export")
	mustWrite(t, run.Path("standards-check.md"), "## Standards check\nskills read: software-principles\n")
	refused(t, "fix the failures", "submit", "code")
	if out := mustCLI(t, "check"); !strings.Contains(out, "check: ok") || !strings.Contains(out, "(in "+wt+")") {
		t.Errorf("check should pass and say where it ran:\n%s", out)
	}
	refused(t, state.VerifyAcceptanceFile, "submit", "code")
	mustWrite(t, run.Path(state.VerifyAcceptanceFile), "- [pass] Orders can be exported: export.txt has the header row\n")
	mustWrite(t, run.Path(state.VerifyDemoFile), "result: verified\nafter: ran the export and opened export.txt\nbefore: n/a: the export is new\n")
	out = mustCLI(t, "submit", "code")
	if !strings.Contains(out, "verify:") || !strings.Contains(out, "code_draft") {
		t.Errorf("submit code should print the verify report:\n%s", out)
	}
	mustCLI(t, "approve", "code", "--user-said-yes")

	refused(t, "illegal pr", "pr")
	mustWrite(t, run.Path("review.md"), "# Review\n\nNo findings.\n")
	mustCLI(t, "submit", "review")
	mustCLI(t, "approve", "review", "--user-said-yes")

	// PR: the branch is pushed and a draft PR is opened with a title that fits a feature.
	out = mustCLI(t, "pr")
	if !strings.Contains(out, "https://example.com/acme/shop/pull/7") || !strings.Contains(out, "pipeline default") {
		t.Errorf("pr should print the PR URL and which template it used:\n%s", out)
	}
	logged, err := os.ReadFile(ghLog)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--draft\n", "--base\nmain\n", "--head\n" + run.Meta.Branch + "\n", "feat: " + slug + "\n", "People can export orders.", "Add an export button."} {
		if !strings.Contains(string(logged), want) {
			t.Errorf("gh pr create should have been given %q:\n%s", want, logged)
		}
	}
	if strings.Contains(string(logged), "add csv export") || strings.Contains(slug, "export") || run.Meta.SourceURL != "" {
		t.Fatal("pasted source must stay in source.json, not in a PR, branch or source_url")
	}
	if _, err := repoutil.GitOutput(root, "ls-remote", "--exit-code", bare, "refs/heads/"+run.Meta.Branch); err != nil {
		t.Errorf("the branch should be on origin: %v", err)
	}
	done := latestRun(t, root)
	if done.Meta.Status != state.PROpened || done.Meta.PRURL != "https://example.com/acme/shop/pull/7" {
		t.Errorf("meta after pr: %+v", done.Meta)
	}
	if out := mustCLI(t, "resume", slug); !strings.Contains(out, "done: draft PR https://example.com/acme/shop/pull/7") {
		t.Errorf("resume after the PR:\n%s", out)
	}
	refused(t, "illegal pr", "pr")
	refused(t, "cannot reject", "reject", "review")
}

func TestPRIsRefusedWhenTheBranchCommitsPipelineEvidence(t *testing.T) {
	root := commandRepo(t, "check_command = \"true\"\n\n[lanes]\nverify = false\nworktree = false\n")
	ghLog := fakeGH(t)
	mustCLI(t, "start", "tidy the readme")
	run := latestRun(t, root)
	toPlanApproved(t, run, "bug", "--user-said-yes")
	if out := mustCLI(t, "worktree"); !strings.Contains(out, "skipped") {
		t.Errorf("worktree should be skipped when the lane is off:\n%s", out)
	}
	mustWrite(t, filepath.Join(root, "pipeline-evidence", "after.png"), "png")
	runGit(t, root, "add", "pipeline-evidence")
	runGit(t, root, "commit", "-m", "evidence")
	mustWrite(t, run.Path("standards-check.md"), "## Standards check\n")
	mustCLI(t, "submit", "code")
	mustCLI(t, "approve", "code", "--user-said-yes")
	mustWrite(t, run.Path("review.md"), "# Review\n")
	mustCLI(t, "submit", "review")
	mustCLI(t, "approve", "review", "--user-said-yes")

	refused(t, "pipeline-evidence/after.png", "pr")
	if logged, _ := os.ReadFile(ghLog); strings.Contains(string(logged), "create") {
		t.Errorf("no PR may be opened after a refusal:\n%s", logged)
	}
	if _, err := repoutil.GitOutput(root, "ls-remote", "--exit-code", "origin", "refs/heads/tester/simple-factory/"+run.Slug); err == nil {
		t.Error("nothing may be pushed after a refusal")
	}
	if got := latestRun(t, root).Meta.Status; got != state.ReviewApproved {
		t.Errorf("a refused pr must leave the run where it was, got %s", got)
	}
}

func TestCheckRecordsAFailingCommandForTheCodeGate(t *testing.T) {
	root := commandRepo(t, "check_command = \"echo boom; exit 3\"   # always fails\n")
	mustCLI(t, "start", "fix the crash")
	run := latestRun(t, root)

	out, err := cli(t, "check")
	if err == nil || !strings.Contains(err.Error(), "check failed") {
		t.Fatalf("a failing check must fail the command: %v", err)
	}
	if !strings.Contains(out, "running: echo boom; exit 3") || !strings.Contains(out, "boom") {
		t.Errorf("check should show the command and its output:\n%s", out)
	}
	gates, err := os.ReadFile(run.Path(state.VerifyGatesFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"command: echo boom; exit 3", "exit: 3", "result: fail", "boom"} {
		if !strings.Contains(string(gates), want) {
			t.Errorf("verify-gates.md should record %q:\n%s", want, gates)
		}
	}
}

func TestABrokenConfigStopsTheCommandAndNamesTheFile(t *testing.T) {
	commandRepo(t, "[lanes]\nverify = perhaps\n")
	refused(t, "config.toml", "start", "add a thing")
	if _, err := state.LatestSlug("."); err == nil {
		t.Error("no run should be left behind when the config cannot be read")
	}
}

func TestRejectStopsTheRunAndKeepsTheReason(t *testing.T) {
	commandRepo(t, "")
	mustCLI(t, "start", "add a thing")
	refused(t, "unknown reject gate", "reject", "lunch")
	if out := mustCLI(t, "reject", "problem", "--reason", "already fixed"); !strings.Contains(out, "rejected (problem): already fixed") {
		t.Errorf("reject:\n%s", out)
	}
	if out := mustCLI(t, "status"); !strings.Contains(out, "status: rejected") || !strings.Contains(out, "next: rejected: problem: already fixed") {
		t.Errorf("status after reject:\n%s", out)
	}
	refused(t, "cannot reject", "reject", "problem")
}

func TestOnlyAPersonMayWaiveVerify(t *testing.T) {
	root := commandRepo(t, "")
	mustCLI(t, "start", "add a thing")
	run := latestRun(t, root)
	refused(t, "only applies to the code gate", "submit", "problem", "--waive-verify", "no time")
	toPlanApproved(t, run, "feature", "--user-said-yes")
	mustWrite(t, run.Path("standards-check.md"), "## Standards check\n")
	refused(t, "verify is not done", "submit", "code")
	mustCLI(t, "submit", "code", "--waive-verify", "the user agreed: docs only")
	waiver, err := os.ReadFile(run.Path(state.VerifyWaiverFile))
	if err != nil || !strings.Contains(string(waiver), "reason: the user agreed: docs only") {
		t.Errorf("the waiver and its reason should be recorded: %v\n%s", err, waiver)
	}
}

func TestAnAutonomousRunApprovesItselfButCannotWaiveOrTakeTheFastLane(t *testing.T) {
	root := commandRepo(t, "")
	if out := mustCLI(t, "start", "--autonomous", "add a thing"); !strings.Contains(out, "autonomous: true") {
		t.Fatalf("start --autonomous:\n%s", out)
	}
	run := latestRun(t, root)
	mustWrite(t, run.Path("problem.md"), "# Summary\n\n**Type:** feature\n\nA thing.\n")
	mustCLI(t, "submit", "problem")
	refused(t, "fast lane", "approve", "problem", "--user-said-yes", "--fast")
	if out := mustCLI(t, "approve", "problem", "--agent-judgment"); !strings.Contains(out, "mode=agent") {
		t.Errorf("approve --agent-judgment:\n%s", out)
	}
	mustWrite(t, run.Path("plan.md"), "# Approach\n")
	mustCLI(t, "submit", "plan")
	mustCLI(t, "approve", "plan", "--agent-judgment")
	mustWrite(t, run.Path("standards-check.md"), "## Standards check\n")
	refused(t, "needs a person", "submit", "code", "--waive-verify", "skip it")
	if _, err := os.Stat(run.Path(state.VerifyWaiverFile)); err == nil {
		t.Error("a refused waiver must not be written")
	}
}

func TestLanesAutonomousInConfigMakesEveryRunAutonomous(t *testing.T) {
	root := commandRepo(t, "[lanes]\nautonomous = true\nverify = false\n")
	mustCLI(t, "start", "add a thing")
	if m := latestRun(t, root).Meta; !m.Autonomous || m.VerifyRequired {
		t.Errorf("the run should record the lanes it started with: %+v", m)
	}
}

func TestFastLaneSkipsThePlanAndTheReview(t *testing.T) {
	root := commandRepo(t, "check_command = \"true\"\n\n[lanes]\nworktree = false\n")
	mustCLI(t, "start", "fix a typo")
	run := latestRun(t, root)
	mustWrite(t, run.Path("problem.md"), "# Summary\n\n**Type:** bug\n\nA typo.\n")
	mustCLI(t, "submit", "problem")
	if out := mustCLI(t, "approve", "problem", "--user-said-yes", "--fast"); !strings.Contains(out, "plan_approved") || !strings.Contains(out, "fast lane") {
		t.Fatalf("approve --fast:\n%s", out)
	}
	mustWrite(t, run.Path("standards-check.md"), "## Standards check\n")
	mustCLI(t, "check")
	mustWrite(t, run.Path(state.VerifyAcceptanceFile), "- [pass] The typo is gone: read the page\n")
	mustCLI(t, "submit", "code")
	if out := mustCLI(t, "approve", "code", "--user-said-yes"); !strings.Contains(out, "review_approved") {
		t.Errorf("the fast lane goes from the code gate straight to the PR:\n%s", out)
	}
}

func TestAnEditAfterTheCheckIsRefusedAtTheCodeGateAndThePR(t *testing.T) {
	root := commandRepo(t, "check_command = \"true\"\n\n[lanes]\nworktree = false\n")
	mustCLI(t, "start", "fix a typo")
	run := latestRun(t, root)
	mustWrite(t, run.Path("problem.md"), "# Summary\n\n**Type:** bug\n\nA typo.\n")
	mustCLI(t, "submit", "problem")
	mustCLI(t, "approve", "problem", "--user-said-yes", "--fast")
	mustWrite(t, run.Path("standards-check.md"), "## Standards check\n")
	mustWrite(t, run.Path(state.VerifyAcceptanceFile), "- [pass] The typo is gone: read the page\n")

	mustWrite(t, filepath.Join(root, "README.md"), "shop, fixed\n")
	mustCLI(t, "check")
	if gates, _ := os.ReadFile(run.Path(state.VerifyGatesFile)); !strings.Contains(string(gates), "tree: ") {
		t.Fatalf("check should record the code it ran on:\n%s", gates)
	}
	mustWrite(t, filepath.Join(root, "README.md"), "shop, fixed again\n")
	refused(t, "the code changed after `simple-factory check` ran", "submit", "code")

	mustCLI(t, "check")
	mustCLI(t, "submit", "code")
	mustCLI(t, "approve", "code", "--user-said-yes")
	mustWrite(t, filepath.Join(root, "NOTES.md"), "one more thing\n")
	refused(t, "the code changed after `simple-factory check` ran", "pr")
}

func TestStatusWithoutANameShowsTheLatestRun(t *testing.T) {
	root := commandRepo(t, "")
	refused(t, "no pipeline conversations", "status")
	mustCLI(t, "start", "first thing")
	first := latestRun(t, root).Slug
	time.Sleep(10 * time.Millisecond)
	mustCLI(t, "start", "second thing")
	second := latestRun(t, root).Slug
	if first == second {
		t.Fatalf("two sources should make two runs, got %s twice", first)
	}
	if out := mustCLI(t, "status"); !strings.Contains(out, "slug: "+second) {
		t.Errorf("status should pick the run touched last:\n%s", out)
	}
	if out := mustCLI(t, "status", first); !strings.Contains(out, "slug: "+first) || !strings.Contains(out, "source: local source.json") {
		t.Errorf("status <slug>:\n%s", out)
	}
	refused(t, "load meta", "status", "no-such-run")
	refused(t, "invalid run name", "status", "../"+first)

	refused(t, "explicit slug", "reject", "problem")
	got, _ := slugCompletion(nil, nil, first)
	if len(got) != 1 || got[0] != first {
		t.Errorf("completion for %q = %v, want only %s", "first", got, first)
	}
	if all, _ := slugCompletion(nil, nil, ""); len(all) != 2 {
		t.Errorf("completion with nothing typed should offer both runs, got %v", all)
	}
	if g, directive := gateCompletion(nil, nil, ""); len(g) != 4 || directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("gate completion = %v", g)
	}
}

func TestWorktreeNeedsAnApprovedPlan(t *testing.T) {
	commandRepo(t, "")
	fakeGH(t)
	mustCLI(t, "start", "add a thing")
	refused(t, "want plan_approved or later", "worktree")
}

func TestCommandsOutsideAGitRepositorySayWhy(t *testing.T) {
	t.Chdir(t.TempDir())
	// A parent folder of the temporary folder must not be a checkout for this test to mean anything.
	if _, err := repoutil.GitRoot(""); err == nil {
		t.Skip("the temporary folder is inside a git checkout")
	}
	for _, args := range [][]string{{"status"}, {"start", "x"}, {"doctor"}, {"load"}, {"eval", "summary"}} {
		refused(t, "not a git repository", args...)
	}
}

func TestLoadDoctorAndUnloadCommands(t *testing.T) {
	root := commandRepo(t, "check_command = \"make check\"\n")
	fakeGH(t)
	refused(t, "not loaded", "doctor")
	if out := mustCLI(t, "load"); !strings.Contains(out, "load: ok") || !strings.Contains(out, "AGENTS.md") {
		t.Errorf("load should list what it wrote:\n%s", out)
	}
	if !load.SkillDirExists(root, load.DefaultOrchestrator) {
		t.Fatal("load should install the orchestrator skill")
	}
	out := mustCLI(t, "doctor")
	for _, want := range []string{"doctor: ok", "check_command: make check", "lanes: verify=true", "review=" + load.DefaultReview} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor should print %q:\n%s", want, out)
		}
	}
	if out := mustCLI(t, "unload"); !strings.Contains(out, "unload: ok") {
		t.Errorf("unload:\n%s", out)
	}
	if load.SkillDirExists(root, load.DefaultOrchestrator) {
		t.Error("unload should remove the skills load installed")
	}
}

func TestEvalCompareFailsOnARegression(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, pass bool) string {
		passed := 0
		if pass {
			passed = 1
		}
		data, err := json.Marshal(eval.Result{
			At: time.Now(), Suite: "fixtures", Total: 1, Passed: passed,
			Fixtures: map[string]eval.Score{"trivial-bug": {Name: "trivial-bug", Pass: pass, Checks: map[string]bool{"gates": pass}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		mustWrite(t, path, string(data))
		return path
	}
	good, bad := write("good.json", true), write("bad.json", false)
	if out := mustCLI(t, "eval", "compare", good, good); !strings.Contains(out, "unchanged") {
		t.Errorf("comparing a result with itself:\n%s", out)
	}
	out, err := cli(t, "eval", "compare", good, bad)
	if err == nil {
		t.Fatalf("a fixture that stopped passing must fail the command:\n%s", out)
	}
	if !strings.Contains(out, "trivial-bug: true → false") {
		t.Errorf("the report should still be printed:\n%s", out)
	}
	if _, err := cli(t, "eval", "compare", good, filepath.Join(dir, "missing.json")); err == nil {
		t.Error("a missing result file must be an error")
	}
}

func TestEvalSummaryReadsTheRunsOfThisRepository(t *testing.T) {
	root := commandRepo(t, "")
	mustCLI(t, "start", "add a thing")
	if out := mustCLI(t, "eval", "summary"); !strings.Contains(out, latestRun(t, root).Slug) {
		t.Errorf("summary should list the run:\n%s", out)
	}
}

func TestAgentSmokeRunsTheConfiguredAgent(t *testing.T) {
	echo, err := exec.LookPath("echo")
	if err != nil {
		t.Skip("echo not installed")
	}
	commandRepo(t, "[watch]\nagent = \"custom\"\nagent_bin = \""+echo+"\"\nagent_args = [\"ok\"]\n")
	out := mustCLI(t, "agent", "smoke")
	if !strings.Contains(out, "exit: 0") || !strings.Contains(out, "ok") {
		t.Errorf("agent smoke:\n%s", out)
	}

	mustWrite(t, filepath.Join(".simple-factory", "config.toml"), "[watch]\nagent = \"custom\"\nagent_bin = \""+echo+"\"\nagent_args = [\"nope\"]\n")
	refused(t, "smoke failed", "agent", "smoke")
}

func TestPostAttachmentSendsTheFileAndReturnsItsURL(t *testing.T) {
	var gotAuth, gotType, gotBody string
	var gotQuery map[string][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotType, gotQuery = r.Header.Get("Authorization"), r.Header.Get("Content-Type"), r.URL.Query()
		var b bytes.Buffer
		_, _ = b.ReadFrom(r.Body)
		gotBody = b.String()
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"url":"https://example.com/assets/1"}`))
	}))
	defer srv.Close()
	file := filepath.Join(t.TempDir(), "after.png")
	mustWrite(t, file, "png-bytes")

	url, err := postAttachment(srv.URL, "tok", 42, file)
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://example.com/assets/1" {
		t.Errorf("url = %q", url)
	}
	if gotAuth != "Bearer tok" || gotType != "image/png" || gotBody != "png-bytes" {
		t.Errorf("request: auth %q type %q body %q", gotAuth, gotType, gotBody)
	}
	if gotQuery["name"][0] != "after.png" || gotQuery["repository_id"][0] != "42" {
		t.Errorf("query = %v", gotQuery)
	}
}

func TestPostAttachmentReportsARefusedOrUnreadableAnswer(t *testing.T) {
	answers := map[string]struct {
		status int
		body   string
	}{
		"HTTP 403":     {http.StatusForbidden, "no access"},
		"parse upload": {http.StatusOK, "<html>"},
		"missing url":  {http.StatusOK, `{"id":1}`},
	}
	file := filepath.Join(t.TempDir(), "after.png")
	mustWrite(t, file, "x")
	for want, a := range answers {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(a.status)
			_, _ = w.Write([]byte(a.body))
		}))
		_, err := postAttachment(srv.URL, "tok", 1, file)
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("answer %d %q: error should mention %q, got %v", a.status, a.body, want, err)
		}
	}
	if _, err := postAttachment("http://127.0.0.1:1", "tok", 1, filepath.Join(t.TempDir(), "gone.png")); err == nil {
		t.Error("a file that does not exist must be an error")
	}
}

func TestRunCommandHandsTheRunToTheAgentAndReportsWhereItStopped(t *testing.T) {
	echo, err := exec.LookPath("echo")
	if err != nil {
		t.Skip("echo not installed")
	}
	root := commandRepo(t, "[watch]\nagent = \"custom\"\nagent_bin = \""+echo+"\"\nagent_args = [\"I did nothing\"]\n")

	// This agent only talks, so the run stays where it started and the command must say so.
	out, err := cli(t, "run", "add", "a", "thing")
	if err == nil || !strings.Contains(err.Error(), "stopped at sourced") {
		t.Fatalf("run should report a run that did not reach a PR: %v\n%s", err, out)
	}
	run := latestRun(t, root)
	if !run.Meta.Autonomous {
		t.Error("a run started by `run` is autonomous")
	}
	if !strings.Contains(out, "run "+run.Slug+": problem phase") {
		t.Errorf("run should say which run and phase it is driving:\n%s", out)
	}
	logged, err := os.ReadFile(run.Path("agent.log"))
	if err != nil || !strings.Contains(string(logged), "I did nothing") {
		t.Errorf("what the agent printed belongs in agent.log: %v\n%s", err, logged)
	}

	// Once the PR exists, continuing the run reports it instead of starting over.
	run.Meta.Status, run.Meta.PRURL = state.PROpened, "https://example.com/acme/shop/pull/9"
	if err := run.Save(); err != nil {
		t.Fatal(err)
	}
	if out := mustCLI(t, "run", "--resume", run.Slug); !strings.Contains(out, "draft PR: https://example.com/acme/shop/pull/9") {
		t.Errorf("run --resume:\n%s", out)
	}
	refused(t, "does not take a source argument", "run", "--resume", run.Slug, "extra")
	refused(t, "load meta", "run", "--resume", "no-such-run")
	refused(t, "agent", "run", "--agent", "no-such-agent", "another thing")
}

func TestRunResumeRefusesFastLaneRuns(t *testing.T) {
	root := commandRepo(t, "[watch]\nagent = \"custom\"\nagent_bin = \"/bin/sh\"\nagent_args = [\"-c\", \"true\"]\n")
	mustCLI(t, "start", "quick fix")
	run := latestRun(t, root)
	mustWrite(t, run.Path("problem.md"), "# Summary\n\n**Type:** bug\n\nSmall.\n")
	mustCLI(t, "submit", "problem")
	mustCLI(t, "approve", "problem", "--user-said-yes", "--fast")
	refused(t, "fast-lane", "run", "--resume", run.Slug)
}

func TestPRRefusesUncommittedChangesEvenAfterCheckPassed(t *testing.T) {
	root := commandRepo(t, "check_command = \"true\"\n\n[lanes]\nworktree = false\n")
	fakeGH(t)
	mustCLI(t, "start", "fix a bug")
	run := latestRun(t, root)
	mustWrite(t, run.Path("problem.md"), "# Summary\n\n**Type:** bug\n\nBroken.\n")
	mustCLI(t, "submit", "problem")
	mustCLI(t, "approve", "problem", "--user-said-yes", "--fast")
	mustWrite(t, run.Path("standards-check.md"), "## Standards check\n")
	mustWrite(t, run.Path(state.VerifyAcceptanceFile), "- [pass] Works: checked\n")

	// Edit a tracked file and run check WITHOUT committing.
	mustWrite(t, filepath.Join(root, "README.md"), "uncommitted fix\n")
	mustCLI(t, "check")
	mustCLI(t, "submit", "code")
	mustCLI(t, "approve", "code", "--user-said-yes")

	refused(t, "uncommitted changes", "pr")
}

func TestPRDoesNotResetAnExistingBranch(t *testing.T) {
	root := commandRepo(t, "check_command = \"true\"\n\n[lanes]\nverify = false\nworktree = false\n")
	localPushOrigin(t, root)
	fakeGH(t)
	mustCLI(t, "start", "fix existing branch")
	run := latestRun(t, root)
	toPlanApproved(t, run, "bug", "--user-said-yes")

	// Create the ship branch ahead of main with a unique commit, then switch back to main.
	branch := "tester/simple-factory/" + run.Slug
	runGit(t, root, "checkout", "-b", branch)
	mustWrite(t, filepath.Join(root, "keep.txt"), "do not lose me\n")
	runGit(t, root, "add", "keep.txt")
	runGit(t, root, "commit", "-m", "existing commit")
	wantHead, err := repoutil.GitOutput(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "checkout", "-")

	mustWrite(t, run.Path("standards-check.md"), "## Standards check\n")
	mustCLI(t, "submit", "code")
	mustCLI(t, "approve", "code", "--user-said-yes")
	mustWrite(t, run.Path("review.md"), "# Review\n")
	mustCLI(t, "submit", "review")
	mustCLI(t, "approve", "review", "--user-said-yes")

	refused(t, "differs from the reviewed commit", "pr")
	gotHead, err := repoutil.GitOutput(root, "rev-parse", branch)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(gotHead) != strings.TrimSpace(wantHead) {
		t.Fatalf("pr reset existing branch %s: got %s, want %s", branch, strings.TrimSpace(gotHead), strings.TrimSpace(wantHead))
	}
}

func TestCheckConcurrentStdoutAndStderrIsRaceFree(t *testing.T) {
	root := commandRepo(t, "check_command = \"echo out1; echo err1 >&2; echo out2; echo err2 >&2\"\n\n[lanes]\nworktree = false\n")
	mustCLI(t, "start", "race check")
	run := latestRun(t, root)
	toPlanApproved(t, run, "bug", "--user-said-yes")
	if out := mustCLI(t, "check"); !strings.Contains(out, "check: ok") {
		t.Fatalf("check failed:\n%s", out)
	}
}

func TestSubmitWaiverFailureDoesNotLeaveAWaiverFile(t *testing.T) {
	root := commandRepo(t, "check_command = \"true\"\n\n[lanes]\nworktree = false\n")
	mustCLI(t, "start", "waiver atomicity")
	run := latestRun(t, root)
	// Wrong status (still sourced): must refuse AND not create verify-waiver.md.
	refused(t, "illegal submit code", "submit", "code", "--waive-verify", "trying too early")
	if run.HasArtifact(state.VerifyWaiverFile) {
		t.Fatal("failed submit --waive-verify must not leave verify-waiver.md behind")
	}
}

func TestWatchOnceLooksForLabelledIssuesAndExits(t *testing.T) {
	root := commandRepo(t, "[watch]\nlabel = \"bot\"\n")
	fakeGH(t)
	refused(t, "cannot read owner and repository", "watch", "--once")

	runGit(t, root, "remote", "set-url", "origin", "git@github.example.com:acme/shop.git")
	out := mustCLI(t, "watch", "--once")
	if !strings.Contains(out, `watching acme/shop on github.example.com for label "bot"`) {
		t.Errorf("watch should say what it watches:\n%s", out)
	}
	if runs, _ := state.ListSlugs(root); len(runs) != 0 {
		t.Errorf("no issue was labelled, so no run should exist: %v", runs)
	}
}

func TestGitHubDetailsFallBackToTheOriginRemote(t *testing.T) {
	root := commandRepo(t, "")
	fakeGH(t) // answers `auth token` and the repository id, and fails `repo view`
	for remote, want := range map[string][2]string{
		"git@github.example.com:acme/shop.git":     {"github.example.com", "acme/shop"},
		"https://github.example.com/acme/shop.git": {"github.example.com", "acme/shop"},
	} {
		runGit(t, root, "remote", "set-url", "origin", remote)
		host, err := ghHost(root)
		if err != nil || host != want[0] {
			t.Errorf("%s: host %q, %v", remote, host, err)
		}
		nwo, err := ghRepoNameWithOwner(root)
		if err != nil || nwo != want[1] {
			t.Errorf("%s: name %q, %v", remote, nwo, err)
		}
	}
	if id, err := ghRepoID(root, "github.example.com"); err != nil || id != 42 {
		t.Errorf("repository id = %d, %v", id, err)
	}
	if tok, err := ghAuthToken("github.example.com"); err != nil || tok != "tok" {
		t.Errorf("token = %q, %v", tok, err)
	}
	if got := uploadsEndpoint("github.example.com"); got != "https://uploads.github.example.com/user-attachments/assets" {
		t.Errorf("enterprise endpoint = %q", got)
	}
	if got := uploadsEndpoint("https://GitHub.com/"); got != "https://uploads.github.com/user-attachments/assets" {
		t.Errorf("github.com endpoint = %q", got)
	}
}

func TestGHHelpersPassEnterpriseHostViaGHHostEnv(t *testing.T) {
	root := commandRepo(t, "")
	runGit(t, root, "remote", "set-url", "origin", "git@ghe.example.internal:acme/shop.git")

	dir := t.TempDir()
	logPath := filepath.Join(dir, "gh.log")
	script := `#!/bin/sh
echo "GH_HOST=$GH_HOST ARGS=$*" >> "` + logPath + `"
case "$1 $2" in
  "auth token") echo "ghe-tok" ;;
  "api repos/acme/shop") echo 99 ;;
  "api user") echo "ghe-user" ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_HOST", "github.com")

	if u := resolvePRUser(root); u != "ghe-user" {
		t.Fatalf("resolvePRUser = %q, want ghe-user", u)
	}
	if tok, err := ghAuthToken("ghe.example.internal"); err != nil || tok != "ghe-tok" {
		t.Fatalf("ghAuthToken = %q, %v", tok, err)
	}
	if id, err := ghRepoID(root, "ghe.example.internal"); err != nil || id != 99 {
		t.Fatalf("ghRepoID = %d, %v", id, err)
	}
	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"GH_HOST=ghe.example.internal ARGS=api user",
		"GH_HOST=ghe.example.internal ARGS=auth token",
		"GH_HOST=ghe.example.internal ARGS=api repos/acme/shop",
	} {
		if !strings.Contains(string(logged), want) {
			t.Errorf("expected %q in gh log:\n%s", want, logged)
		}
	}
}

func TestPRUserFallsBackToTheGitIdentityWhenGHCannotSay(t *testing.T) {
	root := commandRepo(t, "")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if got := resolvePRUser(root); got != "t" {
		t.Errorf("with no gh login the name before the @ of user.email is used, got %q", got)
	}
	runGit(t, root, "config", "user.email", "")
	if got := resolvePRUser(root); got != "t" {
		t.Errorf("with no email user.name is used, got %q", got)
	}
}
