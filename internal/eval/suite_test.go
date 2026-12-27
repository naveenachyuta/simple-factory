package eval

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func fixturesRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	// internal/eval -> repo root
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	return filepath.Join(root, "eval", "fixtures")
}

func TestRunFixtureTrivialBug(t *testing.T) {
	dir := filepath.Join(fixturesRoot(t), "trivial-bug")
	score, err := RunFixture(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !score.Pass {
		t.Fatalf("fixture failed: %+v detail=%s", score.Checks, score.Detail)
	}
	for _, k := range []string{
		"problem_quality", "problem_structure",
		"plan_quality", "plan_structure",
		"implement", "must_mention", "standards_structure",
		"review_quality", "review_structure",
		"verify_ok", "worktree",
		"gates", "pipeline_complete",
	} {
		if !score.Checks[k] {
			t.Errorf("check %s failed", k)
		}
	}
}

func TestRunFixtureVerifyBug(t *testing.T) {
	dir := filepath.Join(fixturesRoot(t), "verify-bug")
	score, err := RunFixture(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !score.Pass {
		t.Fatalf("verify-bug failed: %+v detail=%s", score.Checks, score.Detail)
	}
	if !score.Checks["worktree"] || !score.Checks["verify_ok"] {
		t.Fatalf("expected worktree+verify_ok: %+v", score.Checks)
	}
}

func TestRunFixtureTrivialFeature(t *testing.T) {
	dir := filepath.Join(fixturesRoot(t), "trivial-feature")
	score, err := RunFixture(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !score.Pass {
		t.Fatalf("trivial-feature failed: %+v detail=%s", score.Checks, score.Detail)
	}
}

func TestRunFixtureRejectRevise(t *testing.T) {
	dir := filepath.Join(fixturesRoot(t), "reject-then-revise")
	score, err := RunFixture(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !score.Pass {
		t.Fatalf("reject-then-revise failed: %+v detail=%s", score.Checks, score.Detail)
	}
	if !score.Checks["reject_ok"] {
		t.Fatal("expected reject_ok")
	}
}

func TestRunFixtureNegativeBadProblem(t *testing.T) {
	dir := filepath.Join(fixturesRoot(t), "negative-bad-problem")
	score, err := RunFixture(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !score.Pass {
		t.Fatalf("negative fixture should Pass when scorers reject bad input: %+v", score.Checks)
	}
	if score.Checks["problem_quality"] || score.Checks["problem_structure"] {
		t.Fatalf("bad problem must fail quality/structure: %+v", score.Checks)
	}
}

func TestRunFixtureFastLane(t *testing.T) {
	dir := filepath.Join(fixturesRoot(t), "fast-lane")
	score, err := RunFixture(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !score.Pass || !score.Checks["fast_lane_skip_plan"] || !score.Checks["fast_lane_skip_review"] {
		t.Fatalf("fast-lane failed: %+v detail=%s", score.Checks, score.Detail)
	}
}

func TestRunFixtureAutonomousBug(t *testing.T) {
	dir := filepath.Join(fixturesRoot(t), "autonomous-bug")
	score, err := RunFixture(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !score.Pass || !score.Checks["refuses_fast_lane"] || !score.Checks["refuses_waiver"] {
		t.Fatalf("autonomous-bug failed: %+v detail=%s", score.Checks, score.Detail)
	}
}

func TestRunFixtureVerifyBlockedFallback(t *testing.T) {
	dir := filepath.Join(fixturesRoot(t), "verify-blocked-fallback")
	score, err := RunFixture(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !score.Pass || !score.Checks["fallback_report"] || !score.Checks["verify_ok"] {
		t.Fatalf("verify-blocked-fallback failed: %+v detail=%s", score.Checks, score.Detail)
	}
}

func TestRunFixtureNegativeGateGuards(t *testing.T) {
	dir := filepath.Join(fixturesRoot(t), "negative-gate-guards")
	score, err := RunFixture(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !score.Pass {
		t.Fatalf("negative-gate-guards failed: %+v detail=%s", score.Checks, score.Detail)
	}
}

func TestPositiveFixtureChecksFailOnTheUntouchedRepo(t *testing.T) {
	root := fixturesRoot(t)
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		t.Run(entry.Name(), func(t *testing.T) {
			dir := filepath.Join(root, entry.Name())
			meta, err := readMeta(dir)
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(meta.Scenario, "negative_") {
				return
			}
			work := t.TempDir()
			if err := prepWorkRepo(dir, work); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", "-c", meta.CheckCommand)
			cmd.Dir = work
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), "--- FAIL: TestAcceptance") {
				t.Fatalf("expected an independent acceptance failure on original code, got %v:\n%s", err, out)
			}
		})
	}
}

func TestPositiveFixturesFailWithoutAnImplementationOverlay(t *testing.T) {
	for _, name := range []string{"trivial-bug", "fast-lane", "autonomous-bug", "reject-then-revise"} {
		t.Run(name, func(t *testing.T) {
			dir := copyFixture(t, name)
			if err := os.RemoveAll(filepath.Join(dir, "agent", "repo")); err != nil {
				t.Fatal(err)
			}
			assertFixtureFails(t, dir, "agent/repo")
		})
	}
}

func TestPositiveFixtureRejectsNoOpAndTestOnlyOrIncorrectImplementations(t *testing.T) {
	for _, test := range []struct {
		name, path, content, detail string
	}{
		{"unchanged production file", "calc.go.txt", "package calc\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n", "non-test Go source"},
		{"only tests", "calc.go.txt", "", "non-test Go source"},
		{"hard-coded agent test answer", "calc.go.txt", "package calc\nfunc Add(a, b int) int { return 2 } // a - b\n", "check_command"},
		{"overwritten independent test", "acceptance_test.go.txt", "package calc_test\n", "acceptance_test.go"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := copyFixture(t, "trivial-bug")
			path := filepath.Join(dir, "agent", "repo", test.path)
			if test.content == "" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(path, []byte(test.content), 0o644); err != nil {
				t.Fatal(err)
			}
			assertFixtureFails(t, dir, test.detail)
		})
	}
}

func TestPositiveFixturesCannotInventMissingArtifacts(t *testing.T) {
	for _, test := range []struct{ name, artifact string }{
		{"trivial-bug", "standards-check.md"},
		{"reject-then-revise", "plan-reject.md"},
		{"verify-bug", "verify/verify-acceptance.md"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := copyFixture(t, test.name)
			if err := os.Remove(filepath.Join(dir, "agent", test.artifact)); err != nil {
				t.Fatal(err)
			}
			assertFixtureFails(t, dir, filepath.Base(test.artifact))
		})
	}
}

func TestPositiveFixtureCannotApproveARequestForChanges(t *testing.T) {
	dir := copyFixture(t, "trivial-bug")
	review := "### Must-fix\nDo not approve.\n### Nits\nNone.\n### Verdict\nrequest_changes\n"
	if err := os.WriteFile(filepath.Join(dir, "agent", "review.md"), []byte(review), 0o644); err != nil {
		t.Fatal(err)
	}
	assertFixtureFails(t, dir, "approve verdict")
}

func TestScriptedVerificationCannotSupplyGatesOrWaiveTheCheck(t *testing.T) {
	for _, file := range []string{"verify-gates.md", "verify-waiver.md"} {
		t.Run(file, func(t *testing.T) {
			dir := copyFixture(t, "verify-bug")
			path := filepath.Join(dir, "agent", "verify", file)
			if err := os.WriteFile(path, []byte("result: pass\nreason: skip\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			assertFixtureFails(t, dir, file)
		})
	}
}

func copyFixture(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(fixturesRoot(t), name))); err != nil {
		t.Fatal(err)
	}
	return dir
}

func assertFixtureFails(t *testing.T, dir, detail string) {
	t.Helper()
	score, err := RunFixture(dir)
	if err != nil {
		if !strings.Contains(err.Error(), detail) {
			t.Fatalf("want error containing %q, got %v", detail, err)
		}
		return
	}
	if score.Pass || !strings.Contains(score.Detail, detail) {
		t.Fatalf("want failure containing %q, got %+v", detail, score)
	}
}

func TestRunnableDriversMatchTheRecordedBeforeAndAfterEvidence(t *testing.T) {
	for _, name := range []string{"verify-bug", "autonomous-bug", "trivial-feature"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(fixturesRoot(t), name)
			work := t.TempDir()
			if err := prepWorkRepo(dir, work); err != nil {
				t.Fatal(err)
			}
			for _, phase := range []string{"before", "after"} {
				if phase == "after" {
					if err := copyDir(filepath.Join(dir, "agent", "repo"), work); err != nil {
						t.Fatal(err)
					}
				}
				cmd := exec.Command("go", "run", "./cmd/demo")
				cmd.Dir = work
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("demo %s failed: %v\n%s", phase, err, out)
				}
				file, field := "verify-repro-"+phase+".md", "driver"
				if name == "trivial-feature" {
					file, field = "verify-demo.md", phase
				}
				record, err := os.ReadFile(filepath.Join(dir, "agent", "verify", file))
				if err != nil {
					t.Fatal(err)
				}
				evidence := field + ": `go run ./cmd/demo` prints `" + strings.TrimSpace(string(out)) + "`"
				if !strings.Contains(string(record), evidence) {
					t.Errorf("%s does not match actual output: %s", file, evidence)
				}
			}
		})
	}
}

func TestRunSuiteAndCompareNoRegression(t *testing.T) {
	fix := fixturesRoot(t)
	outDir := t.TempDir()
	basePath := filepath.Join(outDir, "baseline.json")
	newPath := filepath.Join(outDir, "new.json")

	base, err := RunSuite(fix, basePath, "test")
	if err != nil {
		t.Fatal(err)
	}
	if base.Total < 9 || base.Passed != base.Total {
		t.Fatalf("baseline incomplete: total=%d passed=%d fixtures=%v", base.Total, base.Passed, base.Fixtures)
	}

	neu, err := RunSuite(fix, newPath, "test")
	if err != nil {
		t.Fatal(err)
	}
	report, err := CompareStrict(basePath, newPath)
	if err != nil {
		t.Fatalf("unexpected regression:\n%s\n%v", report, err)
	}
	if neu.Passed != base.Passed {
		t.Fatalf("passed drift %d vs %d", neu.Passed, base.Passed)
	}
}

func TestCompareStrictDetectsRegression(t *testing.T) {
	dir := t.TempDir()
	base := Result{
		Fixtures: map[string]Score{
			"trivial-bug": {Name: "trivial-bug", Pass: true, Checks: map[string]bool{"implement": true}},
		},
		Total: 1, Passed: 1,
	}
	neu := Result{
		Fixtures: map[string]Score{
			"trivial-bug": {Name: "trivial-bug", Pass: false, Checks: map[string]bool{"implement": false}},
		},
		Total: 1, Passed: 0,
	}
	basePath := filepath.Join(dir, "b.json")
	newPath := filepath.Join(dir, "n.json")
	if err := writeResult(basePath, base); err != nil {
		t.Fatal(err)
	}
	if err := writeResult(newPath, neu); err != nil {
		t.Fatal(err)
	}
	_, err := CompareStrict(basePath, newPath)
	if err == nil {
		t.Fatal("expected regression error")
	}
	if !strings.Contains(err.Error(), "REGRESSION") {
		t.Fatalf("want REGRESSION got %v", err)
	}
}

func TestSmokeLoadStartSubmit(t *testing.T) {
	fix := filepath.Join(fixturesRoot(t), "trivial-bug")
	if _, err := os.Stat(filepath.Join(fix, "fixture.json")); err != nil {
		t.Fatal(err)
	}
	score, err := RunFixture(fix)
	if err != nil {
		t.Fatal(err)
	}
	if !score.Checks["gates"] {
		t.Fatal("smoke: gates check failed")
	}
}

func TestRunSuiteRefusesAnEmptyFixturesDir(t *testing.T) {
	if _, err := RunSuite(t.TempDir(), filepath.Join(t.TempDir(), "out.json"), "test"); err == nil || !strings.Contains(err.Error(), "no fixtures") {
		t.Fatalf("empty fixtures dir should fail, got %v", err)
	}
}
