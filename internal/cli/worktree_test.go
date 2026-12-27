package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
	"github.com/naveenachyuta/simple-factory/internal/state"
	"github.com/naveenachyuta/simple-factory/internal/worktree"
)

func TestPrimaryRepoRootViaSymlink(t *testing.T) {
	primary := t.TempDir()
	wt := t.TempDir()
	pipe := filepath.Join(primary, ".simple-factory")
	if err := os.MkdirAll(pipe, 0o755); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(wt, pipe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(rel, filepath.Join(wt, ".simple-factory")); err != nil {
		t.Fatal(err)
	}
	got := worktree.PrimaryRoot(wt)
	want, err := filepath.EvalSymlinks(primary)
	if err != nil {
		t.Fatal(err)
	}
	gotEval, err := filepath.EvalSymlinks(got)
	if err != nil {
		t.Fatal(err)
	}
	if gotEval != want {
		t.Fatalf("got %q want %q", gotEval, want)
	}
}

func TestEnsureWorktree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	parent := t.TempDir()
	root := filepath.Join(parent, "demo-repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "init")
	runGit(t, root, "config", "user.email", "t@example.com")
	runGit(t, root, "config", "user.name", "t")
	mustWrite(t, filepath.Join(root, "README.md"), "hi\n")
	runGit(t, root, "add", "README.md")
	runGit(t, root, "commit", "-m", "init")
	base, err := repoutil.GitOutput(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	run, err := state.CreateRun(root, "demo-slug", "https://example.com/1", base)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, run.Path("problem.md"), "# Summary\n**Type:** bug\n")
	if err := run.Submit("problem"); err != nil {
		t.Fatal(err)
	}
	if err := run.Approve("problem", state.ApprovalUser); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, run.Path("plan.md"), "# plan\n")
	if err := run.Submit("plan"); err != nil {
		t.Fatal(err)
	}
	if err := run.Approve("plan", state.ApprovalUser); err != nil {
		t.Fatal(err)
	}

	path, branch, created, err := ensureWorktree(root, run)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected created")
	}
	if branch == "" || path == "" {
		t.Fatalf("empty branch/path %q %q", branch, path)
	}
	if filepath.Dir(path) != parent {
		t.Fatalf("expected sibling worktree under %s, got %s", parent, path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(path, ".simple-factory")
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected symlink .simple-factory: %v %#v", err, st)
	}

	_, _, created2, err := ensureWorktree(root, run)
	if err != nil {
		t.Fatal(err)
	}
	if created2 {
		t.Fatal("expected reuse")
	}

	// After the PR is merged, the worktree and its branch go; the run folder stays.
	run.Meta.WorktreePath, run.Meta.Branch = path, branch
	run.Meta.PublishedSHA = strings.TrimSpace(base)
	if err := run.Save(); err != nil {
		t.Fatal(err)
	}
	runGit(t, path, "commit", "--allow-empty", "-m", "later local work")
	if err := removeRunWorktree(root, run.Slug); err == nil {
		t.Fatal("unpublished local commit must prevent cleanup")
	}
	tip, err := repoutil.GitOutput(path, "rev-parse", "HEAD")
	if err != nil || strings.TrimSpace(tip) == run.Meta.PublishedSHA {
		t.Fatalf("cleanup lost work: %s, %v", tip, err)
	}
	run.Meta.PublishedSHA = strings.TrimSpace(tip)
	if err := run.Save(); err != nil {
		t.Fatal(err)
	}
	if err := removeRunWorktree(root, run.Slug); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("worktree should be gone: %v", err)
	}
	if _, err := repoutil.GitOutput(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		t.Error("branch should be gone")
	}
	if _, err := state.LoadRun(root, run.Slug); err != nil {
		t.Errorf("the run folder must be kept: %v", err)
	}
	if err := removeRunWorktree(root, run.Slug); err != nil {
		t.Errorf("cleaning up twice should be harmless: %v", err)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v (%s)", args, err, out)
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
