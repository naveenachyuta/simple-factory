package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHappyPathTransitions(t *testing.T) {
	root := t.TempDir()
	r, err := CreateRun(root, "test-run", "https://example.com/issue/1", "abc")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, ".simple-factory", ConversationsDir, "test-run"); r.Dir != want {
		t.Fatalf("run dir = %s, want %s", r.Dir, want)
	}
	if r.Meta.Status != Sourced {
		t.Fatalf("got %s", r.Meta.Status)
	}

	mustWrite(t, r.Path("problem.md"), "# goal\n")
	if err := r.Submit("problem"); err != nil {
		t.Fatal(err)
	}
	if err := r.Approve("problem", ""); err == nil {
		t.Fatal("expected approve without mode to fail")
	}
	if err := r.Approve("problem", ApprovalAgent); err == nil {
		t.Fatal("expected agent approve without autonomous to fail")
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

	if err := r.Submit("code"); err == nil {
		t.Fatal("expected missing standards-check.md")
	}
	mustWrite(t, r.Path("standards-check.md"), "## Standards check\nskills read: software-principles, software-testing\n")
	if err := r.Submit("code"); err != nil {
		t.Fatal(err)
	}
	if err := r.Approve("code", ApprovalUser); err != nil {
		t.Fatal(err)
	}

	mustWrite(t, r.Path("review.md"), "# review\n")
	if err := r.Submit("review"); err != nil {
		t.Fatal(err)
	}
	if err := r.Approve("review", ApprovalUser); err != nil {
		t.Fatal(err)
	}

	if err := r.MarkPR("https://example.com/pr/1", "me/simple-factory/x"); err != nil {
		t.Fatal(err)
	}
	if r.Meta.Status != PROpened {
		t.Fatalf("got %s", r.Meta.Status)
	}
}

func TestIllegalTransition(t *testing.T) {
	root := t.TempDir()
	r, err := CreateRun(root, "bad", "u", "")
	if err != nil {
		t.Fatal(err)
	}
	err = r.Submit("plan")
	if err == nil {
		t.Fatal("expected illegal submit")
	}
	reloaded, err := LoadRun(root, "bad")
	if err != nil {
		t.Fatal(err)
	}
	mdata, _ := os.ReadFile(reloaded.Path("metrics.json"))
	if !strings.Contains(string(mdata), `"illegal_attempts": 1`) {
		t.Fatalf("expected illegal_attempts=1: %s", mdata)
	}
}

