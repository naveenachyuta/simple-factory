package load

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadLanesDefaults(t *testing.T) {
	got := mustConfig(t, t.TempDir()).Lanes
	if got.Verify != true || got.Context || got.Learn || got.Autonomous || !got.Worktree {
		t.Fatalf("unexpected defaults %+v", got)
	}
}

func TestReadLanesWorktreeOff(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".simple-factory")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "[lanes]\nworktree = false\n"
	if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	got := mustConfig(t, root).Lanes
	if got.Worktree {
		t.Fatalf("expected worktree false, got %+v", got)
	}
}

func TestReadLanesLearnFlag(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".simple-factory")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "[lanes]\nlearn = true\nverify = false\n"
	if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	got := mustConfig(t, root).Lanes
	if !got.Learn || got.Verify {
		t.Fatalf("got %+v", got)
	}
}
