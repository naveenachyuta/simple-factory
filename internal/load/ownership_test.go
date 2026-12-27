package load

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func loadOK(t *testing.T, root string, opt Options) {
	t.Helper()
	if rep, err := Load(root, opt); err != nil {
		t.Fatalf("load: %v (%+v)", err, rep)
	}
}

func readText(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSharedInstructionFilesKeepOneAuthoritativeBlockAndTheLink(t *testing.T) {
	for _, tc := range []struct {
		link, target  string
		hard, missing bool
	}{
		{"CLAUDE.md", "AGENTS.md", false, false},
		{"AGENTS.md", "CLAUDE.md", false, false},
		{"CLAUDE.md", "AGENTS.md", true, false},
		{"CLAUDE.md", "AGENTS.md", false, true},
		{"AGENTS.md", "CLAUDE.md", false, true},
	} {
		t.Run(tc.link, func(t *testing.T) {
			root := t.TempDir()
			link, target := filepath.Join(root, tc.link), filepath.Join(root, tc.target)
			if !tc.missing {
				mustWrite(t, target, "keep\n")
			}
			var err error
			if tc.hard {
				err = os.Link(target, link)
			} else {
				err = os.Symlink(tc.target, link)
			}
			if err != nil {
				t.Fatal(err)
			}
			loadOK(t, root, Options{})
			loadOK(t, root, Options{Upgrade: true})
			if err := Doctor(root, io.Discard); err != nil {
				t.Fatal(err)
			}
			text := readText(t, target)
			if strings.Count(text, AgentsStartMark) != 1 || !strings.Contains(text, "MANDATORY") {
				t.Fatalf("wrong shared block: %s", text)
			}
			if _, err := Unload(root); err != nil {
				t.Fatal(err)
			}
			a, err := os.Stat(link)
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.Stat(target)
			if err != nil || !os.SameFile(a, b) {
				t.Fatal("unload broke the link")
			}
			if got := readText(t, link); strings.Contains(got, AgentsStartMark) || !tc.missing && !strings.Contains(got, "keep") {
				t.Fatalf("unexpected shared file after unload: %s", got)
			}
		})
	}
}

func TestLinkedInstructionsAndExistingLinkedStandardsStayLinked(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "guide.md"), "house instructions")
	for _, rel := range []string{"CLAUDE.md", "AGENTS.md"} {
		if err := os.Symlink("guide.md", filepath.Join(root, rel)); err != nil {
			t.Fatal(err)
		}
	}
	standards := filepath.Join(root, ".cursor/skills/software-testing")
	source := t.TempDir()
	mustWrite(t, filepath.Join(source, "SKILL.md"), "house testing")
	if err := os.MkdirAll(filepath.Dir(standards), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, standards); err != nil {
		t.Fatal(err)
	}
	loadOK(t, root, Options{Upgrade: true})
	if !strings.Contains(readText(t, filepath.Join(root, "guide.md")), "MANDATORY") {
		t.Fatal("the shared instructions should contain the AGENTS block")
	}
	if _, err := Load(root, Options{UpgradeStandards: true}); err == nil {
		t.Fatal("upgrading through a symlink must fail")
	}
	if _, err := Unload(root); err != nil {
		t.Fatal(err)
	}
	if readText(t, filepath.Join(standards, "SKILL.md")) != "house testing" {
		t.Fatal("changed linked standards")
	}
}

func TestBadMarkersStopLoadAndUnloadBeforeAnyChanges(t *testing.T) {
	pair := AgentsStartMark + "\n" + AgentsEndMark
	for _, file := range []string{"CLAUDE.md", "AGENTS.md"} {
		for _, bad := range []string{AgentsStartMark, AgentsEndMark, AgentsEndMark + AgentsStartMark, pair + pair, pair + AgentsEndMark} {
			t.Run(file, func(t *testing.T) {
				root := t.TempDir()
				loadOK(t, root, Options{})
				mustWrite(t, filepath.Join(root, file), bad)
				before, err := treeHash(os.DirFS(root))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := Load(root, Options{Force: true}); err == nil || !strings.Contains(err.Error(), file) {
					t.Fatalf("load should report bad markers in %s: %v", file, err)
				}
				if err := Doctor(root, io.Discard); err == nil || !strings.Contains(err.Error(), file) {
					t.Fatalf("doctor should report bad markers in %s: %v", file, err)
				}
				if _, err := Unload(root); err == nil || !strings.Contains(err.Error(), file) {
					t.Fatalf("unload should report bad markers in %s: %v", file, err)
				}
				if got, err := treeHash(os.DirFS(root)); err != nil || got != before {
					t.Fatalf("bad markers changed the tree: %v", err)
				}
			})
		}
	}
}

