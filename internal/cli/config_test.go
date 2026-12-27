package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/naveenachyuta/simple-factory/internal/load"
)

func TestStartReadsAutonomousFromLanes(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".simple-factory")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfg, []byte("check_command = \"x\"\n\n[lanes]\nverify = true\nautonomous = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !readAutonomous(t, root) {
		t.Fatal("expected autonomous true")
	}
	if err := os.WriteFile(cfg, []byte("[lanes]\nautonomous = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if readAutonomous(t, root) {
		t.Fatal("expected autonomous false")
	}
}

func readAutonomous(t *testing.T, root string) bool {
	t.Helper()
	cfg, err := load.ReadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Lanes.Autonomous
}
