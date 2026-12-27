package load

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/naveenachyuta/simple-factory/assets"
)

const agentsHarness = "agents"

func skillRoots(harness string) []string {
	if harness == agentsHarness {
		return []string{".agents/skills"}
	}
	return []string{".cursor/skills", ".claude/skills"}
}

// Never use a basename alone as proof of ownership. Older manifests also
// listed created skill directories under files.
func (m Manifest) validate() error {
	if m.Harness != "" && m.Harness != agentsHarness {
		return fmt.Errorf("%s: unknown harness %q", LoadedManifest, m.Harness)
	}
	validSkill := func(rel string) bool {
		name := path.Base(rel)
		if !slices.Contains(managedPipelineSkills, name) && !slices.Contains(standardsSkills, name) {
			return false
		}
		for _, root := range skillRoots(m.Harness) {
			if rel == root+"/"+name {
				return true
			}
		}
		return false
	}
	for _, rel := range m.SkillDirs {
		if !validSkill(rel) {
			return fmt.Errorf("%s: invalid skill directory %q", LoadedManifest, rel)
		}
	}
	for _, rel := range m.Files {
		if rel == "AGENTS.md" || rel == ".simple-factory/config.toml" || validSkill(rel) {
			continue
		}
		if m.Harness == "" && (rel == "CLAUDE.md" || rel == cursorRuleRel) {
			continue
		}
		return fmt.Errorf("%s: invalid file %q", LoadedManifest, rel)
	}
	for rel := range m.Hashes {
		if rel == "AGENTS.md" || m.Harness == "" && (rel == "CLAUDE.md" || rel == cursorRuleRel) {
			continue
		}
		if !slices.Contains(m.SkillDirs, rel) {
			return fmt.Errorf("%s: unexpected hash for %q", LoadedManifest, rel)
		}
	}
	return nil
}

// checkPath checks every component before writes or removals. Lstat catches
// dangling links too; a link in a parent must not redirect a managed path.
func checkPath(root, rel string, directory bool) (bool, error) {
	if parent := path.Dir(rel); parent != "." {
		if ok, err := checkPath(root, parent, true); err != nil || !ok {
			return false, err
		}
	}
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if directory && !info.IsDir() || !directory && !info.Mode().IsRegular() {
		return false, fmt.Errorf("conflict at %s: move the existing file, directory or symlink before continuing", rel)
	}
	return true, nil
}

func checkTree(root, rel string, source fs.FS, base string) error {
	return fs.WalkDir(source, base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		_, err = checkPath(root, rel+p[len(base):], d.IsDir())
		return err
	})
}

// Hash the shipped tree, not a snapshot of the user's directory. An overlay
// upgrade must not accidentally make extra files eligible for deletion.
func treeHash(tree fs.FS) (string, error) {
	h := sha256.New()
	err := fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%q:%d\n", p, d.Type())
		if !d.Type().IsRegular() {
			return nil
		}
		file, err := tree.Open(p)
		if err != nil {
			return err
		}
		defer file.Close()
		sum := sha256.New()
		if _, err := io.Copy(sum, file); err != nil {
			return err
		}
		fmt.Fprintf(h, "%x\n", sum.Sum(nil))
		return nil
	})
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

func bundledHash(name string) (string, error) {
	tree, err := fs.Sub(assets.Skills, "skills/"+name)
	if err != nil {
		return "", err
	}
	return treeHash(tree)
}

func contentHash(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// Legacy manifests have no hashes: only remove content matching the bundle.
func (m Manifest) unchanged(rel string, data, bundled []byte) bool {
	want := m.Hashes[rel]
	if want == "" {
		want = contentHash(bundled)
	}
	return contentHash(data) == want
}
