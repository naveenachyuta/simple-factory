// Package load installs the pipeline into a repository (skills, the AGENTS.md block, config.toml),
// removes it again, and reads config.toml.
package load

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/naveenachyuta/simple-factory/assets"
	"github.com/naveenachyuta/simple-factory/internal/version"
)

const (
	AgentsStartMark = "<!-- simple-factory:start -->"
	AgentsEndMark   = "<!-- simple-factory:end -->"
	LoadedManifest  = "loaded.json"
	ConfigFile      = "config.toml"
)

var managedPipelineSkills = []string{
	"simple-factory",
	"simple-factory-context",
	"simple-factory-intake",
	"simple-factory-verify",
	"simple-factory-plan",
	"simple-factory-implement",
	"simple-factory-review",
	"simple-factory-pr",
}

// standardsSkills are engineering house rules loaded into every repo.
// Installed only if missing unless Options.UpgradeStandards is set.
var standardsSkills = []string{
	"software-principles",
	"software-testing",
	"quality-gates",
	"learn-new-repository",
}

type Options struct {
	Force            bool
	UpgradeStandards bool
	Upgrade          bool
	Harness          string
}

type Manifest struct {
	Version   string            `json:"version"`
	LoadedAt  time.Time         `json:"loaded_at"`
	SkillDirs []string          `json:"skill_dirs"`
	Files     []string          `json:"files"`
	Harness   string            `json:"harness,omitempty"`
	Hashes    map[string]string `json:"hashes,omitempty"`
}

type Report struct {
	Created   []string
	Updated   []string
	Skipped   []string
	Conflicts []string
	Warnings  []string
}

func (r Report) Print(w io.Writer) {
	printList(w, "created", r.Created)
	printList(w, "updated", r.Updated)
	printList(w, "skipped", r.Skipped)
	printList(w, "conflicts", r.Conflicts)
	printList(w, "warnings", r.Warnings)
}

func printList(w io.Writer, label string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(w, "%s:\n", label)
	for _, i := range items {
		fmt.Fprintf(w, "  - %s\n", i)
	}
}

type skillWrite struct {
	rel                  string
	exists, replace, own bool
}

func planSkills(root string, man Manifest, opt Options, rep *Report) ([]skillWrite, error) {
	var writes []skillWrite
	for _, dir := range skillRoots(man.Harness) {
		if _, err := checkPath(root, dir, true); err != nil {
			return nil, err
		}
		for _, name := range slices.Concat(managedPipelineSkills, standardsSkills) {
			rel := dir + "/" + name
			dest := filepath.Join(root, filepath.FromSlash(rel))
			info, err := os.Lstat(dest)
			if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			exists := err == nil
			owned := slices.Contains(man.SkillDirs, rel)
			standard := slices.Contains(standardsSkills, name)
			replace := exists && !standard && opt.Force
			if exists && !replace {
				// A user can share an existing standards skill through a link.
				// Never overlay it or follow it for removal.
				if standard && !owned && !opt.UpgradeStandards && info.Mode()&os.ModeSymlink != 0 {
					if target, err := os.Stat(dest); err == nil && target.IsDir() {
						rep.Skipped = append(rep.Skipped, rel+" (linked standards skill)")
						continue
					}
				}
				if !info.IsDir() || !standard && !owned {
					rep.Conflicts = append(rep.Conflicts, rel)
					continue
				}
				if standard && !opt.UpgradeStandards || !standard && !opt.Upgrade {
					rep.Skipped = append(rep.Skipped, rel+" (existing skill)")
					continue
				}
				if err := checkTree(root, rel, assets.Skills, "skills/"+name); err != nil {
					return nil, err
				}
			}
			// --upgrade-standards may overlay a user's skill but does not
			// transfer ownership of the existing directory to the loader.
			writes = append(writes, skillWrite{rel, exists, replace, !exists || owned || replace})
		}
	}
	if len(rep.Conflicts) > 0 {
		return nil, fmt.Errorf("conflicts (move these paths or use --force for pipeline skills only):\n  %s", strings.Join(rep.Conflicts, "\n  "))
	}
	return writes, nil
}

