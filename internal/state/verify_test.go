package state

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// checkedTree is the code every test's checkout holds unless a test says otherwise.
const checkedTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

func TestMain(m *testing.M) {
	workTreeHash = func(string, ...string) (string, error) { return checkedTree, nil }
	os.Exit(m.Run())
}

// codeNowIs makes the checkout hold other code, or fail to say, for the rest of the test.
func codeNowIs(t *testing.T, tree string, err error) {
	t.Helper()
	old := workTreeHash
	workTreeHash = func(string, ...string) (string, error) { return tree, err }
	t.Cleanup(func() { workTreeHash = old })
}

const (
	gatesPass       = "mode: gates\ncommand: make check\nexit: 0\nresult: pass\ntree: " + checkedTree + "\n"
	gatesFail       = "mode: gates\ncommand: make check\nexit: 2\nresult: fail\n"
	acceptanceOK    = "- [pass] the table is gone: seen in the browser\n- [pass] other tables still show: seen in the browser\n"
	demoVerified    = "mode: demo\nresult: verified\nbefore: evidence/before.png\nafter: evidence/after.png\n"
	reproBlocked    = "mode: repro\nresult: blocked\nreason: no local run documented; user said skip\n"
	reproReproduced = "mode: repro\nresult: reproduced\n"
	fallbackAll     = "- [pass] unit: make check\n- [pass] integration: make test-integration\n- [not present] smoke: the Makefile has no smoke target\n"
)

// runReadyForCode returns a run that has passed the plan gate and written standards-check.md,
// which is exactly where an agent stood before it skipped verify.
func runReadyForCode(t *testing.T, problemType string, verifyRequired bool) *Run {
	t.Helper()
	r, err := CreateRun(t.TempDir(), "v", "u", "")
	if err != nil {
		t.Fatal(err)
	}
	r.Meta.VerifyRequired = verifyRequired
	mustWrite(t, r.Path("problem.md"), "# Summary\n\n**Type:** "+problemType+"\n\nSomething to ship.\n")
	if err := r.Submit("problem"); err != nil {
		t.Fatal(err)
	}
	if err := r.Approve("problem", ApprovalUser); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, r.Path("plan.md"), "# plan\n")
	if err := r.Submit("plan"); err != nil {
		t.Fatal(err)
	}
	if err := r.Approve("plan", ApprovalUser); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, r.Path("standards-check.md"), "## Standards check\n")
	return r
}

func TestSubmitCodeIsNotHeldToVerifyWhenTheLaneIsOff(t *testing.T) {
	r := runReadyForCode(t, "feature", false)
	if err := r.Submit("code"); err != nil {
		t.Fatalf("a run started with lanes.verify off must keep the old behavior: %v", err)
	}
}

func TestSubmitCodeRefusesAFeatureThatSkippedVerify(t *testing.T) {
	r := runReadyForCode(t, "feature", true)
	err := r.Submit("code")
	if err == nil {
		t.Fatal("a feature with only standards-check.md must not reach the code gate")
	}
	for _, want := range []string{VerifyGatesFile, VerifyAcceptanceFile, VerifyDemoFile, "--waive-verify"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should name %q so the agent knows what to do:\n%v", want, err)
		}
	}
	if r.Meta.Status != PlanApproved {
		t.Errorf("a refused submit must not move the run: status is %s", r.Meta.Status)
	}
}

