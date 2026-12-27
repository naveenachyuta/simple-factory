package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
	"github.com/naveenachyuta/simple-factory/internal/state"
)

func TestPublicationUsesOnlyTheApprovedLinkedCheckoutAndRecoversAnInterruptedDraft(t *testing.T) {
	primary := commandRepo(t, "")
	bare := localPushOrigin(t, primary)
	log := fakeGH(t)
	linked := filepath.Join(filepath.Dir(primary), "alternate")
	runGit(t, primary, "worktree", "add", "-b", "release", linked)
	t.Chdir(linked)
	mustWrite(t, state.PipelineDir(linked)+"/config.toml", "check_command = 'test -f change.txt'\n[lanes]\nworktree = false\n")
	mustCLI(t, "start", "private background")
	run := latestRun(t, linked)
	mustWrite(t, run.Path("problem.md"), "# Summary\n\nType: bug\n\nCorrect the export.\n")
	mustCLI(t, "submit", "problem")
	mustCLI(t, "approve", "problem", "--user-said-yes", "--fast")
	mustWrite(t, filepath.Join(linked, "change.txt"), "approved")
	runGit(t, linked, "add", "change.txt")
	runGit(t, linked, "commit", "-m", "fix: change")
	sha, err := repoutil.GitOutput(linked, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	sha = strings.TrimSpace(sha)
	mustWrite(t, run.Path("standards-check.md"), "checked")
	mustWrite(t, run.Path(state.VerifyAcceptanceFile), "- [pass] export works\n")
	mustCLI(t, "check")
	mustCLI(t, "submit", "code")
	mustCLI(t, "approve", "code", "--user-said-yes")

	t.Setenv("FAKE_MERGE_BASE", "unrelated")
	refused(t, "does not contain", "pr")
	t.Setenv("FAKE_MERGE_BASE", "")
	t.Setenv("FAKE_CREATE_INTERRUPTED", "1")
	refused(t, "create draft PR", "pr")
	m := latestRun(t, linked).Meta
	if !m.PublishPending || m.PublishedSHA != sha || m.BaseBranch != "release" {
		t.Fatalf("missing publication checkpoint: %+v", m)
	}
	got, err := repoutil.GitOutput(bare, "rev-parse", "refs/heads/"+m.Branch)
	if err != nil || strings.TrimSpace(got) != sha {
		t.Fatalf("pushed %q instead of %s: %v", got, sha, err)
	}
	t.Setenv("FAKE_PRS", `[{"headRefOid":"different","url":"https://example.com/unrelated"}]`)
	refused(t, "does not match", "pr")
	t.Setenv("FAKE_PRS", `[{"headRefOid":"`+sha+`","url":"https://example.com/recovered"}]`)
	mustCLI(t, "pr")
	m = latestRun(t, linked).Meta
	if m.PublishPending || m.Status != state.PROpened || m.PRURL != "https://example.com/recovered" {
		t.Fatalf("failed to recover: %+v", m)
	}
	args, err := os.ReadFile(log)
	if err != nil || strings.Count(string(args), "pr\ncreate\n") != 1 {
		t.Fatalf("expected one creation: %s (%v)", args, err)
	}
	for root, want := range map[string]string{primary: "main", linked: "release"} {
		if current, err := repoutil.GitOutput(root, "branch", "--show-current"); err != nil || strings.TrimSpace(current) != want {
			t.Fatalf("unexpected branch in %s: %s, %v", root, current, err)
		}
	}
}

func TestWorktreeCommandsPreferTheirOwnRunOverMoreRecentActivity(t *testing.T) {
	root := commandRepo(t, "")
	fakeGH(t)
	mustCLI(t, "start", "first")
	toPlanApproved(t, latestRun(t, root), "feature", "--user-said-yes")
	mustCLI(t, "worktree")
	first := latestRun(t, root)
	mustCLI(t, "start", "second")
	second := latestRun(t, root)
	refused(t, "explicit slug", "submit", "problem")
	t.Chdir(first.WorkDir())
	if out := mustCLI(t, "status"); !strings.Contains(out, "slug: "+first.Slug) {
		t.Fatalf("status resolved another checkout: %s", out)
	}
	mustCLI(t, "reject", "code")
	if r, err := state.LoadRun(root, second.Slug); err != nil || r.Meta.Status != state.Sourced {
		t.Fatalf("another run was modified: %+v (%v)", r, err)
	}
}

func TestWatcherReconcilesPendingCreationEvenIfTheLocalCheckoutHasMovedOn(t *testing.T) {
	root := commandRepo(t, "")
	localPushOrigin(t, root)
	fakeGH(t)
	mustCLI(t, "start", "background")
	run := latestRun(t, root)
	run.Meta.Status, run.Meta.Branch = state.ReviewApproved, "ship"
	run.Meta.PublishPending, run.Meta.PublishedSHA = true, run.Meta.BaseRef
	if err := run.Save(); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, "notes.txt"), "later work")
	t.Setenv("FAKE_PRS", `[{"headRefOid":"`+run.Meta.PublishedSHA+`","url":"https://example.com/recovered"}]`)
	link, err := openedPRFor(root)(run.Slug)
	if err != nil || link != "https://example.com/recovered" || latestRun(t, root).Meta.Status != state.PROpened {
		t.Fatalf("pending PR was not reconciled: %s (%v)", link, err)
	}
}
