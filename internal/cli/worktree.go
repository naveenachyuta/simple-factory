package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/naveenachyuta/simple-factory/internal/load"
	"github.com/naveenachyuta/simple-factory/internal/repoutil"
	"github.com/naveenachyuta/simple-factory/internal/state"
	"github.com/naveenachyuta/simple-factory/internal/worktree"
	"github.com/spf13/cobra"
)

func newWorktreeCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "worktree [slug]",
		Short:             "Ensure a git worktree for ship implement/verify/PR (lanes.worktree)",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: slugCompletion,
		RunE: func(cmd *cobra.Command, args []string) error {
			slug := ""
			if len(args) == 1 {
				slug = args[0]
			}
			run, err := resolveRun(slug)
			if err != nil {
				return err
			}
			primary := worktree.PrimaryRoot(run.Root)
			cfg, err := load.ReadConfig(primary)
			if err != nil {
				return err
			}
			if !cfg.Lanes.Worktree {
				fmt.Fprintln(cmd.OutOrStdout(), "worktree: skipped (lanes.worktree = false)")
				return nil
			}
			switch run.Meta.Status {
			case state.PlanApproved, state.CodeDraft, state.CodeApproved, state.ReviewDraft, state.ReviewApproved:
				// ok
			default:
				return fmt.Errorf("worktree: status is %s; want plan_approved or later (before pr_opened)", run.Meta.Status)
			}
			path, branch, created, err := ensureWorktree(primary, run)
			if err != nil {
				return err
			}
			run.Meta.WorktreePath = path
			run.Meta.Branch = branch
			if err := run.Save(); err != nil {
				return err
			}
			action := "reused"
			if created {
				action = "created"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "worktree: %s\npath: %s\nbranch: %s\nnext: implement and verify inside this worktree\n",
				action, path, branch)
			return nil
		},
	}
}

// ensureWorktree returns the worktree and branch of a run, making them when they do not exist yet.
func ensureWorktree(primary string, run *state.Run) (path, branch string, created bool, err error) {
	user := resolvePRUser(primary)
	branch = run.Meta.Branch
	if branch == "" {
		branch = prBranchName(user, run.Slug)
	}
	path = run.Meta.WorktreePath
	if path == "" {
		path = worktree.PathFor(primary, run.Slug)
	}
	if st, e := os.Stat(path); e == nil && st.IsDir() {
		if err := worktree.Validate(primary, path, branch); err != nil {
			return "", "", false, err
		}
		if err := worktree.Link(primary, path); err != nil {
			return "", "", false, err
		}
		return path, branch, false, nil
	}

	base := strings.TrimSpace(run.Meta.BaseRef)
	if base == "" {
		out, e := repoutil.GitOutput(primary, "rev-parse", "HEAD")
		if e != nil {
			return "", "", false, e
		}
		base = strings.TrimSpace(out)
	}
	if err := worktree.Add(primary, path, branch, base); err != nil {
		return "", "", false, err
	}
	return path, branch, true, nil
}

func validateShipBranch(run *state.Run, branch, head string) error {
	current, err := repoutil.GitOutput(run.WorkDir(), "rev-parse", "--verify", "HEAD")
	if err != nil || strings.TrimSpace(current) != head {
		return fmt.Errorf("HEAD changed while validating publication; inspect the checkout before retrying")
	}
	if branch == run.Meta.BaseBranch {
		return fmt.Errorf("cannot publish to the base branch %s: start from a separate base", branch)
	}
	if run.Meta.PublishPending && run.Meta.PublishedSHA != head {
		return fmt.Errorf("a previous publication used commit %s; restore it before retrying", run.Meta.PublishedSHA)
	}
	if run.Meta.WorktreePath != "" {
		if err := worktree.Validate(worktree.PrimaryRoot(run.Root), run.Meta.WorktreePath, branch); err != nil {
			return err
		}
	}
	return worktree.CheckBranch(run.WorkDir(), branch, head)
}

// removeRunWorktree deletes the worktree and local branch a run made, once its PR is merged.
// Anything left uncommitted in the worktree makes git refuse, and that is reported rather than
// forced away.
func removeRunWorktree(primary, slug string) error {
	run, err := state.LoadRun(primary, slug)
	if err != nil {
		return err
	}
	path, branch, sha := run.Meta.WorktreePath, run.Meta.Branch, run.Meta.PublishedSHA
	if path == "" {
		return nil // No managed worktree or local branch when the lane is off.
	}
	if sha == "" || branch == "" {
		return fmt.Errorf("no published commit or branch recorded for %s; inspect the worktree manually", slug)
	}
	if _, err := os.Stat(path); err == nil {
		if err := worktree.Validate(primary, path, branch); err != nil {
			return err
		}
	} else if os.IsNotExist(err) {
		if _, err := repoutil.GitOutput(primary, "rev-parse", "--verify", "refs/heads/"+branch); err == nil {
			return fmt.Errorf("worktree %s no longer exists; inspect branch %s manually", path, branch)
		}
		return nil
	} else {
		return err
	}
	if err := worktree.CheckBranch(primary, branch, sha); err != nil {
		return err
	}
	if err := worktree.Remove(primary, path, false); err != nil {
		return err
	}
	// Compare-and-delete: even a commit arriving during cleanup is preserved.
	if out, err := repoutil.GitCombined(primary, "update-ref", "-d", "refs/heads/"+branch, sha); err != nil {
		return fmt.Errorf("preserving %s: %s", branch, strings.TrimSpace(out))
	}
	return nil
}