func TestFileAndDanglingSymlinkCollisionsStopLoadBeforeAnyChanges(t *testing.T) {
	for _, rel := range []string{".claude/skills/simple-factory-pr", ".cursor/skills/software-testing", ".claude/skills", ".simple-factory/references"} {
		for _, link := range []bool{false, true} {
			t.Run(rel, func(t *testing.T) {
				root := t.TempDir()
				dest := filepath.Join(root, rel)
				mustWrite(t, dest, "mine")
				if link {
					if err := os.Remove(dest); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink("missing", dest); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := Load(root, Options{}); err == nil || !strings.Contains(err.Error(), rel) {
					t.Fatalf("missing conflict at %s: %v", rel, err)
				}
				if _, err := os.Lstat(dest); err != nil || fileExists(filepath.Join(root, "AGENTS.md")) || SkillDirExists(root, DefaultOrchestrator) {
					t.Fatal("load mutated the repo before reporting a conflict")
				}
			})
		}
	}
}

func TestUpgradesDoNotClaimPreexistingStandardsOrCursorRules(t *testing.T) {
	root := t.TempDir()
	dir := ".cursor/skills/software-principles"
	preexisting := filepath.Join(root, dir, "SKILL.md")
	rule := filepath.Join(root, cursorRuleRel)
	mustWrite(t, preexisting, "house")
	mustWrite(t, rule, "custom")
	loadOK(t, root, Options{})
	standard := filepath.Join(root, ".claude/skills/software-principles/SKILL.md")
	pipeline := filepath.Join(root, ".claude/skills/simple-factory/SKILL.md")
	mustWrite(t, standard, "edited")
	mustWrite(t, pipeline, "edited")
	loadOK(t, root, Options{Upgrade: true})
	if readText(t, preexisting) != "house" || readText(t, standard) != "edited" || readText(t, pipeline) == "edited" {
		t.Fatal("--upgrade must refresh only pipeline skills")
	}
	mustWrite(t, pipeline, "edited")
	loadOK(t, root, Options{UpgradeStandards: true})
	if readText(t, preexisting) == "house" || readText(t, standard) == "edited" || readText(t, pipeline) != "edited" {
		t.Fatal("--upgrade-standards must refresh only bundled standards")
	}
	man, err := readManifest(filepath.Join(root, ".simple-factory", LoadedManifest))
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(man.SkillDirs, dir) || slices.Contains(man.Files, cursorRuleRel) || slices.Contains(man.Files, dir) {
		t.Fatal("claimed ownership of preexisting paths")
	}
	if _, err := Unload(root); err != nil {
		t.Fatal(err)
	}
	if !fileExists(preexisting) || readText(t, rule) != "custom" || readText(t, pipeline) != "edited" || fileExists(standard) {
		t.Fatal("unload did not respect ownership")
	}
}

func TestUnloadPreservesModifiedSkillsRuleAndBlocks(t *testing.T) {
	root := t.TempDir()
	loadOK(t, root, Options{})
	paths := []string{".cursor/skills/software-testing/SKILL.md", ".claude/skills/simple-factory/notes.txt", cursorRuleRel}
	for _, rel := range paths {
		mustWrite(t, filepath.Join(root, rel), "mine")
	}
	loadOK(t, root, Options{})
	mustWrite(t, filepath.Join(root, "AGENTS.md"), AgentsStartMark+"\nmine\n"+AgentsEndMark)
	rep, err := Unload(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Skipped) < 4 {
		t.Errorf("missing skipped paths: %+v", rep)
	}
	for _, rel := range append(paths, "AGENTS.md") {
		if !strings.Contains(readText(t, filepath.Join(root, rel)), "mine") {
			t.Errorf("lost edits to %s", rel)
		}
	}
}

func TestLegacyManifestWithoutHashesOnlyRemovesUnchangedBundledSkills(t *testing.T) {
	root := t.TempDir()
	loadOK(t, root, Options{})
	file := filepath.Join(root, ".simple-factory", LoadedManifest)
	man, err := readManifest(file)
	if err != nil {
		t.Fatal(err)
	}
	man.Hashes = nil
	man.Files = nil // older reloads lost the list of previously created files
	data, err := json.Marshal(man)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, file, string(data))
	edited := filepath.Join(root, ".cursor/skills/simple-factory/SKILL.md")
	mustWrite(t, edited, "keep")
	if _, err := Unload(root); err != nil {
		t.Fatal(err)
	}
	if readText(t, edited) != "keep" || fileExists(filepath.Join(root, ".claude/skills/simple-factory")) || !fileExists(filepath.Join(root, cursorRuleRel)) {
		t.Fatal("legacy unload should keep edits and rules of uncertain ownership")
	}
}

func TestManifestCannotClaimSkillsOutsideTheSelectedRoots(t *testing.T) {
	for _, rel := range []string{"../simple-factory", ".agents/skills/simple-factory", "custom/simple-factory", ".cursor/skills/../skills/simple-factory", ".cursor/skills/custom"} {
		t.Run(rel, func(t *testing.T) {
			root := t.TempDir()
			loadOK(t, root, Options{})
			file := filepath.Join(root, ".simple-factory", LoadedManifest)
			man, err := readManifest(file)
			if err != nil {
				t.Fatal(err)
			}
			man.SkillDirs = append(man.SkillDirs, rel)
			data, err := json.Marshal(man)
			if err != nil {
				t.Fatal(err)
			}
			mustWrite(t, file, string(data))
			if _, err := Load(root, Options{Force: true}); err == nil {
				t.Fatal("load accepted invalid manifest")
			}
			if _, err := Unload(root); err == nil || !SkillDirExists(root, DefaultOrchestrator) || readText(t, file) != string(data) {
				t.Fatal("unload did not reject bad manifest before removing files")
			}
		})
	}
}

