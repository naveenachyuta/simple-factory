package repoutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func gitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "test"},
	} {
		run(t, dir, args...)
	}
	write(t, dir, ".gitignore", "build/\n")
	write(t, dir, "main.go", "package main\n")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", "first")
	return dir
}

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hash(t *testing.T, dir string) string {
	t.Helper()
	h, err := WorkTreeHash(dir, ".simple-factory")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestWorkTreeHashFollowsTheCodeAndNothingElse(t *testing.T) {
	dir := gitRepo(t)
	start := hash(t, dir)

	write(t, dir, "build/out.bin", "ignored")
	write(t, dir, ".simple-factory/conversations/x/verify-gates.md", "result: pass\n")
	if got := hash(t, dir); got != start {
		t.Error("ignored files and the pipeline folder must not change the hash")
	}

	write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
	edited := hash(t, dir)
	if edited == start {
		t.Error("an uncommitted edit must change the hash")
	}
	run(t, dir, "commit", "-q", "-am", "edit")
	if got := hash(t, dir); got != edited {
		t.Error("committing the same content must not change the hash")
	}

	write(t, dir, "new.go", "package main\n")
	if got := hash(t, dir); got == edited {
		t.Error("a new untracked file must change the hash")
	}
	if err := os.Remove(filepath.Join(dir, "new.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "main.go")); err != nil {
		t.Fatal(err)
	}
	if got := hash(t, dir); got == edited {
		t.Error("deleting a tracked file must change the hash")
	}
}

func TestWorkTreeHashLeavesOutAnExcludedFolderThatIsIgnoredOrTracked(t *testing.T) {
	dir := gitRepo(t)
	write(t, dir, ".simple-factory/config.toml", "check_command = \"true\"\n")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", "pipeline config")
	write(t, dir, ".gitignore", "build/\n.simple-factory/conversations/\n")
	start := hash(t, dir)
	write(t, dir, ".simple-factory/conversations/x/plan.md", "# Plan\n")
	write(t, dir, ".simple-factory/config.toml", "check_command = \"make\"\n")
	if got := hash(t, dir); got != start {
		t.Error("nothing under the excluded folder may change the hash")
	}
}

func TestWorkTreeHashLeavesTheRealIndexAlone(t *testing.T) {
	dir := gitRepo(t)
	write(t, dir, "new.go", "package main\n")
	hash(t, dir)
	out, err := GitOutput(dir, "status", "--porcelain")
	if err != nil {
		t.Fatal(err)
	}
	if out != "?? new.go\n" {
		t.Errorf("the file should still be untracked, got %q", out)
	}
}

func TestWorkTreeHashOutsideGitIsAnError(t *testing.T) {
	if _, err := WorkTreeHash(t.TempDir()); err == nil {
		t.Error("expected an error outside a git checkout")
	}
}

func TestDirtyPathsFindsUncommittedChangesOutsideExcludedFolders(t *testing.T) {
	dir := gitRepo(t)
	if dirty, err := DirtyPaths(dir, ".simple-factory"); err != nil || len(dirty) != 0 {
		t.Fatalf("clean repo: dirty=%v err=%v", dirty, err)
	}
	// Changes inside the excluded folder or ignored paths do not count.
	write(t, dir, ".simple-factory/config.toml", "check_command = \"true\"\n")
	write(t, dir, "build/out.bin", "ignored")
	if dirty, err := DirtyPaths(dir, ".simple-factory"); err != nil || len(dirty) != 0 {
		t.Fatalf("excluded/ignored changes should not be dirty: dirty=%v err=%v", dirty, err)
	}
	// Untracked, modified, and renamed files do count.
	write(t, dir, "untracked.go", "package main\n")
	write(t, dir, "main.go", "package main\n// edited\n")
	dirty, err := DirtyPaths(dir, ".simple-factory")
	if err != nil {
		t.Fatal(err)
	}
	if len(dirty) != 2 {
		t.Fatalf("expected 2 dirty paths, got %v", dirty)
	}
	run(t, dir, "add", "-A")
	run(t, dir, "mv", "untracked.go", "renamed.go")
	dirty, err = DirtyPaths(dir, ".simple-factory")
	if err != nil {
		t.Fatal(err)
	}
	if len(dirty) != 2 {
		t.Fatalf("renamed/staged paths should be reported once each, got %v", dirty)
	}
}

func TestWorkTreeHashDetectsSameSecondSameSizeEdits(t *testing.T) {
	dir := gitRepo(t)
	write(t, dir, "calc.go", "package main\nfunc Add(a, b int) int { return a + b }\n")
	run(t, dir, "add", "calc.go")
	run(t, dir, "commit", "-q", "-m", "add calc")
	before := hash(t, dir)

	// Overwrite in place with the exact same byte length, then make the file's mtime match the
	// real index's mtime (reproducing a same-second edit) and wait past the second boundary so a
	// newly created copy of the index would otherwise get a newer mtime and skip racy-git checks.
	idxPath := filepath.Join(dir, ".git", "index")
	idxInfo, err := os.Stat(idxPath)
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "calc.go", "package main\nfunc Add(a, b int) int { return a - b }\n")
	if err := os.Chtimes(filepath.Join(dir, "calc.go"), idxInfo.ModTime(), idxInfo.ModTime()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)

	after := hash(t, dir)
	if after == before {
		t.Fatal("same-second same-size edit was missed because temp index did not preserve real index mtime")
	}
}
