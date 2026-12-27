package state

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Revise reopens implementation without reopening the problem or plan. Only the matching
// draft may be sent back: a rejection stops the run, and published work stays closed.
func (r *Run) Revise(gate string) error {
	if gate != "code" && gate != "review" {
		return fmt.Errorf("unknown revise gate %q: use code or review", gate)
	}
	if want := approveTransitions[gate].from; r.Meta.Status != want {
		r.bumpIllegal()
		return fmt.Errorf("illegal revise %s: status is %s, want %s", gate, r.Meta.Status, want)
	}

	dir, err := os.OpenRoot(r.Dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	files := []string{
		"standards-check.md", "review.md", "approvals/code.json", "approvals/review.json",
		VerifyGatesFile, VerifyAcceptanceFile, VerifyReproAfterFile, VerifyDemoFile,
		VerifyFallbackFile, VerifyWaiverFile,
	}
	// The original repro and before recordings still describe the starting point. A demo
	// combines before and after, so keep the whole document for reference in the archive.
	evidence, err := fs.ReadDir(dir.FS(), "evidence")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read evidence before revising: %w", err)
	}
	for _, entry := range evidence {
		name := entry.Name()
		if !strings.HasPrefix(name, "before.") && name != "pw-before" {
			files = append(files, filepath.Join("evidence", name))
		}
	}

	archive := filepath.Join("revisions", time.Now().UTC().Format("20060102T150405.000000000Z")+"-"+gate)
	if err := dir.MkdirAll("revisions", 0o755); err != nil {
		return err
	}
	if err := dir.Mkdir(archive, 0o755); err != nil {
		return err
	}
	// Move rather than delete (recordings may be large). On a failed move or meta save,
	// put the draft back so it can be revised again without losing any of its artifacts.
	var moved []string
	rollback := func(cause error) error {
		for _, name := range moved {
			if err := dir.Rename(filepath.Join(archive, name), name); err != nil {
				cause = errors.Join(cause, fmt.Errorf("restore %s from %s: %w", name, archive, err))
			}
		}
		return cause
	}
	for _, name := range files {
		dst := filepath.Join(archive, name)
		if err := dir.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return rollback(err)
		}
		if err := dir.Rename(name, dst); errors.Is(err, fs.ErrNotExist) {
			continue // unused lanes have no artifacts
		} else if err != nil {
			return rollback(fmt.Errorf("archive %s before revising: %w", name, err))
		}
		moved = append(moved, name)
	}

	prev := r.Meta
	r.Meta.Status = PlanApproved
	r.Meta.SubmittedTree = ""
	if err := r.Save(); err != nil {
		r.Meta = prev
		return rollback(err)
	}
	return nil
}
