package load

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/naveenachyuta/simple-factory/assets"
)

const cursorRuleRel = ".cursor/rules/simple-factory.mdc"

type hook struct {
	rel, text, block string
	start, end       int
	exists           bool
}

// If both names designate the same file, only the authoritative AGENTS
// block belongs there. This also handles a link to a not-yet-created sibling.
func sharedInstructions(root string) (bool, error) {
	a := filepath.Join(root, "AGENTS.md")
	c := filepath.Join(root, "CLAUDE.md")
	ai, ae := os.Stat(a)
	ci, ce := os.Stat(c)
	if ae == nil && ce == nil && os.SameFile(ai, ci) {
		// Both names can also be symlinks to a third file in this repo.
		base, err := filepath.EvalSymlinks(root)
		if err != nil {
			return false, err
		}
		target, err := filepath.EvalSymlinks(a)
		if err != nil {
			return false, err
		}
		rel, err := filepath.Rel(base, target)
		if err != nil || !filepath.IsLocal(rel) || !ai.Mode().IsRegular() {
			return false, fmt.Errorf("AGENTS.md and CLAUDE.md: link to a regular file inside the repository")
		}
		return true, nil
	}
	if os.IsNotExist(ae) && os.IsNotExist(ce) {
		for link, target := range map[string]string{a: c, c: a} {
			to, err := os.Readlink(link)
			if err != nil {
				continue
			}
			to = strings.TrimPrefix(to, "."+string(filepath.Separator))
			if _, err := os.Lstat(target); os.IsNotExist(err) && (to == target || to == filepath.Base(target)) {
				return true, nil
			}
		}
	}
	return false, nil
}

// Inspect both files before changing either one, even on unload.
func readHooks(root, harness string) ([]hook, error) {
	var hooks []hook
	shared := false
	if harness != agentsHarness {
		var err error
		shared, err = sharedInstructions(root)
		if err != nil {
			return nil, err
		}
	}
	for _, name := range []string{"agents", "claude"} {
		if name == "claude" && (shared || harness == agentsHarness) {
			continue
		}
		h := hook{rel: strings.ToUpper(name) + ".md"}
		if !shared {
			if _, err := checkPath(root, h.rel, false); err != nil {
				return nil, err
			}
		}
		snippet, err := fs.ReadFile(assets.Templates, "templates/"+name+"-snippet.md")
		if err != nil {
			return nil, err
		}
		h.block = AgentsStartMark + "\n" + strings.TrimSpace(string(snippet)) + "\n" + AgentsEndMark
		data, err := os.ReadFile(filepath.Join(root, h.rel))
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		h.exists = err == nil
		h.text = string(data)
		h.start = strings.Index(h.text, AgentsStartMark)
		h.end = strings.Index(h.text, AgentsEndMark)
		if h.start >= 0 || h.end >= 0 {
			if h.start < 0 || h.end < h.start || strings.Count(h.text, AgentsStartMark) != 1 || strings.Count(h.text, AgentsEndMark) != 1 {
				return nil, fmt.Errorf("%s: fix simple-factory markers (expected one start followed by one end) before continuing", h.rel)
			}
			h.end += len(AgentsEndMark)
		}
		hooks = append(hooks, h)
	}
	return hooks, nil
}

func (h hook) install(root string, man *Manifest, rep *Report) error {
	text := h.text
	if !h.exists {
		text = "# " + h.rel + "\n\n" + h.block + "\n"
		rep.Created = append(rep.Created, h.rel)
	} else if h.start >= 0 {
		text = text[:h.start] + h.block + text[h.end:]
		rep.Updated = append(rep.Updated, h.rel+" (simple-factory block)")
	} else {
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text += "\n" + h.block + "\n"
		rep.Updated = append(rep.Updated, h.rel+" (appended simple-factory block)")
	}
	man.Hashes[h.rel] = contentHash([]byte(h.block))
	if text == h.text {
		return nil
	}
	// Write in place to keep hard links intact.
	return os.WriteFile(filepath.Join(root, h.rel), []byte(text), 0o644)
}

func (h hook) uninstall(root string, man Manifest, rep *Report) error {
	if h.start < 0 {
		return nil
	}
	if !man.unchanged(h.rel, []byte(h.text[h.start:h.end]), []byte(h.block)) {
		rep.Skipped = append(rep.Skipped, h.rel+" (modified block)")
		return nil
	}
	rest := strings.TrimPrefix(h.text[h.end:], "\n")
	return os.WriteFile(filepath.Join(root, h.rel), []byte(h.text[:h.start]+rest), 0o644)
}

func cursorRule(root string, man *Manifest, rep *Report, remove bool) error {
	data, err := fs.ReadFile(assets.Templates, "templates/cursor-rule-simple-factory.mdc")
	if err != nil {
		return err
	}
	dest := filepath.Join(root, filepath.FromSlash(cursorRuleRel))
	existing, err := os.ReadFile(dest)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		if !slices.Contains(man.Files, cursorRuleRel) || !man.unchanged(cursorRuleRel, existing, data) {
			rep.Skipped = append(rep.Skipped, cursorRuleRel+" (preexisting or modified)")
			return nil
		}
		if remove {
			rep.Updated = append(rep.Updated, "removed "+cursorRuleRel)
			return os.Remove(dest)
		}
		rep.Updated = append(rep.Updated, cursorRuleRel)
	} else if remove {
		return nil
	} else {
		rep.Created = append(rep.Created, cursorRuleRel)
	}
	man.Hashes[cursorRuleRel] = contentHash(data)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dest, data, 0o644)
}
