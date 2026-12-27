package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/naveenachyuta/simple-factory/internal/state"
)

func TestReviseRequiresFreshVerificationCodeApprovalAndReview(t *testing.T) {
	root := commandRepo(t, "check_command = \"true\"\n\n[lanes]\nworktree = false\n")
	mustCLI(t, "start", "--autonomous", "add export")
	run := latestRun(t, root)
	toPlanApproved(t, run, "feature", "--agent-judgment")
	submitCode := func() {
		t.Helper()
		mustWrite(t, run.Path("standards-check.md"), "standards checked")
		mustWrite(t, run.Path(state.VerifyAcceptanceFile), "- [pass] export works\n")
		mustWrite(t, run.Path(state.VerifyDemoFile), "result: verified\nbefore: n/a: new feature\nafter: exported orders\n")
		mustCLI(t, "check")
		mustCLI(t, "submit", "code")
	}
	refused(t, "unknown revise gate", "revise", "plan")
	submitCode()
	refused(t, "illegal revise review", "revise", "review")
	mustWrite(t, filepath.Join(root, "export.txt"), "first correction")
	mustCLI(t, "check")
	refused(t, "revise code", "approve", "code", "--agent-judgment")
	mustCLI(t, "revise", "code")
	submitCode()
	mustCLI(t, "approve", "code", "--agent-judgment")
	mustWrite(t, run.Path("review.md"), "must fix the header")
	mustCLI(t, "submit", "review")

	mustWrite(t, filepath.Join(root, "export.txt"), "corrected header")
	mustCLI(t, "check")
	refused(t, "revise review", "approve", "review", "--agent-judgment")
	out := mustCLI(t, "revise", "review", run.Slug)
	if !strings.Contains(out, "plan_approved") || !strings.Contains(out, "next:") {
		t.Fatalf("missing revision guidance: %s", out)
	}
	archives, err := os.ReadDir(run.Path("revisions"))
	if err != nil || len(archives) != 2 {
		t.Fatalf("each correction must have its own archive: %v, %v", archives, err)
	}
	refused(t, "illegal submit review", "submit", "review")
	submitCode()
	mustCLI(t, "approve", "code", "--agent-judgment")
	refused(t, "missing artifact review.md", "submit", "review")
	mustWrite(t, run.Path("review.md"), "no findings")
	mustCLI(t, "submit", "review")
	mustCLI(t, "approve", "review", "--agent-judgment")
	refused(t, "illegal revise review", "revise", "review")

	// Committing exactly the submitted files is fine, changing them and rerunning check isn't.
	runGit(t, root, "add", "export.txt")
	runGit(t, root, "commit", "-m", "export")
	if err := latestRun(t, root).ValidateSubmittedTree(); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, "export.txt"), "post-review edit")
	mustCLI(t, "check")
	run = latestRun(t, root)
	if problems := run.VerifyProblems(); len(problems) != 0 {
		t.Fatalf("expected a fresh passing check: %v", problems)
	}
	if err := run.ValidateSubmittedTree(); err == nil {
		t.Fatal("a new check must not transfer approvals to a new tree")
	}
}
