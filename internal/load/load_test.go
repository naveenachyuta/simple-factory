package load

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRequiresUnloadingThePreviousInstallationAndPreservesItsRuns(t *testing.T) {
	root := initGitRepo(t)
	legacy := filepath.Join(root, ".coding-pipeline")
	manifest := filepath.Join(legacy, LoadedManifest)
	run := filepath.Join(legacy, "conversations", "old", "problem.md")
	mustWrite(t, manifest, "{}")
	mustWrite(t, run, "old run")

	if _, err := Load(root, Options{Force: true}); err == nil || !strings.Contains(err.Error(), "coding-pipeline unload") {
		t.Fatalf("expected instructions for unloading the previous installation, got %v", err)
	}
	if fileExists(filepath.Join(root, "AGENTS.md")) || fileExists(filepath.Join(root, ".simple-factory", LoadedManifest)) {
		t.Fatal("load installed a second set of instructions")
	}
	// Unloading leaves the old conversations in place.
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root, Options{}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(run); err != nil || string(data) != "old run" {
		t.Fatalf("old run changed: %q, %v", data, err)
	}
}

func TestLoadUnloadMergeAgents(t *testing.T) {
	root := initGitRepo(t)
	mustWrite(t, filepath.Join(root, "AGENTS.md"), "# Existing\n\nKeep me.\n")
	mustWrite(t, filepath.Join(root, ".cursor", "skills", "other", "SKILL.md"), "---\nname: other\n---\n")

	rep, err := Load(root, Options{})
	if err != nil {
		t.Fatalf("load: %v\n%+v", err, rep)
	}
	if !fileExists(filepath.Join(root, ".cursor", "skills", "simple-factory", "SKILL.md")) {
		t.Fatal("missing simple-factory skill")
	}
	if !fileExists(filepath.Join(root, ".claude", "skills", "simple-factory", "SKILL.md")) {
		t.Fatal("missing claude skill")
	}
	if !fileExists(filepath.Join(root, ".cursor", "skills", "other", "SKILL.md")) {
		t.Fatal("clobbered unrelated skill")
	}
	agents, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if !strings.Contains(string(agents), "Keep me.") {
		t.Fatal("lost existing AGENTS content")
	}
	if !strings.Contains(string(agents), AgentsStartMark) {
		t.Fatal("missing agents markers")
	}
	if !strings.Contains(string(agents), "MANDATORY") {
		t.Fatal("AGENTS snippet should mandate simple-factory")
	}
	claude, _ := os.ReadFile(filepath.Join(root, "CLAUDE.md"))
	if !strings.Contains(string(claude), AgentsStartMark) || !strings.Contains(string(claude), "AGENTS.md") {
		t.Fatal("CLAUDE.md should point at AGENTS.md simple-factory block")
	}
	if !fileExists(filepath.Join(root, ".cursor", "rules", "simple-factory.mdc")) {
		t.Fatal("missing Cursor harness hook rule")
	}
	if err := Doctor(root, io.Discard); err != nil {
		t.Fatal(err)
	}

	// second load should skip without --upgrade
	rep2, err := Load(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep2.Skipped) == 0 {
		t.Fatal("expected skips on idempotent load")
	}

	if _, err := Unload(root); err != nil {
		t.Fatal(err)
	}
	if fileExists(filepath.Join(root, ".cursor", "skills", "simple-factory", "SKILL.md")) {
		t.Fatal("unload left pipeline skill")
	}
	if fileExists(filepath.Join(root, ".cursor", "rules", "simple-factory.mdc")) {
		t.Fatal("unload left cursor rule")
	}
	claude2, _ := os.ReadFile(filepath.Join(root, "CLAUDE.md"))
	if strings.Contains(string(claude2), AgentsStartMark) {
		t.Fatal("unload left CLAUDE.md simple-factory block")
	}
	if !fileExists(filepath.Join(root, ".cursor", "skills", "other", "SKILL.md")) {
		t.Fatal("unload removed unrelated skill")
	}
	agents2, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if strings.Contains(string(agents2), AgentsStartMark) {
		t.Fatal("unload left agents block")
	}
	if !strings.Contains(string(agents2), "Keep me.") {
		t.Fatal("unload damaged AGENTS.md")
	}
}