func TestSubmitCodeVerifyRules(t *testing.T) {
	tests := []struct {
		name    string
		typ     string
		files   map[string]string
		wantErr string // empty means the submit must succeed
	}{
		{
			name:  "feature with gates, acceptance and a before and after demo passes",
			typ:   "feature",
			files: map[string]string{VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK, VerifyDemoFile: demoVerified},
		},
		{
			name: "feature with no before, because it is brand new, passes when the reason is given",
			typ:  "feature",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyDemoFile: "result: verified\nbefore: n/a: the endpoint did not exist before\nafter: curl returned 200\n",
			},
		},
		{
			name: "feature with n/a and no reason is refused",
			typ:  "feature",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyDemoFile: "result: verified\nbefore: n/a\nafter: curl returned 200\n",
			},
			wantErr: "before:",
		},
		{
			name: "feature demo with no after is refused",
			typ:  "feature",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyDemoFile: "result: verified\nbefore: evidence/before.png\n",
			},
			wantErr: "after:",
		},
		{
			name: "feature demo blocked with a reason and the tests that ran passes",
			typ:  "feature",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyDemoFile:     "result: blocked\nreason: the local bring-up fails at the database migration\n",
				VerifyFallbackFile: fallbackAll,
			},
		},
		{
			name: "feature demo blocked with no fallback record is refused",
			typ:  "feature",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyDemoFile: "result: blocked\nreason: the local bring-up fails\n",
			},
			wantErr: VerifyFallbackFile,
		},
		{
			name: "blocked demo whose smoke test failed is refused",
			typ:  "feature",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyDemoFile:     "result: blocked\nreason: the local bring-up fails\n",
				VerifyFallbackFile: "- [pass] unit: make check\n- [pass] integration: make test-integration\n- [fail] smoke: make smoke\n",
			},
			wantErr: "smoke failed",
		},
		{
			name: "blocked demo that never recorded a smoke line is refused",
			typ:  "feature",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyDemoFile:     "result: blocked\nreason: the local bring-up fails\n",
				VerifyFallbackFile: "- [pass] unit: make check\n- [pass] integration: make test-integration\n",
			},
			wantErr: "has no smoke line",
		},
		{
			name: "a not-present integration test needs the reason the repo has none",
			typ:  "feature",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyDemoFile:     "result: blocked\nreason: the local bring-up fails\n",
				VerifyFallbackFile: "- [pass] unit: make check\n- [not present] integration: \n- [pass] smoke: make smoke\n",
			},
			wantErr: "not present without a reason",
		},
		{
			name: "blocked demo with the unit tests not passing is refused",
			typ:  "feature",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyDemoFile:     "result: blocked\nreason: the local bring-up fails\n",
				VerifyFallbackFile: "- [not present] unit: none\n- [pass] integration: make test-integration\n- [pass] smoke: make smoke\n",
			},
			wantErr: "unit is not pass",
		},
		{
			name: "feature demo blocked without a reason is refused",
			typ:  "feature",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyDemoFile: "result: blocked\n",
			},
			wantErr: "reason:",
		},
		{
			name: "feature demo left as the template placeholder is refused",
			typ:  "feature",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyDemoFile: "result: verified | blocked\nbefore: x\nafter: y\n",
			},
			wantErr: "verified",
		},
		{
			name:    "failed gates are refused",
			typ:     "feature",
			files:   map[string]string{VerifyGatesFile: gatesFail, VerifyAcceptanceFile: acceptanceOK, VerifyDemoFile: demoVerified},
			wantErr: "result: fail",
		},
		{
			name:    "an untested done-when item is refused",
			typ:     "feature",
			files:   map[string]string{VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK + "- [untested] it works in the browser\n", VerifyDemoFile: demoVerified},
			wantErr: "untested",
		},
		{
			name:    "a failed done-when item is refused",
			typ:     "feature",
			files:   map[string]string{VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK + "- [fail] the cancel button is gone\n", VerifyDemoFile: demoVerified},
			wantErr: "failed",
		},
		{
			name:    "an acceptance file with no items is refused",
			typ:     "feature",
			files:   map[string]string{VerifyGatesFile: gatesPass, VerifyAcceptanceFile: "looks fine\n", VerifyDemoFile: demoVerified},
			wantErr: "no items",
		},
		{
			name:  "a waiver clears everything",
			typ:   "feature",
			files: map[string]string{VerifyWaiverFile: "reason: user agreed to ship without a demo\n"},
		},
		{
			name:  "bug fixed after the same driver passes",
			typ:   "bug",
			files: map[string]string{VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK, VerifyReproBeforeFile: reproReproduced, VerifyReproAfterFile: "result: fixed\n"},
		},
		{
			name: "bug with repro blocked passes because the recorded tests are the proof",
			typ:  "bug",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyReproBeforeFile: reproBlocked, VerifyFallbackFile: fallbackAll,
			},
		},
		{
			name:    "bug with repro blocked and no fallback record is refused",
			typ:     "bug",
			files:   map[string]string{VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK, VerifyReproBeforeFile: reproBlocked},
			wantErr: VerifyFallbackFile,
		},
		{
			name: "bug with repro blocked and no reason is refused",
			typ:  "bug",
			files: map[string]string{
				VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK,
				VerifyReproBeforeFile: "result: blocked\n", VerifyFallbackFile: fallbackAll,
			},
			wantErr: "reason:",
		},
		{
			name:    "bug reproduced but never re-run after the fix is refused",
			typ:     "bug",
			files:   map[string]string{VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK, VerifyReproBeforeFile: reproReproduced},
			wantErr: VerifyReproAfterFile,
		},
		{
			name:    "bug still failing after the fix is refused",
			typ:     "bug",
			files:   map[string]string{VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK, VerifyReproBeforeFile: reproReproduced, VerifyReproAfterFile: "result: still_failing\n"},
			wantErr: "still_failing",
		},
		{
			name:    "bug with no repro record at all is refused",
			typ:     "bug",
			files:   map[string]string{VerifyGatesFile: gatesPass, VerifyAcceptanceFile: acceptanceOK},
			wantErr: VerifyReproBeforeFile,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := runReadyForCode(t, tt.typ, true)
			for name, body := range tt.files {
				mustWrite(t, r.Path(name), body)
			}
			err := r.Submit("code")
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("expected the submit to pass: %v", err)
				}
				if r.Meta.Status != CodeDraft {
					t.Fatalf("status = %s, want %s", r.Meta.Status, CodeDraft)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected the submit to be refused (want error containing %q)", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error should mention %q:\n%v", tt.wantErr, err)
			}
		})
	}
}

