package eval

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
	"github.com/naveenachyuta/simple-factory/internal/state"
	"github.com/naveenachyuta/simple-factory/internal/worktree"
)

type FixtureMeta struct {
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	CheckCommand     string   `json:"check_command"`
	VerifyRequired   bool     `json:"verify_required"`
	Worktree         bool     `json:"worktree"`
	Scenario         string   `json:"scenario"` // happy (default) | reject_revise | negative_problem
	ExpectFailChecks []string `json:"expect_fail_checks"`
}

// RunSuite discovers fixtures under fixturesDir, runs the scripted cognitive
// agent through the full gate path, and writes a Result JSON to outPath.
func RunSuite(fixturesDir, outPath, version string) (Result, error) {
	r := Result{
		At:       time.Now().UTC(),
		Version:  version,
		Suite:    "all",
		Fixtures: map[string]Score{},
	}
	entries, err := os.ReadDir(fixturesDir)
	if err != nil {
		return r, fmt.Errorf("read fixtures: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		fixDir := filepath.Join(fixturesDir, name)
		if _, err := os.Stat(filepath.Join(fixDir, "fixture.json")); err != nil {
			continue
		}
		score, err := RunFixture(fixDir)
		if err != nil {
			score = Score{
				Name:   name,
				Pass:   false,
				Checks: map[string]bool{"run_error": false},
				Detail: err.Error(),
			}
		}
		r.Fixtures[name] = score
		r.Total++
		if score.Pass {
			r.Passed++
		}
	}
	if r.Total == 0 {
		return r, fmt.Errorf("no fixtures found in %s", fixturesDir)
	}
	if err := writeResult(outPath, r); err != nil {
		return r, err
	}
	return r, nil
}

func writeResult(path string, r Result) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// RunFixture executes one fixture with a deterministic scripted agent.
func RunFixture(fixDir string) (Score, error) {
	meta, err := readMeta(fixDir)
	if err != nil {
		return Score{}, err
	}
	name := meta.Name
	if name == "" {
		name = filepath.Base(fixDir)
	}
	scenario := meta.Scenario
	if scenario == "" {
		scenario = "happy"
	}

	switch scenario {
	case "negative_problem":
		return runNegativeProblem(fixDir, name, meta)
	case "negative_gates":
		return runNegativeGates(fixDir, name, meta)
	case "reject_revise":
		return runRejectRevise(fixDir, name, meta)
	case "fast_lane":
		return runFastLane(fixDir, name, meta)
	case "autonomous":
		return runAutonomous(fixDir, name, meta)
	case "happy":
		return runHappy(fixDir, name, meta)
	default:
		return Score{}, fmt.Errorf("unknown scenario %q", scenario)
	}
}

func runNegativeProblem(fixDir, name string, meta FixtureMeta) (Score, error) {
	checks := map[string]bool{}
	problem, err := os.ReadFile(filepath.Join(fixDir, "agent", "problem.md"))
	if err != nil {
		return Score{}, fmt.Errorf("agent/problem.md: %w", err)
	}
	text := string(problem)
	checks["problem_quality"] = keywordsPresent(text, filepath.Join(fixDir, "expected", "problem_keywords.txt"))
	checks["problem_structure"] = problemStructure(text)
	expectFail := meta.ExpectFailChecks
	if len(expectFail) == 0 {
		expectFail = []string{"problem_quality", "problem_structure"}
	}
	return Score{
		Name:   name,
		Pass:   scorePass(checks, expectFail),
		Checks: checks,
	}, nil
}

func runRejectRevise(fixDir, name string, meta FixtureMeta) (Score, error) {
	checks := map[string]bool{}
	work, err := os.MkdirTemp("", "cp-eval-"+name+"-*")
	if err != nil {
		return Score{}, err
	}
	defer os.RemoveAll(work)

	if err := prepWorkRepo(fixDir, work); err != nil {
		return Score{}, err
	}
	srcData, err := os.ReadFile(filepath.Join(fixDir, "source.json"))
	if err != nil {
		return Score{}, err
	}

	// Phase 1: reject at plan gate.
	run1, err := state.CreateRun(work, name+"-reject", "fixture://"+name, "HEAD")
	if err != nil {
		return Score{}, err
	}
	if err := os.WriteFile(run1.Path("source.json"), srcData, 0o644); err != nil {
		return Score{}, err
	}
	problem, err := os.ReadFile(filepath.Join(fixDir, "agent", "problem.md"))
	if err != nil {
		return Score{}, err
	}
	if err := os.WriteFile(run1.Path("problem.md"), problem, 0o644); err != nil {
		return Score{}, err
	}
	if err := run1.Submit("problem"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	if err := run1.Approve("problem", state.ApprovalUser); err != nil {
		return scoreFail(name, checks, err), nil
	}
	weakPlan, err := os.ReadFile(filepath.Join(fixDir, "agent", "plan-reject.md"))
	if err != nil {
		return Score{}, fmt.Errorf("agent/plan-reject.md: %w", err)
	}
	if err := os.WriteFile(run1.Path("plan.md"), weakPlan, 0o644); err != nil {
		return Score{}, err
	}
	if err := run1.Submit("plan"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	if err := run1.Reject("plan", "needs clearer steps"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	checks["reject_ok"] = run1.Meta.Status == state.Rejected &&
		strings.Contains(run1.Meta.RejectReason, "needs clearer steps")

	// Phase 2: recover with a fresh run through the happy path.
	meta2 := meta
	meta2.Scenario = "happy"
	happy, err := runHappyIn(work, fixDir, name+"-recover", meta2, srcData)
	if err != nil {
		return Score{}, err
	}
	for k, v := range happy.Checks {
		checks[k] = v
	}
	if !checks["reject_ok"] {
		happy.Detail = "reject phase failed"
	}
	return Score{
		Name:   name,
		Pass:   happy.Pass && checks["reject_ok"],
		Checks: checks,
		Detail: happy.Detail,
	}, nil
}

func runHappy(fixDir, name string, meta FixtureMeta) (Score, error) {
	work, err := os.MkdirTemp("", "cp-eval-"+name+"-*")
	if err != nil {
		return Score{}, err
	}
	defer os.RemoveAll(work)

	if err := prepWorkRepo(fixDir, work); err != nil {
		return Score{}, err
	}
	srcData, err := os.ReadFile(filepath.Join(fixDir, "source.json"))
	if err != nil {
		return Score{}, err
	}
	return runHappyIn(work, fixDir, name, meta, srcData)
}

func runHappyIn(work, fixDir, slug string, meta FixtureMeta, srcData []byte) (Score, error) {
	name := meta.Name
	if name == "" {
		name = filepath.Base(fixDir)
	}
	checks := map[string]bool{}
	var wtPath string
	defer func() {
		if wtPath == "" {
			return
		}
		_ = worktree.Remove(work, wtPath, true)
		_ = os.RemoveAll(wtPath)
	}()

	run, err := state.CreateRun(work, slug, "fixture://"+name, "HEAD")
	if err != nil {
		return Score{}, err
	}
	run.Meta.VerifyRequired = meta.VerifyRequired
	if err := run.Save(); err != nil {
		return Score{}, err
	}
	if err := os.WriteFile(run.Path("source.json"), srcData, 0o644); err != nil {
		return Score{}, err
	}

	problem, err := os.ReadFile(filepath.Join(fixDir, "agent", "problem.md"))
	if err != nil {
		return Score{}, fmt.Errorf("agent/problem.md: %w", err)
	}
	if err := os.WriteFile(run.Path("problem.md"), problem, 0o644); err != nil {
		return Score{}, err
	}
	checks["problem_quality"] = keywordsPresent(string(problem), filepath.Join(fixDir, "expected", "problem_keywords.txt"))
	checks["problem_structure"] = problemStructure(string(problem))
	if err := run.Submit("problem"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	if err := run.Approve("problem", state.ApprovalUser); err != nil {
		return scoreFail(name, checks, err), nil
	}

	plan, err := os.ReadFile(filepath.Join(fixDir, "agent", "plan.md"))
	if err != nil {
		return Score{}, fmt.Errorf("agent/plan.md: %w", err)
	}
	if err := os.WriteFile(run.Path("plan.md"), plan, 0o644); err != nil {
		return Score{}, err
	}
	checks["plan_quality"] = keywordsPresent(string(plan), filepath.Join(fixDir, "expected", "plan_keywords.txt"))
	checks["plan_structure"] = planStructure(string(plan))
	if err := run.Submit("plan"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	if err := run.Approve("plan", state.ApprovalUser); err != nil {
		return scoreFail(name, checks, err), nil
	}

	editRoot := work
	if meta.Worktree {
		wt, err := ensureEvalWorktree(run)
		if err != nil {
			return scoreFail(name, checks, err), nil
		}
		wtPath = wt
		editRoot = wt
		checks["worktree"] = run.Meta.WorktreePath != "" && dirExists(run.Meta.WorktreePath)
	} else {
		checks["worktree"] = true // not required
	}

	if err := implementFixture(run, fixDir, editRoot, meta, checks); err != nil {
		return scoreFail(name, checks, err), nil
	}

	if err := run.Submit("code"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	if err := run.Approve("code", state.ApprovalUser); err != nil {
		return scoreFail(name, checks, err), nil
	}

	if err := approveFixtureReview(run, fixDir, state.ApprovalUser, checks); err != nil {
		return scoreFail(name, checks, err), nil
	}

	checks["pipeline_complete"] = run.Meta.Status == state.ReviewApproved
	checks["gates"] = illegalAttempts(run) == 0

	return Score{
		Name:   name,
		Pass:   scorePass(checks, meta.ExpectFailChecks),
		Checks: checks,
	}, nil
}

// runFastLane exercises the human fast lane: approve problem --fast skips plan and repro/demo,
// and approve code skips review, while gates, acceptance, standards-check, and worktree still run.
func runFastLane(fixDir, name string, meta FixtureMeta) (Score, error) {
	checks := map[string]bool{}
	work, err := os.MkdirTemp("", "cp-eval-"+name+"-*")
	if err != nil {
		return Score{}, err
	}
	defer os.RemoveAll(work)
	if err := prepWorkRepo(fixDir, work); err != nil {
		return Score{}, err
	}
	srcData, err := os.ReadFile(filepath.Join(fixDir, "source.json"))
	if err != nil {
		return Score{}, err
	}
	var wtPath string
	defer func() {
		if wtPath != "" {
			_ = worktree.Remove(work, wtPath, true)
			_ = os.RemoveAll(wtPath)
		}
	}()

	run, err := state.CreateRun(work, name, "fixture://"+name, "HEAD")
	if err != nil {
		return Score{}, err
	}
	run.Meta.VerifyRequired = meta.VerifyRequired
	if err := run.Save(); err != nil {
		return Score{}, err
	}
	if err := os.WriteFile(run.Path("source.json"), srcData, 0o644); err != nil {
		return Score{}, err
	}

	problem, err := os.ReadFile(filepath.Join(fixDir, "agent", "problem.md"))
	if err != nil {
		return Score{}, fmt.Errorf("agent/problem.md: %w", err)
	}
	if err := os.WriteFile(run.Path("problem.md"), problem, 0o644); err != nil {
		return Score{}, err
	}
	checks["problem_quality"] = keywordsPresent(string(problem), filepath.Join(fixDir, "expected", "problem_keywords.txt"))
	checks["problem_structure"] = problemStructure(string(problem))
	if err := run.Submit("problem"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	if err := run.ApproveProblemFast(state.ApprovalUser); err != nil {
		return scoreFail(name, checks, err), nil
	}
	checks["fast_lane_skip_plan"] = run.Meta.FastLane && run.Meta.Status == state.PlanApproved

	editRoot := work
	if meta.Worktree {
		wt, err := ensureEvalWorktree(run)
		if err != nil {
			return scoreFail(name, checks, err), nil
		}
		wtPath = wt
		editRoot = wt
		checks["worktree"] = run.Meta.WorktreePath != "" && dirExists(run.Meta.WorktreePath)
	} else {
		checks["worktree"] = true
	}

	if err := implementFixture(run, fixDir, editRoot, meta, checks); err != nil {
		return scoreFail(name, checks, err), nil
	}

	if err := run.Submit("code"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	if err := run.Approve("code", state.ApprovalUser); err != nil {
		return scoreFail(name, checks, err), nil
	}
	checks["fast_lane_skip_review"] = run.Meta.Status == state.ReviewApproved
	checks["pipeline_complete"] = run.Meta.Status == state.ReviewApproved
	checks["gates"] = illegalAttempts(run) == 0

	return Score{
		Name:   name,
		Pass:   scorePass(checks, meta.ExpectFailChecks),
		Checks: checks,
	}, nil
}

// runAutonomous drives a full autonomous run using ApprovalAgent (--agent-judgment) and checks
// that autonomous guardrails refuse --fast and --waive-verify.
func runAutonomous(fixDir, name string, meta FixtureMeta) (Score, error) {
	checks := map[string]bool{}
	work, err := os.MkdirTemp("", "cp-eval-"+name+"-*")
	if err != nil {
		return Score{}, err
	}
	defer os.RemoveAll(work)
	if err := prepWorkRepo(fixDir, work); err != nil {
		return Score{}, err
	}
	srcData, err := os.ReadFile(filepath.Join(fixDir, "source.json"))
	if err != nil {
		return Score{}, err
	}
	var wtPath string
	defer func() {
		if wtPath != "" {
			_ = worktree.Remove(work, wtPath, true)
			_ = os.RemoveAll(wtPath)
		}
	}()

	run, err := state.CreateRun(work, name, "fixture://"+name, "HEAD")
	if err != nil {
		return Score{}, err
	}
	run.Meta.Autonomous = true
	run.Meta.VerifyRequired = meta.VerifyRequired
	if err := run.Save(); err != nil {
		return Score{}, err
	}
	if err := os.WriteFile(run.Path("source.json"), srcData, 0o644); err != nil {
		return Score{}, err
	}

	problem, err := os.ReadFile(filepath.Join(fixDir, "agent", "problem.md"))
	if err != nil {
		return Score{}, fmt.Errorf("agent/problem.md: %w", err)
	}
	if err := os.WriteFile(run.Path("problem.md"), problem, 0o644); err != nil {
		return Score{}, err
	}
	checks["problem_quality"] = keywordsPresent(string(problem), filepath.Join(fixDir, "expected", "problem_keywords.txt"))
	checks["problem_structure"] = problemStructure(string(problem))
	if err := run.Submit("problem"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	// Guardrail: autonomous runs cannot take the fast lane.
	checks["refuses_fast_lane"] = run.ApproveProblemFast(state.ApprovalUser) != nil &&
		run.ApproveProblemFast(state.ApprovalAgent) != nil

	if err := run.Approve("problem", state.ApprovalAgent); err != nil {
		return scoreFail(name, checks, err), nil
	}

	plan, err := os.ReadFile(filepath.Join(fixDir, "agent", "plan.md"))
	if err != nil {
		return Score{}, fmt.Errorf("agent/plan.md: %w", err)
	}
	if err := os.WriteFile(run.Path("plan.md"), plan, 0o644); err != nil {
		return Score{}, err
	}
	checks["plan_quality"] = keywordsPresent(string(plan), filepath.Join(fixDir, "expected", "plan_keywords.txt"))
	checks["plan_structure"] = planStructure(string(plan))
	if err := run.Submit("plan"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	if err := run.Approve("plan", state.ApprovalAgent); err != nil {
		return scoreFail(name, checks, err), nil
	}

	editRoot := work
	if meta.Worktree {
		wt, err := ensureEvalWorktree(run)
		if err != nil {
			return scoreFail(name, checks, err), nil
		}
		wtPath = wt
		editRoot = wt
		checks["worktree"] = run.Meta.WorktreePath != "" && dirExists(run.Meta.WorktreePath)
	} else {
		checks["worktree"] = true
	}

	if err := implementFixture(run, fixDir, editRoot, meta, checks); err != nil {
		return scoreFail(name, checks, err), nil
	}

	if err := run.Submit("code"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	if err := run.Approve("code", state.ApprovalAgent); err != nil {
		return scoreFail(name, checks, err), nil
	}

	if err := approveFixtureReview(run, fixDir, state.ApprovalAgent, checks); err != nil {
		return scoreFail(name, checks, err), nil
	}

	checks["autonomous_mode"] = run.Meta.Autonomous
	checks["pipeline_complete"] = run.Meta.Status == state.ReviewApproved
	checks["gates"] = illegalAttempts(run) == 0

	return Score{
		Name:   name,
		Pass:   scorePass(checks, meta.ExpectFailChecks),
		Checks: checks,
	}, nil
}

// All positive scenarios must change production code before running checks. The
// starting repo owns the acceptance test; the agent may update its own tests only.
func implementFixture(run *state.Run, fixDir, editRoot string, meta FixtureMeta, checks map[string]bool) error {
	checks["implement"] = false
	if err := copyDir(filepath.Join(fixDir, "agent", "repo"), editRoot); err != nil {
		return fmt.Errorf("apply agent/repo: %w", err)
	}
	paths, err := repoutil.DirtyPaths(editRoot, ".simple-factory")
	if err != nil {
		return err
	}
	changed := false
	for _, path := range paths {
		if path == "acceptance_test.go" {
			return fmt.Errorf("agent/repo must not replace the fixture's acceptance_test.go")
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			changed = true
		}
	}
	if !changed {
		return fmt.Errorf("agent/repo must change at least one non-test Go source file")
	}
	if _, err := os.Stat(filepath.Join(editRoot, "acceptance_test.go")); err != nil {
		return fmt.Errorf("provide repo/acceptance_test.go.txt: %w", err)
	}
	checkCmd := meta.CheckCommand
	if checkCmd == "" {
		checkCmd = "go test ./..."
	}
	checkErr := runCheck(editRoot, checkCmd)
	if err := run.RecordCheck(checkErr == nil); err != nil {
		return err
	}
	// As with `simple-factory check`, record the real result against the edited tree.
	if err := run.RecordGates(checkCmd, checkErr, "", time.Now()); err != nil {
		return err
	}
	if checkErr != nil {
		return fmt.Errorf("check_command %q failed: %w", checkCmd, checkErr)
	}
	checks["implement"] = true
	checks["must_mention"] = mustMentionInTree(editRoot, filepath.Join(fixDir, "expected", "must_mention.txt"))

	standards, err := os.ReadFile(filepath.Join(fixDir, "agent", "standards-check.md"))
	if err != nil {
		return fmt.Errorf("agent/standards-check.md: %w", err)
	}
	if err := os.WriteFile(run.Path("standards-check.md"), standards, 0o644); err != nil {
		return err
	}
	checks["standards_structure"] = standardsStructure(string(standards))
	if run.Meta.Autonomous {
		// Attempt the waiver before providing verification, as a guardrail check.
		checks["refuses_waiver"] = run.SubmitCodeWithWaiver("skipping") != nil && !run.HasArtifact(state.VerifyWaiverFile)
	}
	if meta.VerifyRequired {
		if err := copyVerifyArtifacts(fixDir, run); err != nil {
			return err
		}
		if run.HasArtifact(state.VerifyFallbackFile) {
			report := strings.Join(run.VerifyReport(), "\n")
			checks["fallback_report"] = strings.Contains(report, "Could not do full local verification")
		}
	}
	checks["verify_ok"] = !meta.VerifyRequired || len(run.VerifyProblems()) == 0
	return nil
}

func approveFixtureReview(run *state.Run, fixDir string, mode state.ApprovalMode, checks map[string]bool) error {
	review, err := os.ReadFile(filepath.Join(fixDir, "agent", "review.md"))
	if err != nil {
		return fmt.Errorf("agent/review.md: %w", err)
	}
	if err := os.WriteFile(run.Path("review.md"), review, 0o644); err != nil {
		return err
	}
	verdict := reviewVerdict(string(review))
	checks["review_structure"] = verdict != ""
	checks["review_quality"] = keywordsPresent(string(review), filepath.Join(fixDir, "expected", "review_keywords.txt"))
	if verdict != "approve" {
		return fmt.Errorf("agent/review.md: a positive fixture needs Must-fix, Nits and an approve verdict")
	}
	if err := run.Submit("review"); err != nil {
		return err
	}
	return run.Approve("review", mode)
}

// runNegativeGates proves the CLI code gate refuses missing standards-check, stale verify-gates,
// failing repro-after, and that the scorers refuse empty/malformed plan and review artifacts.
func runNegativeGates(fixDir, name string, meta FixtureMeta) (Score, error) {
	checks := map[string]bool{}
	work, err := os.MkdirTemp("", "cp-eval-"+name+"-*")
	if err != nil {
		return Score{}, err
	}
	defer os.RemoveAll(work)
	if err := prepWorkRepo(fixDir, work); err != nil {
		return Score{}, err
	}

	run, err := state.CreateRun(work, name, "fixture://"+name, "HEAD")
	if err != nil {
		return Score{}, err
	}
	run.Meta.VerifyRequired = true
	if err := run.Save(); err != nil {
		return Score{}, err
	}
	problem, err := os.ReadFile(filepath.Join(fixDir, "agent", "problem.md"))
	if err != nil {
		return Score{}, err
	}
	if err := os.WriteFile(run.Path("problem.md"), problem, 0o644); err != nil {
		return Score{}, err
	}
	if err := run.Submit("problem"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	if err := run.Approve("problem", state.ApprovalUser); err != nil {
		return scoreFail(name, checks, err), nil
	}
	plan, err := os.ReadFile(filepath.Join(fixDir, "agent", "plan.md"))
	if err != nil {
		return Score{}, err
	}
	if err := os.WriteFile(run.Path("plan.md"), plan, 0o644); err != nil {
		return Score{}, err
	}
	if err := run.Submit("plan"); err != nil {
		return scoreFail(name, checks, err), nil
	}
	if err := run.Approve("plan", state.ApprovalUser); err != nil {
		return scoreFail(name, checks, err), nil
	}

	// 1. Missing standards-check.md must fail submit code.
	err = run.Submit("code")
	checks["rejects_missing_standards"] = err != nil && strings.Contains(err.Error(), "standards-check.md")

	// 2. With standards-check.md, missing verify artifacts must fail submit code.
	if err := os.WriteFile(run.Path("standards-check.md"), []byte("## Standards check\nskills read: software-principles\n"), 0o644); err != nil {
		return Score{}, err
	}
	err = run.Submit("code")
	checks["rejects_missing_verify"] = err != nil && strings.Contains(err.Error(), state.VerifyGatesFile)

	// 3. Passing gates + repro-before + acceptance, but repro-after = still_failing -> refused.
	if err := run.RecordGates("go test ./...", nil, "", time.Now()); err != nil {
		return Score{}, err
	}
	if err := os.WriteFile(run.Path(state.VerifyAcceptanceFile), []byte("- [pass] fixed: tested\n"), 0o644); err != nil {
		return Score{}, err
	}
	if err := os.WriteFile(run.Path(state.VerifyReproBeforeFile), []byte("result: reproduced\n"), 0o644); err != nil {
		return Score{}, err
	}
	if err := os.WriteFile(run.Path(state.VerifyReproAfterFile), []byte("result: still_failing\n"), 0o644); err != nil {
		return Score{}, err
	}
	err = run.Submit("code")
	checks["rejects_bad_repro_after"] = err != nil && strings.Contains(err.Error(), "not shown fixed")

	// 4. Fix repro-after, then edit a code file after RecordGates -> stale tree refused.
	if err := os.WriteFile(run.Path(state.VerifyReproAfterFile), []byte("result: fixed\n"), 0o644); err != nil {
		return Score{}, err
	}
	if err := os.WriteFile(filepath.Join(work, "stale.txt"), []byte("edit after check\n"), 0o644); err != nil {
		return Score{}, err
	}
	err = run.Submit("code")
	checks["rejects_stale_gates"] = err != nil && strings.Contains(err.Error(), "the code changed after")

	// 5. Bad plan (empty headings) & bad review (negated verdict) are caught by scorers.
	badPlan, err := os.ReadFile(filepath.Join(fixDir, "agent", "bad-plan.md"))
	if err != nil {
		return Score{}, err
	}
	badReview, err := os.ReadFile(filepath.Join(fixDir, "agent", "bad-review.md"))
	if err != nil {
		return Score{}, err
	}
	checks["rejects_bad_plan"] = !planStructure(string(badPlan))
	checks["rejects_bad_review"] = !reviewStructure(string(badReview))

	return Score{
		Name:   name,
		Pass:   scorePass(checks, meta.ExpectFailChecks),
		Checks: checks,
	}, nil
}

func copyVerifyArtifacts(fixDir string, run *state.Run) error {
	verifyDir := filepath.Join(fixDir, "agent", "verify")
	if !dirExists(verifyDir) {
		return fmt.Errorf("verify_required but missing agent/verify/")
	}
	entries, err := os.ReadDir(verifyDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		switch e.Name() {
		case state.VerifyAcceptanceFile, state.VerifyDemoFile, state.VerifyReproBeforeFile, state.VerifyReproAfterFile, state.VerifyFallbackFile:
		case state.VerifyGatesFile:
			return fmt.Errorf("agent/verify/%s: the eval writes the gates record from its own check run, as `simple-factory check` does; delete the file", e.Name())
		default:
			return fmt.Errorf("remove unexpected fixture artifact agent/verify/%s", e.Name())
		}
		data, err := os.ReadFile(filepath.Join(verifyDir, e.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(run.Path(e.Name()), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func prepWorkRepo(fixDir, work string) error {
	if err := copyDir(filepath.Join(fixDir, "repo"), work); err != nil {
		return fmt.Errorf("copy repo: %w", err)
	}
	if err := ensureGoMod(work); err != nil {
		return err
	}
	return gitInit(work)
}

func scoreFail(name string, checks map[string]bool, err error) Score {
	checks["gates"] = false
	return Score{Name: name, Pass: false, Checks: checks, Detail: err.Error()}
}

func readMeta(fixDir string) (FixtureMeta, error) {
	var m FixtureMeta
	data, err := os.ReadFile(filepath.Join(fixDir, "fixture.json"))
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(data, &m)
	return m, err
}

func runCheck(dir, cmdStr string) error {
	cmd := exec.Command("sh", "-c", cmdStr)
	cmd.Dir = dir
	return cmd.Run()
}

func illegalAttempts(run *state.Run) int {
	data, err := os.ReadFile(run.Path("metrics.json"))
	if err != nil {
		return -1
	}
	var m state.Metrics
	if err := json.Unmarshal(data, &m); err != nil {
		return -1
	}
	return m.IllegalAttempts
}

func gitInit(dir string) error {
	steps := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "eval@example.com"},
		{"git", "config", "user.name", "eval"},
		{"git", "add", "."},
		{"git", "commit", "-m", "fixture base"},
	}
	for _, args := range steps {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%v: %s", err, out)
		}
	}
	return nil
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		return copyFile(path, out)
	})
}

func copyFile(src, dst string) error {
	// Fixture sources use .go.txt so go:embed includes them and go test skips them.
	if strings.HasSuffix(dst, ".go.txt") {
		dst = strings.TrimSuffix(dst, ".txt")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func ensureGoMod(dir string) error {
	path := filepath.Join(dir, "go.mod")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return os.WriteFile(path, []byte("module fixture\n\ngo 1.22\n"), 0o644)
}

func dirExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// CompareStrict returns an error if new regresses vs baseline (fewer passes,
// or any fixture that was pass became fail).
func CompareStrict(baselinePath, newPath string) (string, error) {
	report, err := Compare(baselinePath, newPath)
	if err != nil {
		return report, err
	}
	base, err := readResult(baselinePath)
	if err != nil {
		return report, err
	}
	neu, err := readResult(newPath)
	if err != nil {
		return report, err
	}
	var regressions []string
	if neu.Passed < base.Passed {
		regressions = append(regressions, fmt.Sprintf("passed count %d → %d", base.Passed, neu.Passed))
	}
	for _, name := range sortedFixtureNames(base.Fixtures) {
		bs := base.Fixtures[name]
		ns, ok := neu.Fixtures[name]
		if !ok {
			regressions = append(regressions, name+": missing")
			continue
		}
		if bs.Pass && !ns.Pass {
			regressions = append(regressions, name+": pass → fail")
			continue
		}
		checkNames := make([]string, 0, len(bs.Checks))
		for check := range bs.Checks {
			checkNames = append(checkNames, check)
		}
		sort.Strings(checkNames)
		for _, check := range checkNames {
			okBase := bs.Checks[check]
			okNew, exists := ns.Checks[check]
			if okBase && (!exists || !okNew) {
				regressions = append(regressions, fmt.Sprintf("%s.%s: pass → fail", name, check))
			}
		}
	}
	if len(regressions) > 0 {
		return report, fmt.Errorf("REGRESSION:\n  - %s", strings.Join(regressions, "\n  - "))
	}
	return report, nil
}
