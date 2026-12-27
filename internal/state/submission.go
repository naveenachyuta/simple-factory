package state

import (
	"fmt"
	"os"
	"path/filepath"
)

// submissionTree runs after verifyGate, which already compared the recorded tree with the
// checkout. Pin that verified tree rather than taking a second, possibly different snapshot.
func (r *Run) submissionTree() (string, error) {
	if !r.Meta.VerifyRequired || r.hasBody(VerifyWaiverFile) {
		return r.snapshotSubmission()
	}
	tree := r.field(VerifyGatesFile, "tree")
	if tree == "" {
		return "", fmt.Errorf("missing tree in %s: run `simple-factory check` again", VerifyGatesFile)
	}
	return tree, nil
}

// Waiving or disabling verification does not waive approval of the actual code.
func (r *Run) snapshotSubmission() (string, error) {
	tree, err := r.CodeTree()
	if err != nil {
		// The state machine also runs in standalone directories without a Git checkout.
		// Never ignore a snapshot error in a real repository or linked worktree.
		if _, statErr := os.Lstat(filepath.Join(r.Root, ".git")); os.IsNotExist(statErr) && r.Meta.WorktreePath == "" {
			return "", nil
		}
		return "", fmt.Errorf("cannot record the code for `simple-factory submit code`: %w", err)
	}
	return tree, nil
}

// ValidateSubmittedTree checks the code gate's snapshot, not verify-gates.md: running check
// again must not transfer an approval to new code. Older runs have no snapshot.
func (r *Run) ValidateSubmittedTree() error {
	if r.Meta.SubmittedTree == "" {
		return nil
	}
	tree, err := r.CodeTree()
	if err != nil {
		return fmt.Errorf("cannot compare the checkout with the submitted code: %w", err)
	}
	if tree == r.Meta.SubmittedTree {
		return nil
	}
	next := "restore the submitted code or start a new run"
	switch r.Meta.Status {
	case CodeDraft:
		next = "run `simple-factory revise code` and submit the corrected code"
	case ReviewDraft:
		next = "run `simple-factory revise review` and submit the corrected code"
	}
	return fmt.Errorf("the code changed after `simple-factory submit code`; %s", next)
}