func TestAPassingCheckOnlyCountsForTheCodeItRanOn(t *testing.T) {
	ready := func(t *testing.T, gates string) *Run {
		r := runReadyForCode(t, "feature", true)
		mustWrite(t, r.Path(VerifyGatesFile), gates)
		mustWrite(t, r.Path(VerifyAcceptanceFile), acceptanceOK)
		mustWrite(t, r.Path(VerifyDemoFile), demoVerified)
		return r
	}
	tests := []struct {
		name    string
		gates   string
		now     string
		nowErr  error
		wantErr string
	}{
		{name: "the code is what was checked", gates: gatesPass, now: checkedTree},
		{name: "the code changed after the check", gates: gatesPass, now: "0000000000000000000000000000000000000001", wantErr: "the code changed after `simple-factory check` ran"},
		{name: "the record names no code", gates: "mode: gates\ncommand: make check\nexit: 0\nresult: pass\n", now: checkedTree, wantErr: "does not say which code it checked"},
		{name: "the code now cannot be read", gates: gatesPass, nowErr: errors.New("not a git repository"), wantErr: "not a git repository"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := ready(t, tt.gates)
			codeNowIs(t, tt.now, tt.nowErr)
			problems := strings.Join(r.VerifyProblems(), "\n")
			if tt.wantErr == "" {
				if problems != "" {
					t.Fatalf("expected no problems, got:\n%s", problems)
				}
				return
			}
			if !strings.Contains(problems, tt.wantErr) {
				t.Fatalf("want a problem containing %q, got:\n%s", tt.wantErr, problems)
			}
			if err := r.Submit("code"); err == nil {
				t.Fatal("the code gate must refuse it")
			}
		})
	}
}

func TestAWaiverDoesNotNeedACurrentCheck(t *testing.T) {
	r := runReadyForCode(t, "feature", true)
	codeNowIs(t, "", errors.New("not a git repository"))
	mustWrite(t, r.Path(VerifyWaiverFile), "reason: the user agreed\n")
	if problems := r.VerifyProblems(); len(problems) != 0 {
		t.Errorf("a waiver clears verify, got %v", problems)
	}
}

func TestVerifyReportSaysWhatWasProved(t *testing.T) {
	r := runReadyForCode(t, "feature", true)
	mustWrite(t, r.Path(VerifyGatesFile), gatesPass)
	mustWrite(t, r.Path(VerifyAcceptanceFile), acceptanceOK+"- [untested] extra\n")
	mustWrite(t, r.Path(VerifyDemoFile), demoVerified)
	got := strings.Join(r.VerifyReport(), "\n")
	for _, want := range []string{
		"Gates: `make check` → pass",
		"Acceptance: 2 of 3 done-when items pass (0 failed, 1 untested)",
		"Demo: verified. Before: evidence/before.png. After: evidence/after.png",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report missing %q:\n%s", want, got)
		}
	}
}

// The PR test plan must say, in words, when the local run was not done and what ran instead.
func TestFallbackIsSaidOutInTheReport(t *testing.T) {
	r := runReadyForCode(t, "feature", true)
	mustWrite(t, r.Path(VerifyGatesFile), gatesPass)
	mustWrite(t, r.Path(VerifyAcceptanceFile), acceptanceOK)
	mustWrite(t, r.Path(VerifyDemoFile), "result: blocked\nreason: the local bring-up fails at the database migration\n")
	mustWrite(t, r.Path(VerifyFallbackFile), fallbackAll)
	got := strings.Join(r.VerifyReport(), "\n")
	for _, want := range []string{
		"Demo not done. Could not do full local verification (the local bring-up fails at the database migration).",
		"Only unit, integration and smoke tests were run:",
		"unit pass (make check)",
		"integration pass (make test-integration)",
		"smoke not present (the Makefile has no smoke target)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report missing %q:\n%s", want, got)
		}
	}
}

func TestBlockedReproIsSaidOutInTheReportToo(t *testing.T) {
	r := runReadyForCode(t, "bug", true)
	mustWrite(t, r.Path(VerifyReproBeforeFile), reproBlocked)
	mustWrite(t, r.Path(VerifyFallbackFile), fallbackAll)
	if got := strings.Join(r.VerifyReport(), "\n"); !strings.Contains(got, "Repro before the fix not done. Could not do full local verification") {
		t.Errorf("report should say the repro was not done:\n%s", got)
	}
}

