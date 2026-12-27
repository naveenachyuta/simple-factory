package eval

import (
	"github.com/naveenachyuta/simple-factory/internal/state"
	"github.com/naveenachyuta/simple-factory/internal/worktree"
)

// ensureEvalWorktree creates the run's worktree the way `simple-factory worktree` does and
// records Meta.WorktreePath. Edits and check_command should target the returned path.
func ensureEvalWorktree(run *state.Run) (string, error) {
	primary := run.Root
	path := worktree.PathFor(primary, run.Slug)
	base := "HEAD"
	if run.Meta.BaseRef != "" {
		base = run.Meta.BaseRef
	}
	if err := worktree.Add(primary, path, "simple-factory/"+run.Slug, base); err != nil {
		return "", err
	}
	run.Meta.WorktreePath = path
	if err := run.Save(); err != nil {
		return "", err
	}
	return path, nil
}