func TestLoadConflictWithoutForce(t *testing.T) {
	root := initGitRepo(t)
	mustWrite(t, filepath.Join(root, ".cursor", "skills", "simple-factory", "SKILL.md"), "foreign\n")
	_, err := Load(root, Options{})
	if err == nil {
		t.Fatal("expected conflict")
	}
	// A conflicted load must not write other managed or standards skills before aborting.
	if fileExists(filepath.Join(root, ".claude", "skills", "simple-factory", "SKILL.md")) ||
		fileExists(filepath.Join(root, ".cursor", "skills", "simple-factory-plan", "SKILL.md")) ||
		fileExists(filepath.Join(root, ".cursor", "skills", "software-principles", "SKILL.md")) {
		t.Fatal("conflict should abort before writing any skills")
	}
	_, err = Load(root, Options{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, ".cursor", "skills", "simple-factory", "SKILL.md"))
	if strings.Contains(string(data), "foreign") {
		t.Fatal("--force did not replace")
	}
	// Manifest skill_dirs must be sorted deterministically so loaded.json does not churn.
	man, err := readManifest(filepath.Join(root, ".simple-factory", LoadedManifest))
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(man.SkillDirs); i++ {
		if man.SkillDirs[i-1] > man.SkillDirs[i] {
			t.Fatalf("manifest skill_dirs not sorted: %v", man.SkillDirs)
		}
	}
}

func TestLoadWritesTheCheckCommandOfTheReposTaskRunner(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
		warns bool
	}{
		{"justfile", map[string]string{"justfile": "build:\n\tgo build\n\ncheck: build\n\tgo test\n"}, `check_command = "just check"`, false},
		{"justfile check-only line", map[string]string{"justfile": "check:\n\tgo test\n"}, `check_command = "just check"`, false},
		{"justfile check-lint is not check", map[string]string{"justfile": "check-lint:\n\tgo vet\n"}, `check_command = "make check"`, true},
		{"justfile check variable is not recipe", map[string]string{"justfile": "check := \"go test\"\n"}, `check_command = "make check"`, true},
		{"Makefile", map[string]string{"Makefile": ".PHONY: check\ncheck:\n\tgo test\n"}, `check_command = "make check"`, false},
		{"Makefile variable is not target", map[string]string{"Makefile": "check := go test\n"}, `check_command = "make check"`, true},
		{"package script", map[string]string{"package.json": `{"scripts":{"check":"tsc"}}`}, `check_command = "npm run check"`, false},
		{"justfile without check", map[string]string{"justfile": "build:\n\tgo build\n"}, `check_command = "make check"`, true},
		{"nothing", nil, `check_command = "make check"`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := initGitRepo(t)
			for name, body := range tc.files {
				mustWrite(t, filepath.Join(root, name), body)
			}
			rep, err := Load(root, Options{})
			if err != nil {
				t.Fatal(err)
			}
			cfg, _ := os.ReadFile(filepath.Join(root, ".simple-factory", ConfigFile))
			if !strings.Contains(string(cfg), tc.want) {
				t.Fatalf("config should contain %s, got:\n%s", tc.want, cfg)
			}
			if got := len(rep.Warnings) > 0; got != tc.warns {
				t.Fatalf("warnings = %v, want warning: %v", rep.Warnings, tc.warns)
			}
		})
	}
}

func initGitRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	run("git", "init")
	run("git", "config", "user.email", "test@example.com")
	run("git", "config", "user.name", "test")
	mustWrite(t, filepath.Join(root, "README.md"), "test\n")
	run("git", "add", ".")
	run("git", "commit", "-m", "init")
	return root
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

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestLoadAddsAGitignoreEntryThatIsOnlyPartOfAnotherLine(t *testing.T) {
	root := initGitRepo(t)
	// "!.simple-factory/conversations/" contains the entry load wants, but is not that entry.
	mustWrite(t, filepath.Join(root, ".gitignore"), "node_modules\n!.simple-factory/conversations/keep")
	if _, err := Load(root, Options{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]int{}
	for _, line := range strings.Split(string(data), "\n") {
		lines[strings.TrimSpace(line)]++
	}
	if lines["node_modules"] != 1 || lines["!.simple-factory/conversations/keep"] != 1 {
		t.Errorf("existing lines must be kept as they were:\n%s", data)
	}
	if lines[".simple-factory/conversations/"] != 1 {
		t.Errorf("the conversations entry must be added on its own line:\n%s", data)
	}
	if _, err := Load(root, Options{Upgrade: true}); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if string(again) != string(data) {
		t.Errorf("a second load must not add the entries again:\n%s", again)
	}
}