func TestProblemTypeReadsTheTypeLine(t *testing.T) {
	for _, typ := range []string{"bug", "feature"} {
		if got := runReadyForCode(t, typ, false).ProblemType(); got != typ {
			t.Errorf("ProblemType = %q, want %q", got, typ)
		}
	}
	for _, line := range []string{"Type: bug\n", "**Type**: bug\n", "- **Type:** `bug`\n", "**TYPE:** BUG\n"} {
		r, err := CreateRun(t.TempDir(), "pt", "u", "")
		if err != nil {
			t.Fatal(err)
		}
		mustWrite(t, r.Path("problem.md"), "# Summary\n\n"+line)
		if got := r.ProblemType(); got != "bug" {
			t.Errorf("line %q: ProblemType = %q, want bug", line, got)
		}
	}
}

func TestVerifyChecksAreCaseInsensitiveAndRequireValidBeforeResult(t *testing.T) {
	r := runReadyForCode(t, "bug", true)
	mustWrite(t, r.Path(VerifyGatesFile), "mode: gates\ncommand: make check\nexit: 0\nresult: PASS\ntree: "+checkedTree+"\n")
	mustWrite(t, r.Path(VerifyAcceptanceFile), acceptanceOK)
	mustWrite(t, r.Path(VerifyReproBeforeFile), "mode: repro\nresult: REPRODUCED\n")
	mustWrite(t, r.Path(VerifyReproAfterFile), "mode: regress\nresult: FIXED\n")
	if problems := r.VerifyProblems(); len(problems) != 0 {
		t.Fatalf("uppercase results should be accepted, got %v", problems)
	}

	// A repro-before with no result line must be refused even when repro-after says fixed.
	mustWrite(t, r.Path(VerifyReproBeforeFile), "saw something weird\n")
	if problems := strings.Join(r.VerifyProblems(), "\n"); !strings.Contains(problems, VerifyReproBeforeFile) {
		t.Errorf("invalid repro-before should be refused, got %q", problems)
	}
}

func TestWaiverValidationAndSubmitCodeWithWaiver(t *testing.T) {
	// Waiver on an autonomous run is refused even if written directly to disk.
	auto := runReadyForCode(t, "feature", true)
	auto.Meta.Autonomous = true
	mustWrite(t, auto.Path(VerifyWaiverFile), "reason: agent tried\n")
	if problems := strings.Join(auto.VerifyProblems(), "\n"); !strings.Contains(problems, "not allowed on autonomous runs") {
		t.Errorf("autonomous waiver should be refused, got %q", problems)
	}

	// Waiver with no reason line is refused.
	empty := runReadyForCode(t, "feature", true)
	mustWrite(t, empty.Path(VerifyWaiverFile), "# Verify waived\n")
	if problems := strings.Join(empty.VerifyProblems(), "\n"); !strings.Contains(problems, "no `reason:` line") {
		t.Errorf("reasonless waiver should be refused, got %q", problems)
	}

	// Refused SubmitCodeWithWaiver must not leave verify-waiver.md behind.
	early, err := CreateRun(t.TempDir(), "early", "u", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := early.SubmitCodeWithWaiver("user agreed"); err == nil {
		t.Fatal("waiver at sourced status must fail")
	}
	if _, err := os.Stat(early.Path(VerifyWaiverFile)); !os.IsNotExist(err) {
		t.Errorf("failed waiver must not write %s", VerifyWaiverFile)
	}

	noStandards := runReadyForCode(t, "feature", true)
	_ = os.Remove(noStandards.Path("standards-check.md"))
	if err := noStandards.SubmitCodeWithWaiver("user agreed"); err == nil {
		t.Fatal("waiver without standards-check.md must fail")
	}
	if _, err := os.Stat(noStandards.Path(VerifyWaiverFile)); !os.IsNotExist(err) {
		t.Errorf("failed waiver without standards-check must not write %s", VerifyWaiverFile)
	}

	blank := runReadyForCode(t, "feature", true)
	if err := blank.SubmitCodeWithWaiver("   \n\t "); err == nil {
		t.Fatal("blank waiver reason must fail")
	}
	if _, err := os.Stat(blank.Path(VerifyWaiverFile)); !os.IsNotExist(err) {
		t.Errorf("blank waiver must not write %s", VerifyWaiverFile)
	}

	okRun := runReadyForCode(t, "feature", true)
	if err := okRun.SubmitCodeWithWaiver("docs only\nuser agreed"); err != nil {
		t.Fatalf("valid waiver should succeed: %v", err)
	}
	if got := okRun.field(VerifyWaiverFile, "reason"); got != "docs only user agreed" {
		t.Errorf("waiver reason = %q", got)
	}
}