func preflight(root, harness string, unload bool) (Manifest, []hook, error) {
	var man Manifest
	if harness != "" && harness != agentsHarness {
		return man, nil, fmt.Errorf("unknown --harness %q: use agents or omit --harness", harness)
	}
	if ok, err := checkPath(root, ".simple-factory/"+LoadedManifest, false); err != nil {
		return man, nil, err
	} else if ok {
		man, err = readManifest(filepath.Join(root, ".simple-factory", LoadedManifest))
		if err != nil {
			return man, nil, err
		}
		if harness != "" && harness != man.Harness {
			return man, nil, fmt.Errorf("run simple-factory unload before changing --harness")
		}
	} else if unload {
		return man, nil, fmt.Errorf("nothing to unload: missing .simple-factory/%s", LoadedManifest)
	} else {
		man.Harness = harness
	}
	if man.Harness != agentsHarness {
		if _, err := checkPath(root, cursorRuleRel, false); err != nil {
			return man, nil, err
		}
	}
	hooks, err := readHooks(root, man.Harness)
	return man, hooks, err
}

func Load(repoRoot string, opt Options) (Report, error) {
	var rep Report
	// Two installations would give the agent conflicting instructions and
	// independent watchers. Only the old CLI owns the old manifest and hooks.
	if installed, err := checkPath(repoRoot, ".coding-pipeline/"+LoadedManifest, false); err != nil {
		return rep, err
	} else if installed {
		return rep, fmt.Errorf("found .coding-pipeline/loaded.json: finish old runs, stop the watcher and run `coding-pipeline unload` before `simple-factory load`")
	}
	man, hooks, err := preflight(repoRoot, opt.Harness, false)
	if err != nil {
		return rep, err
	}
	for _, rel := range []string{".simple-factory/" + ConfigFile, ".gitignore"} {
		if _, err := checkPath(repoRoot, rel, false); err != nil {
			return rep, err
		}
	}
	if err := checkTree(repoRoot, ".simple-factory/references", assets.References, "references"); err != nil {
		return rep, err
	}
	writes, err := planSkills(repoRoot, man, opt, &rep)
	if err != nil {
		return rep, err
	}
	if man.Hashes == nil {
		man.Hashes = make(map[string]string)
	}
	for _, write := range writes {
		dest := filepath.Join(repoRoot, filepath.FromSlash(write.rel))
		if write.replace {
			if err := os.RemoveAll(dest); err != nil {
				return rep, err
			}
		}
		name := path.Base(write.rel)
		if err := copyTree(assets.Skills, "skills/"+name, dest); err != nil {
			return rep, err
		}
		if write.exists {
			rep.Updated = append(rep.Updated, write.rel)
		} else {
			rep.Created = append(rep.Created, write.rel)
		}
		if write.own {
			man.SkillDirs = append(man.SkillDirs, write.rel)
			man.Hashes[write.rel], err = bundledHash(name)
			if err != nil {
				return rep, err
			}
		}
	}
	for _, h := range hooks {
		if err := h.install(repoRoot, &man, &rep); err != nil {
			return rep, err
		}
	}
	if man.Harness != agentsHarness {
		if err := cursorRule(repoRoot, &man, &rep, false); err != nil {
			return rep, err
		}
	}
	if err := ensureConfig(repoRoot, &rep); err != nil {
		return rep, err
	}
	if err := appendGitignore(repoRoot, &rep); err != nil {
		return rep, err
	}
	if err := copyReferences(repoRoot, &rep); err != nil {
		return rep, err
	}

	man.Version = version.Get()
	man.LoadedAt = time.Now().UTC()
	slices.Sort(man.SkillDirs)
	man.SkillDirs = slices.Compact(man.SkillDirs)
	man.Files = append(man.Files, rep.Created...)
	slices.Sort(man.Files)
	man.Files = slices.Compact(man.Files)
	manifestPath := filepath.Join(repoRoot, ".simple-factory", LoadedManifest)
	data, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return rep, err
	}
	if err := os.WriteFile(manifestPath, append(data, '\n'), 0o644); err != nil {
		return rep, err
	}
	return rep, nil
}

