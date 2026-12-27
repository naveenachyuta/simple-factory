package load

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadStandardsDefaults(t *testing.T) {
	root := t.TempDir()
	got := mustConfig(t, root).Standards
	want := DefaultStandards()
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestReadStandardsCustom(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".simple-factory")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `
[standards]
principles = "acme-principles"
testing = 'acme-testing'
quality_gates = "acme-qg"
onboarding = "acme-onboard"
`
	if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	got := mustConfig(t, root).Standards
	if got.Principles != "acme-principles" || got.Testing != "acme-testing" ||
		got.QualityGates != "acme-qg" || got.Onboarding != "acme-onboard" {
		t.Fatalf("unexpected %+v", got)
	}
}

func TestSkillDirExists(t *testing.T) {
	root := t.TempDir()
	skill := filepath.Join(root, ".cursor", "skills", "acme-principles")
	if err := os.MkdirAll(skill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("# x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !SkillDirExists(root, "acme-principles") {
		t.Fatal("expected skill to exist")
	}
	if SkillDirExists(root, "missing") {
		t.Fatal("expected missing")
	}
}