func TestSymlinkedSkillParentCannotRedirectAnUpgradeOrUnload(t *testing.T) {
	root := t.TempDir()
	loadOK(t, root, Options{})
	dir := filepath.Join(root, ".cursor/skills")
	target := filepath.Join(t.TempDir(), "skills")
	if err := os.Rename(dir, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root, Options{Force: true}); err == nil {
		t.Fatal("accepted a symlinked skill parent")
	}
	if _, err := Unload(root); err == nil || !fileExists(filepath.Join(target, DefaultOrchestrator, "SKILL.md")) {
		t.Fatal("unload followed a symlink")
	}
}

func TestGenericLayoutPersistsUntilUnloadAndChecksOnlyGenericSkills(t *testing.T) {
	root := t.TempDir()
	if _, err := Load(root, Options{Harness: "unknown"}); err == nil {
		t.Fatal("accepted unknown harness")
	}
	loadOK(t, root, Options{Harness: "agents"})
	loadOK(t, root, Options{Upgrade: true})
	for _, rel := range []string{".cursor", ".claude", "CLAUDE.md"} {
		if fileExists(filepath.Join(root, rel)) {
			t.Fatalf("generic load created %s", rel)
		}
	}
	if err := Doctor(root, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !SkillDirExists(root, DefaultOrchestrator) {
		t.Fatal("missing generic skill")
	}
	mustWrite(t, filepath.Join(root, ".cursor/skills/simple-factory/SKILL.md"), "other")
	mustWrite(t, filepath.Join(root, "CLAUDE.md"), AgentsStartMark)
	if err := os.RemoveAll(filepath.Join(root, ".agents/skills/simple-factory")); err != nil {
		t.Fatal(err)
	}
	if err := Doctor(root, io.Discard); err == nil || !strings.Contains(err.Error(), ".agents/skills") {
		t.Fatalf("doctor should not use Cursor skills: %v", err)
	}
	loadOK(t, root, Options{})
	if _, err := Unload(root); err != nil {
		t.Fatal(err)
	}
	if fileExists(filepath.Join(root, ".agents/skills/simple-factory")) || readText(t, filepath.Join(root, "CLAUDE.md")) != AgentsStartMark || !SkillDirExists(root, DefaultOrchestrator) {
		t.Fatal("unload did not respect the generic layout")
	}
}

func TestDoctorWarnsWithoutGHAndRequiresShippedReferencesAndEnabledLanes(t *testing.T) {
	root := t.TempDir()
	loadOK(t, root, Options{})
	t.Setenv("PATH", t.TempDir())
	for _, dir := range skillRoots("") {
		for _, name := range []string{DefaultContext, DefaultLearn, DefaultVerify} {
			if err := os.RemoveAll(filepath.Join(root, dir, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	mustWrite(t, ConfigPath(root), "[lanes]\nverify = false\n")
	var out strings.Builder
	if err := Doctor(root, &out); err != nil || !strings.Contains(out.String(), "warning: gh not on PATH") {
		t.Fatalf("doctor: %v, output: %s", err, out.String())
	}
	mustWrite(t, ConfigPath(root), "[lanes]\nlearn = true\ncontext = true\n")
	if err := os.Remove(filepath.Join(root, ".simple-factory/references/plain-language.md")); err != nil {
		t.Fatal(err)
	}
	err := Doctor(root, io.Discard)
	for _, want := range []string{"skills.learn", "skills.context", "skills.verify", "standards.onboarding", "references/plain-language.md"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("doctor should report %s: %v", want, err)
		}
	}
}

func TestGeneratedIgnoreRulesCoverRuntimeFilesAndWorktreeLinksButNotConfigOrManifest(t *testing.T) {
	root := initGitRepo(t)
	loadOK(t, root, Options{})
	for _, sub := range []string{"references", "conversations"} {
		dest := filepath.Join(root, ".simple-factory", sub)
		if err := os.RemoveAll(dest); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(t.TempDir(), dest); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"references", "conversations", "watch-state.json", "watch-state.json.tmp", "watch-state.json.123.tmp", "watch.lock", "watch-paused", ConfigFile, LoadedManifest} {
		cmd := exec.Command("git", "check-ignore", "--no-index", "-q", ".simple-factory/"+name)
		cmd.Dir = root
		want := name != ConfigFile && name != LoadedManifest
		if err := cmd.Run(); (err == nil) != want || cmd.ProcessState.ExitCode() > 1 {
			t.Errorf("check-ignore %s: %v, want ignored=%t", name, err, want)
		}
	}
}