func Unload(repoRoot string) (Report, error) {
	var rep Report
	man, hooks, err := preflight(repoRoot, "", true)
	if err != nil {
		return rep, err
	}
	var remove []string
	for _, rel := range man.SkillDirs {
		if ok, err := checkPath(repoRoot, rel, true); err != nil {
			return rep, err
		} else if !ok {
			continue
		}
		want := man.Hashes[rel]
		if want == "" {
			want, err = bundledHash(path.Base(rel))
			if err != nil {
				return rep, err
			}
		}
		got, err := treeHash(os.DirFS(filepath.Join(repoRoot, filepath.FromSlash(rel))))
		if err != nil {
			return rep, err
		}
		if got != want {
			rep.Skipped = append(rep.Skipped, rel+" (modified skill)")
			continue
		}
		remove = append(remove, rel)
	}
	for _, rel := range remove {
		if err := os.RemoveAll(filepath.Join(repoRoot, filepath.FromSlash(rel))); err != nil {
			return rep, err
		}
		rep.Updated = append(rep.Updated, "removed "+rel)
	}
	for _, h := range hooks {
		if err := h.uninstall(repoRoot, man, &rep); err != nil {
			return rep, err
		}
	}
	if man.Harness != agentsHarness {
		if err := cursorRule(repoRoot, &man, &rep, true); err != nil {
			return rep, err
		}
	}
	return rep, os.Remove(filepath.Join(repoRoot, ".simple-factory", LoadedManifest))
}

func Doctor(repoRoot string, w io.Writer) error {
	var errs []string
	man, err := readManifest(filepath.Join(repoRoot, ".simple-factory", LoadedManifest))
	if os.IsNotExist(err) {
		return fmt.Errorf("not loaded (missing .simple-factory/loaded.json) — run simple-factory load")
	}
	if err != nil {
		return err
	}
	cfg, err := ReadConfig(repoRoot)
	if err != nil {
		return err
	}
	lanes, pipe, std := cfg.Lanes, cfg.Skills, cfg.Standards
	roots := skillRoots(man.Harness)
	for _, pair := range pipe.RoleSkillPairs() {
		if pair.Role == "learn" && !lanes.Learn || pair.Role == "context" && !lanes.Context || pair.Role == "verify" && !lanes.Verify {
			continue
		}
		if !skillExists(repoRoot, pair.Name, roots) {
			errs = append(errs, fmt.Sprintf("skills.%s missing: %s (looked in %s)", pair.Role, pair.Name, strings.Join(roots, " and ")))
		}
	}
	for _, pair := range []struct {
		role, name string
	}{
		{"principles", std.Principles},
		{"testing", std.Testing},
		{"quality_gates", std.QualityGates},
		{"onboarding", std.Onboarding},
	} {
		if pair.role == "onboarding" && !lanes.Learn {
			continue
		}
		if !skillExists(repoRoot, pair.name, roots) {
			errs = append(errs, fmt.Sprintf("standards.%s skill missing: %s (looked in %s)", pair.role, pair.name, strings.Join(roots, " and ")))
		}
	}
	hooks, err := readHooks(repoRoot, man.Harness)
	if err != nil {
		errs = append(errs, err.Error())
	}
	for _, h := range hooks {
		if h.start < 0 {
			errs = append(errs, h.rel+" missing simple-factory markers (re-run simple-factory load)")
		}
	}
	require := func(rel string) {
		if st, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(rel))); err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			errs = append(errs, "missing or invalid "+rel+" (re-run simple-factory load)")
		}
	}
	if man.Harness != agentsHarness {
		require(cursorRuleRel)
	}
	if err := fs.WalkDir(assets.References, "references", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			require(".simple-factory/" + p)
		}
		return err
	}); err != nil {
		return err
	}
	if _, err := exec.LookPath("gh"); err != nil {
		fmt.Fprintln(w, "warning: gh not on PATH — install GitHub CLI for GitHub issues, PRs and watch; local work is available")
	}
	if len(errs) > 0 {
		return fmt.Errorf("doctor failed:\n  - %s", strings.Join(errs, "\n  - "))
	}
	fmt.Fprintln(w, "doctor: ok")
	for _, key := range cfg.Unknown {
		if why, ok := RetiredKeys[key]; ok {
			fmt.Fprintf(w, "warning: config.toml sets %s, which no longer does anything: %s\n", key, why)
			continue
		}
		fmt.Fprintf(w, "warning: config.toml sets %s, which this version does not know (check the spelling)\n", key)
	}
	fmt.Fprintf(w, "check_command: %s\n", cfg.CheckCommand)
	fmt.Fprintf(w, "lanes: verify=%v context=%v learn=%v autonomous=%v worktree=%v\n",
		lanes.Verify, lanes.Context, lanes.Learn, lanes.Autonomous, lanes.Worktree)
	fmt.Fprintf(w, "skills: orchestrator=%s intake=%s learn=%s context=%s plan=%s implement=%s verify=%s review=%s pr=%s\n",
		pipe.Orchestrator, pipe.Intake, pipe.Learn, pipe.Context, pipe.Plan, pipe.Implement, pipe.Verify, pipe.Review, pipe.PR)
	fmt.Fprintf(w, "standards: principles=%s testing=%s quality_gates=%s onboarding=%s\n",
		std.Principles, std.Testing, std.QualityGates, std.Onboarding)
	return nil
}

