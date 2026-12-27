package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
)

// newRepo makes a git repository with one commit and a .simple-factory folder that git ignores.
func newRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := filepath.Join(t.TempDir(), "shop")
	if err := os.MkdirAll(filepath.Join(root, pipelineDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(pipelineDir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-b", "main"}, {"config", "user.email", "t@example.com"}, {"config", "user.name", "t"},
		{"add", "."}, {"commit", "-m", "init"},
	} {
		if out, err := repoutil.GitCombined(root, args...); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	top, err := repoutil.GitRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	return top
}

func TestPathForIsBesideThePrimaryCheckout(t *testing.T) {
	got := PathFor(filepath.Join("/src", "shop"), "GH-12 Fix/Crash")
	if want := filepath.Join("/src", "shop-simple-factory-gh-12-fix-crash"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := PathFor(filepath.Join("/src", "shop"), "///"); got != filepath.Join("/src", "shop-simple-factory-run") {
		t.Errorf("a name with nothing usable in it falls back to run, got %q", got)
	}
}

func TestAddLinksThePipelineFolderAndRemoveTakesItAllAway(t *testing.T) {
	primary := newRepo(t)
	path := PathFor(primary, "gh-1-fix")
	if err := Add(primary, path, "me/simple-factory/gh-1-fix", "HEAD"); err != nil {
		t.Fatal(err)
	}
	if got := PrimaryRoot(path); got != primary {
		t.Errorf("from inside the worktree the primary checkout is %q, got %q", primary, got)
	}
	if got := PrimaryRoot(primary); got != primary {
		t.Errorf("the primary checkout is its own primary, got %q", got)
	}
	branch, err := repoutil.GitOutput(path, "branch", "--show-current")
	if err != nil || strings.TrimSpace(branch) != "me/simple-factory/gh-1-fix" {
		t.Errorf("worktree branch = %q, %v", branch, err)
	}

	// Uncommitted work is the user's: an unforced remove must refuse and leave it.
	if err := os.WriteFile(filepath.Join(path, "draft.txt"), []byte("wip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Remove(primary, path, false); err == nil {
		t.Fatal("a worktree with uncommitted work must not be removed without force")
	}
	if _, err := os.Stat(filepath.Join(path, "draft.txt")); err != nil {
		t.Fatalf("the uncommitted file must still be there: %v", err)
	}
	if got := PrimaryRoot(path); got != primary {
		t.Errorf("a worktree that was kept must still link to the primary checkout, got %q", got)
	}
	if err := Remove(primary, path, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the worktree should be gone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(primary, pipelineDir)); err != nil {
		t.Errorf("removing the worktree must not touch the primary checkout's pipeline folder: %v", err)
	}
	if err := Remove(primary, path, false); err != nil {
		t.Errorf("removing a worktree that is already gone should be harmless: %v", err)
	}
	if err := Remove(primary, primary, true); err != nil {
		t.Errorf("the primary checkout is never removed: %v", err)
	}
	if _, err := os.Stat(primary); err != nil {
		t.Fatal("the primary checkout must still exist")
	}
}

func TestAddAttachesToABranchThatAlreadyExists(t *testing.T) {
	primary := newRepo(t)
	if out, err := repoutil.GitCombined(primary, "branch", "me/simple-factory/resumed"); err != nil {
		t.Fatalf("%v (%s)", err, out)
	}
	path := PathFor(primary, "resumed")
	if err := Add(primary, path, "me/simple-factory/resumed", "HEAD"); err != nil {
		t.Fatalf("a run being resumed already has its branch: %v", err)
	}
	if err := Add(primary, path, "me/simple-factory/resumed", "HEAD"); err == nil {
		t.Error("adding a second worktree at the same path must fail with git's reason")
	}
}

func TestWorktreeWorksWhenPipelineConfigIsTrackedInGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := filepath.Join(t.TempDir(), "tracked-shop")
	if err := os.MkdirAll(filepath.Join(root, pipelineDir, "conversations", "gh-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".simple-factory/conversations/\n.simple-factory/references/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, pipelineDir, "config.toml"), []byte("check_command = \"true\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, pipelineDir, "conversations", "gh-1", "meta.json"), []byte(`{"slug":"gh-1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-b", "main"}, {"config", "user.email", "t@example.com"}, {"config", "user.name", "t"},
		{"add", "."}, {"commit", "-m", "init"},
	} {
		if out, err := repoutil.GitCombined(root, args...); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	primary, err := repoutil.GitRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	path := PathFor(primary, "gh-1")
	if err := Add(primary, path, "me/simple-factory/gh-1", "HEAD"); err != nil {
		t.Fatal(err)
	}
	// .simple-factory is a real directory because config.toml is tracked; conversations must still be shared.
	if got := PrimaryRoot(path); got != primary {
		t.Errorf("PrimaryRoot(%q) = %q, want %q", path, got, primary)
	}
	if _, err := os.Stat(filepath.Join(path, pipelineDir, "conversations", "gh-1", "meta.json")); err != nil {
		t.Fatalf("runs in primary must be visible from inside the worktree: %v", err)
	}
	// Unforced remove on a clean worktree should succeed (our sub-symlinks are cleaned first).
	if err := Remove(primary, path, false); err != nil {
		t.Fatalf("clean worktree with tracked config.toml should remove cleanly: %v", err)
	}
	// Primary's conversations must remain untouched.
	if _, err := os.Stat(filepath.Join(primary, pipelineDir, "conversations", "gh-1", "meta.json")); err != nil {
		t.Fatalf("primary conversations lost: %v", err)
	}
}

func TestSafeSegment(t *testing.T) {
	cases := map[string]string{
		"Alice":          "alice",
		"foo bar":        "foo-bar",
		"a@b":            "a-b",
		"...":            "",
		"already-ok_1.2": "already-ok_1.2",
		"../../etc":      "etc",
	}
	for in, want := range cases {
		if got := SafeSegment(in); got != want {
			t.Errorf("SafeSegment(%q) = %q, want %q", in, got, want)
		}
	}
}