func TestSubmitRequiresArtifact(t *testing.T) {
	root := t.TempDir()
	r, err := CreateRun(root, "art", "u", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Submit("problem"); err == nil {
		t.Fatal("expected missing problem.md")
	}
	mustWrite(t, r.Path("problem.md"), "# goal\n")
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
	if err := r.Submit("code"); err == nil {
		t.Fatal("expected missing standards-check.md")
	}
}

func TestLatestSlug(t *testing.T) {
	root := t.TempDir()
	if _, err := CreateRun(root, "a", "u1", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateRun(root, "b", "u2", ""); err != nil {
		t.Fatal(err)
	}
	slug, err := LatestSlug(root)
	if err != nil {
		t.Fatal(err)
	}
	if slug != "b" {
		t.Fatalf("want b got %s", slug)
	}
}

func TestLoadRunLegacyRootLayout(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, ".simple-factory", "old-slack")
	if err := os.MkdirAll(filepath.Join(legacy, "approvals"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(legacy, "meta.json"), `{
  "slug": "old-slack",
  "status": "sourced",
  "source_url": "u",
  "created_at": "2026-01-01T00:00:00Z",
  "updated_at": "2026-01-02T00:00:00Z"
}
`)
	r, err := LoadRun(root, "old-slack")
	if err != nil {
		t.Fatal(err)
	}
	if r.Dir != legacy {
		t.Fatalf("dir = %s, want legacy %s", r.Dir, legacy)
	}
	slug, err := LatestSlug(root)
	if err != nil || slug != "old-slack" {
		t.Fatalf("LatestSlug = %q err=%v", slug, err)
	}
}

func TestAutonomousAgentApprove(t *testing.T) {
	root := t.TempDir()
	r, err := CreateRun(root, "auto", "u", "")
	if err != nil {
		t.Fatal(err)
	}
	r.Meta.Autonomous = true
	if err := r.Save(); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, r.Path("problem.md"), "# goal\n")
	if err := r.Submit("problem"); err != nil {
		t.Fatal(err)
	}
	if err := r.Approve("problem", ApprovalAgent); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(r.Path("approvals/problem.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"mode": "agent"`) {
		t.Fatalf("approval record: %s", data)
	}
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fastRunAtProblemGate(t *testing.T, autonomous bool) *Run {
	t.Helper()
	r, err := CreateRun(t.TempDir(), "fast", "u", "")
	if err != nil {
		t.Fatal(err)
	}
	r.Meta.Autonomous = autonomous
	r.Meta.VerifyRequired = true
	mustWrite(t, r.Path("problem.md"), "# Summary\n\n**Type:** bug\n\nTiny fix.\n")
	if err := r.Submit("problem"); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestFastLaneSkipsPlanAndReviewButKeepsVerifyAndTheCodeGate(t *testing.T) {
	r := fastRunAtProblemGate(t, false)
	if err := r.ApproveProblemFast(ApprovalUser); err != nil {
		t.Fatal(err)
	}
	if r.Meta.Status != PlanApproved || !r.Meta.FastLane {
		t.Fatalf("status = %s, fast = %v; want plan_approved and fast", r.Meta.Status, r.Meta.FastLane)
	}

	mustWrite(t, r.Path("standards-check.md"), "## Standards check\n")
	err := r.Submit("code")
	if err == nil {
		t.Fatal("fast lane must still require gates and acceptance before the code gate")
	}
	if strings.Contains(err.Error(), VerifyReproBeforeFile) {
		t.Errorf("fast lane skips repro, but verify asked for it:\n%v", err)
	}
	for _, want := range []string{VerifyGatesFile, VerifyAcceptanceFile} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("verify should still ask for %s:\n%v", want, err)
		}
	}

	mustWrite(t, r.Path(VerifyGatesFile), gatesPass)
	mustWrite(t, r.Path(VerifyAcceptanceFile), acceptanceOK)
	if err := r.Submit("code"); err != nil {
		t.Fatal(err)
	}
	if err := r.Approve("code", ApprovalUser); err != nil {
		t.Fatal(err)
	}
	if r.Meta.Status != ReviewApproved {
		t.Fatalf("status = %s, want review_approved (review skipped)", r.Meta.Status)
	}
}

func TestFastLaneIsRefusedForAutonomousRuns(t *testing.T) {
	r := fastRunAtProblemGate(t, true)
	if err := r.ApproveProblemFast(ApprovalAgent); err == nil {
		t.Fatal("autonomous runs must follow the full process")
	}
	if err := r.ApproveProblemFast(ApprovalUser); err == nil {
		t.Fatal("an autonomous run must refuse the fast lane even with a user yes")
	}
	if r.Meta.Status != ProblemDraft || r.Meta.FastLane {
		t.Fatalf("a refused fast approve must not change the run: %s, fast = %v", r.Meta.Status, r.Meta.FastLane)
	}
}

func TestNormalRunStillGoesThroughPlanAndReview(t *testing.T) {
	r := runReadyForCode(t, "bug", false)
	if r.Meta.FastLane {
		t.Fatal("fast lane must be opt-in")
	}
	if err := r.Submit("code"); err != nil {
		t.Fatal(err)
	}
	if err := r.Approve("code", ApprovalUser); err != nil {
		t.Fatal(err)
	}
	if r.Meta.Status != CodeApproved {
		t.Fatalf("status = %s, want code_approved", r.Meta.Status)
	}
}

func TestRunNamesThatLeaveTheConversationsFolderAreRefused(t *testing.T) {
	root := t.TempDir()
	for _, slug := range []string{"", "..", "../outside", "a/b", `a\b`, ".hidden"} {
		if _, err := CreateRun(root, slug, "u", ""); err == nil {
			t.Errorf("CreateRun(%q) should be refused", slug)
		}
		if _, err := LoadRun(root, slug); err == nil {
			t.Errorf("LoadRun(%q) should be refused", slug)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "outside")); err == nil {
		t.Error("a refused run must not create a folder outside the repository")
	}
}

func TestRejectNeedsAKnownGate(t *testing.T) {
	r, err := CreateRun(t.TempDir(), "stop-me", "u", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Reject("lunch", "no"); err == nil {
		t.Fatal("an unknown gate should be refused")
	}
	if r.Meta.Status != Sourced {
		t.Fatalf("a refused reject must not change the status, got %s", r.Meta.Status)
	}
	if err := r.Reject("problem", "not a real bug"); err != nil {
		t.Fatal(err)
	}
	if r.Meta.Status != Rejected || r.Meta.RejectReason != "problem: not a real bug" {
		t.Fatalf("got %s %q", r.Meta.Status, r.Meta.RejectReason)
	}
}

func TestMarkPRRecordsTheBranchAndTheMetric(t *testing.T) {
	root := t.TempDir()
	r, err := CreateRun(root, "ship-it", "u", "")
	if err != nil {
		t.Fatal(err)
	}
	r.Meta.Status = ReviewApproved
	if err := r.MarkPR("https://example.com/pr/7", "me/simple-factory/ship-it"); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadRun(root, "ship-it")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Meta.Status != PROpened || loaded.Meta.PRURL != "https://example.com/pr/7" || loaded.Meta.Branch != "me/simple-factory/ship-it" {
		t.Errorf("meta.json: got %+v", loaded.Meta)
	}
	m, err := loaded.loadMetrics()
	if err != nil {
		t.Fatal(err)
	}
	if !m.PROpened {
		t.Error("metrics.json should say the PR was opened")
	}
}

func TestSavingLeavesNoTemporaryFiles(t *testing.T) {
	r, err := CreateRun(t.TempDir(), "tidy", "u", "")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := r.Save(); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("left behind %s", e.Name())
		}
	}
	st, err := os.Stat(r.Path("meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o644 {
		t.Errorf("meta.json mode = %v, want 0644", st.Mode().Perm())
	}
}

func TestBrokenMetricsFileIsReportedNotOverwritten(t *testing.T) {
	r, err := CreateRun(t.TempDir(), "broken", "u", "")
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, r.Path("metrics.json"), "{not json")
	if err := r.RecordCheck(true); err == nil {
		t.Fatal("a metrics file that cannot be read should be an error")
	}
	data, _ := os.ReadFile(r.Path("metrics.json"))
	if string(data) != "{not json" {
		t.Errorf("the broken file must be left for a person to look at, got %q", data)
	}
}
