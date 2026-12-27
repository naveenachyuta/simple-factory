// Package worktree makes and removes the git worktree a run ships from. The CLI and the eval
// suite both use it, so a scored run is laid out exactly like a real one.
package worktree

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
)

// pipelineDir is the folder that holds config and runs. Each worktree links to the primary
// checkout's copy, so the CLI finds the same runs from either place.
const pipelineDir = ".simple-factory"

// sharedPipelineSubdirs are the gitignored folders under .simple-factory/ that must be shared
// with the primary checkout when .simple-factory/ itself is a real directory in the worktree
// (because config.toml or loaded.json is tracked in git).
var sharedPipelineSubdirs = []string{"conversations", "references"}

// PathFor is where the worktree of a run goes: beside the primary checkout, because git refuses
// a worktree nested inside the main tree.
func PathFor(primary, slug string) string {
	safe := SafeSegment(slug)
	if safe == "" {
		safe = "run"
	}
	return filepath.Join(filepath.Dir(primary), filepath.Base(primary)+"-simple-factory-"+safe)
}

// Validate checks the actual Git registration before reusing or removing an
// existing directory. A sibling with a matching name is not proof of ownership.
func Validate(primary, path, branch string) error {
	root, err := repoutil.GitRoot(path)
	if err != nil {
		return fmt.Errorf("expected git worktree at %s: %w", path, err)
	}
	same := func(a, b string) bool {
		x, err1 := os.Stat(a)
		y, err2 := os.Stat(b)
		return err1 == nil && err2 == nil && os.SameFile(x, y)
	}
	if !same(root, path) || same(primary, path) || !same(PrimaryRoot(root), primary) {
		return fmt.Errorf("%s is not a linked worktree of %s; check `git worktree list`", path, primary)
	}
	current, err := repoutil.GitOutput(path, "branch", "--show-current")
	if err != nil || strings.TrimSpace(current) != branch || branch == "" {
		return fmt.Errorf("worktree %s is not on %s; restore the run's branch first", path, branch)
	}
	return nil
}

// CheckBranch never switches the checkout: an existing ship branch with
// different content must be reconciled explicitly, not reset or pushed.
func CheckBranch(dir, branch, head string) error {
	tip, err := repoutil.GitOutput(dir, "for-each-ref", "--format=%(objectname)", "refs/heads/"+branch)
	if err != nil {
		return fmt.Errorf("inspect local branch %s: %w", branch, err)
	}
	if tip != "" && strings.TrimSpace(tip) != head {
		return fmt.Errorf("local branch %s differs from the reviewed commit; preserve it and reconcile the branch before publishing", branch)
	}
	return nil
}

// Add creates the worktree at path on a new branch cut from base. When the branch already exists
// (a run that is being resumed) the worktree is attached to it instead. It then links the
// pipeline folder into the worktree.
func Add(primary, path, branch, base string) error {
	if out, err := repoutil.GitCombined(primary, "worktree", "add", "-b", branch, path, base); err != nil {
		if out2, err2 := repoutil.GitCombined(primary, "worktree", "add", path, branch); err2 != nil {
			return fmt.Errorf("git worktree add failed: %s (%v); retry: %s (%v)",
				strings.TrimSpace(out), err, strings.TrimSpace(out2), err2)
		}
	}
	return Link(primary, path)
}

// Link shares the primary checkout's pipeline state with worktree. When <worktree>/.simple-factory
// does not exist, it symlinks the whole directory. When git already created it as a real directory
// (because config.toml or loaded.json is tracked), it symlinks conversations/ and references/
// inside it instead.
func Link(primary, worktree string) error {
	link := filepath.Join(worktree, pipelineDir)
	st, err := os.Lstat(link)
	if os.IsNotExist(err) {
		return symlinkRelative(worktree, link, filepath.Join(primary, pipelineDir))
	}
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return nil
	}
	for _, sub := range sharedPipelineSubdirs {
		subLink := filepath.Join(link, sub)
		if _, err := os.Lstat(subLink); err == nil {
			continue
		}
		target := filepath.Join(primary, pipelineDir, sub)
		if err := symlinkRelative(link, subLink, target); err != nil {
			return err
		}
	}
	return nil
}

func symlinkRelative(linkDir, linkPath, target string) error {
	rel, err := filepath.Rel(linkDir, target)
	if err != nil {
		rel = target
	}
	return os.Symlink(rel, linkPath)
}

// PrimaryRoot returns the main checkout when root is a pipeline worktree, and root otherwise.
func PrimaryRoot(root string) string {
	clean := filepath.Clean(root)
	// Ask git first: works even when .simple-factory is a real directory because config.toml is tracked.
	if out, err := repoutil.GitOutput(clean, "rev-parse", "--git-common-dir"); err == nil {
		common := strings.TrimSpace(out)
		if common != "" {
			if !filepath.IsAbs(common) {
				common = filepath.Join(clean, common)
			}
			if resolved, err := filepath.EvalSymlinks(common); err == nil {
				common = resolved
			}
			common = filepath.Clean(common)
			if filepath.Base(common) == ".git" {
				return filepath.Dir(common)
			}
		}
	}
	// Fallback when git is unavailable (for example, synthetic temp dirs in tests).
	link := filepath.Join(clean, pipelineDir)
	if st, err := os.Lstat(link); err == nil && st.Mode()&os.ModeSymlink != 0 {
		if target, err := filepath.EvalSymlinks(link); err == nil {
			return filepath.Dir(target)
		}
	}
	convLink := filepath.Join(link, "conversations")
	if st, err := os.Lstat(convLink); err == nil && st.Mode()&os.ModeSymlink != 0 {
		if target, err := filepath.EvalSymlinks(convLink); err == nil {
			return filepath.Dir(filepath.Dir(target))
		}
	}
	return clean
}

// Remove deletes the worktree at path. It first takes away the pipeline symlinks Add made, which
// git would otherwise count as uncommitted files. Without force, anything else left uncommitted
// makes git refuse, and that refusal is returned rather than forced away. A path that is the
// primary checkout, or that no longer exists, is left alone.
func Remove(primary, path string, force bool) error {
	if path == "" || filepath.Clean(path) == filepath.Clean(primary) {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	unlinked, err := unlinkPipeline(path)
	if err != nil {
		return err
	}
	args := []string{"worktree", "remove", path}
	if force {
		args = []string{"worktree", "remove", "--force", path}
	}
	if out, err := repoutil.GitCombined(primary, args...); err != nil {
		if unlinked {
			// The worktree stays, so it must keep finding its run.
			_ = Link(primary, path)
		}
		return fmt.Errorf("git worktree remove %s: %s", path, strings.TrimSpace(out))
	}
	return nil
}

func unlinkPipeline(worktree string) (bool, error) {
	link := filepath.Join(worktree, pipelineDir)
	st, err := os.Lstat(link)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return true, os.Remove(link)
	}
	if !st.IsDir() {
		return false, nil
	}
	unlinked := false
	for _, sub := range sharedPipelineSubdirs {
		subLink := filepath.Join(link, sub)
		if sst, err := os.Lstat(subLink); err == nil && sst.Mode()&os.ModeSymlink != 0 {
			if err := os.Remove(subLink); err != nil {
				return unlinked, err
			}
			unlinked = true
		}
	}
	return unlinked, nil
}

// SafeSegment turns s into one segment of a branch name or folder name: lower-case letters,
// digits, dash, underscore and dot, with everything else collapsed into single dashes.
func SafeSegment(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.'
		if ok {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-.")
}