func ensureConfig(repoRoot string, rep *Report) error {
	dir := filepath.Join(repoRoot, ".simple-factory")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, ConfigFile)
	if _, err := os.Stat(path); err == nil {
		rep.Skipped = append(rep.Skipped, ".simple-factory/config.toml (exists)")
		return nil
	}
	data, err := fs.ReadFile(assets.Templates, "templates/config.toml")
	if err != nil {
		return err
	}
	if cmd, ok := detectCheckCommand(repoRoot); ok {
		data = []byte(strings.Replace(string(data), defaultCheckLine, `check_command = "`+cmd+`"`, 1))
	} else {
		rep.Warnings = append(rep.Warnings, "no justfile, Makefile or package.json with a check target found: set check_command in .simple-factory/config.toml")
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	rep.Created = append(rep.Created, ".simple-factory/config.toml")
	return nil
}

const defaultCheckLine = `check_command = "` + DefaultCheckCommand + `"`

var (
	justCheckRecipe = regexp.MustCompile(`(?m)^@?check(?:[ \t][^:=\n]*)?:(?:[^=]|$)`)
	makeCheckTarget = regexp.MustCompile(`(?m)^check[ \t]*:(?:[^=]|$)`)
)

// detectCheckCommand picks the repo's own task runner so the verify gate runs something that exists.
func detectCheckCommand(repoRoot string) (string, bool) {
	for _, name := range []string{"justfile", "Justfile", ".justfile"} {
		if data, err := os.ReadFile(filepath.Join(repoRoot, name)); err == nil && justCheckRecipe.Match(data) {
			return "just check", true
		}
	}
	for _, name := range []string{"Makefile", "makefile", "GNUmakefile"} {
		if data, err := os.ReadFile(filepath.Join(repoRoot, name)); err == nil && makeCheckTarget.Match(data) {
			return "make check", true
		}
	}
	if data, err := os.ReadFile(filepath.Join(repoRoot, "package.json")); err == nil {
		var pkg struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(data, &pkg) == nil {
			if _, ok := pkg.Scripts["check"]; ok {
				return "npm run check", true
			}
		}
	}
	return "", false
}

func appendGitignore(repoRoot string, rep *Report) error {
	snippet, err := fs.ReadFile(assets.Templates, "templates/gitignore-snippet")
	if err != nil {
		return err
	}
	path := filepath.Join(repoRoot, ".gitignore")
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	present := map[string]bool{}
	for _, line := range strings.Split(string(existing), "\n") {
		present[strings.TrimSpace(line)] = true
	}
	var added []string
	for _, line := range strings.Split(string(snippet), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if present[line] {
			continue
		}
		added = append(added, line)
	}
	if len(added) == 0 {
		rep.Skipped = append(rep.Skipped, ".gitignore (entries present)")
		return nil
	}
	var b strings.Builder
	b.Write(existing)
	if len(existing) > 0 && !strings.HasSuffix(string(existing), "\n") {
		b.WriteString("\n")
	}
	b.WriteString("\n# simple-factory\n")
	for _, line := range added {
		b.WriteString(line + "\n")
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return err
	}
	rep.Updated = append(rep.Updated, ".gitignore")
	return nil
}

func copyReferences(repoRoot string, rep *Report) error {
	destRefs := filepath.Join(repoRoot, ".simple-factory", "references")
	if err := copyTree(assets.References, "references", destRefs); err != nil {
		return err
	}
	rep.Updated = append(rep.Updated, ".simple-factory/references")
	return nil
}

func copyTree(efs fs.FS, root, dest string) error {
	cleanRoot := path.Clean(root)
	return fs.WalkDir(efs, cleanRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == cleanRoot {
			return os.MkdirAll(dest, 0o755)
		}
		rel := strings.TrimPrefix(p, cleanRoot+"/")
		out := filepath.Join(dest, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		data, err := fs.ReadFile(efs, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, data, 0o644)
	})
}

func readManifest(path string) (Manifest, error) {
	var m Manifest
	data, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	return m, m.validate()
}
