package repoutil

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// WorkTreeHash returns the git tree id of what the checkout holding dir would commit right now:
// tracked and untracked files with their current content, without ignored files and without the
// excluded paths (relative to the top of the checkout). Committing does not change it; editing,
// adding or deleting any other file does. The real index is left untouched.
func WorkTreeHash(dir string, exclude ...string) (string, error) {
	tmp, err := os.MkdirTemp("", "simple-factory-index-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	index := filepath.Join(tmp, "index")

	// Start from a copy of the real index so git can reuse what it already knows about unchanged
	// files instead of reading every one again.
	real, err := GitOutput(dir, "rev-parse", "--git-path", "index")
	if err != nil {
		return "", fmt.Errorf("find the git index: %w", err)
	}
	real = strings.TrimSpace(real)
	if !filepath.IsAbs(real) {
		real = filepath.Join(dir, real)
	}
	if info, err := os.Stat(real); err == nil {
		data, err := os.ReadFile(real)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(index, data, 0o600); err != nil {
			return "", err
		}
		// Keep the real index's mtime so git's racy-git check still catches same-second,
		// same-size edits made right after the real index was written.
		if err := os.Chtimes(index, info.ModTime(), info.ModTime()); err != nil {
			_ = os.Remove(index)
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}

	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := git("add", "--all", "--", ":(top)"); err != nil {
		return "", err
	}
	// Removed afterwards rather than excluded from the add: git refuses an exclude that names an
	// ignored path.
	for _, path := range exclude {
		if _, err := git("rm", "-r", "-q", "--cached", "--ignore-unmatch", "--", ":(top)"+path); err != nil {
			return "", err
		}
	}
	return git("write-tree")
}

// DirtyPaths lists paths with uncommitted or untracked changes in the checkout holding dir,
// leaving out paths equal to or inside any excluded prefix (relative to the top of the checkout).
func DirtyPaths(dir string, exclude ...string) ([]string, error) {
	out, err := GitOutput(dir, "status", "--porcelain", "-z", "-uall")
	if err != nil {
		return nil, fmt.Errorf("git status: %w", err)
	}
	if out == "" {
		return nil, nil
	}
	norm := make([]string, 0, len(exclude))
	for _, ex := range exclude {
		ex = strings.Trim(filepath.ToSlash(ex), "/")
		if ex != "" {
			norm = append(norm, ex)
		}
	}
	excluded := func(p string) bool {
		p = strings.Trim(filepath.ToSlash(p), "/")
		for _, ex := range norm {
			if p == ex || strings.HasPrefix(p, ex+"/") {
				return true
			}
		}
		return false
	}

	var dirty []string
	records := strings.Split(out, "\x00")
	for i := 0; i < len(records); i++ {
		rec := records[i]
		if len(rec) < 4 {
			continue
		}
		x, y := rec[0], rec[1]
		path := rec[3:]
		if !excluded(path) {
			dirty = append(dirty, path)
		}
		// Renames and copies carry a second NUL-terminated entry with the original path.
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			i++
		}
	}
	return dirty, nil
}
