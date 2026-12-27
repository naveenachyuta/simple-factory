package load

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadPipelineSkillsDefaults(t *testing.T) {
	root := t.TempDir()
	got := mustConfig(t, root).Skills
	want := DefaultPipelineSkills()
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestReadPipelineSkillsCustomReview(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".simple-factory")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `
[skills]
review = "my-code-reviewer"
plan = "my-team-planner"
`
	if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	got := mustConfig(t, root).Skills
	if got.Review != "my-code-reviewer" {
		t.Fatalf("review=%q", got.Review)
	}
	if got.Plan != "my-team-planner" {
		t.Fatalf("plan=%q", got.Plan)
	}
	if got.Implement != DefaultImplement {
		t.Fatalf("implement should stay default, got %q", got.Implement)
	}
}
