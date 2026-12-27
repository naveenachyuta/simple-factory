package cli

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/naveenachyuta/simple-factory/internal/load"
	"github.com/naveenachyuta/simple-factory/internal/repoutil"
	"github.com/naveenachyuta/simple-factory/internal/state"
	"github.com/spf13/cobra"
)

func newStartCmd() *cobra.Command {
	var autonomous bool
	cmd := &cobra.Command{
		Use:   "start <github-issue-url|slack-url|text>",
		Short: "Fetch source and create a new pipeline run",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			raw := strings.Join(args, " ")
			root, err := repoRoot()
			if err != nil {
				return err
			}
			run, err := startRun(root, raw, autonomous)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "started %s\nstatus: %s\nautonomous: %v\nnext: %s\n",
				run.Slug, run.Meta.Status, run.Meta.Autonomous, run.NextAction())
			return nil
		},
	}
	cmd.Flags().BoolVar(&autonomous, "autonomous", false, "skip human gates; agent self-approves with --agent-judgment")
	return cmd
}

func newStatusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "status [slug]",
		Short:             "Show run status and next action",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: slugCompletion,
		RunE:              printStatus,
	}
	return cmd
}

func newResumeCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "resume [slug]",
		Short:             "Same as status — print what to do next",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: slugCompletion,
		RunE:              printStatus,
	}
}

func printStatus(cmd *cobra.Command, args []string) error {
	slug := ""
	if len(args) == 1 {
		slug = args[0]
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	run, err := state.ResolveRun(root, slug, true)
	if err != nil {
		return err
	}
	source := run.Meta.SourceURL
	if source == "" {
		source = "local source.json"
	}
	fmt.Fprintf(cmd.OutOrStdout(), "slug: %s\nstatus: %s\nautonomous: %v\nsource: %s\n",
		run.Slug, run.Meta.Status, run.Meta.Autonomous, source)
	if run.Meta.BaseBranch != "" {
		fmt.Fprintf(cmd.OutOrStdout(), "base: %s (%s)\n", run.Meta.BaseBranch, run.Meta.BaseRef)
	}
	if run.Meta.Branch != "" {
		fmt.Fprintf(cmd.OutOrStdout(), "branch: %s\n", run.Meta.Branch)
	}
	if run.Meta.WorktreePath != "" {
		fmt.Fprintf(cmd.OutOrStdout(), "worktree: %s\n", run.Meta.WorktreePath)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "next: %s\n", run.NextAction())
	return nil
}

func newSubmitCmd() *cobra.Command {
	var waiveVerify string
	cmd := &cobra.Command{
		Use:   "submit <problem|plan|code|review> [slug]",
		Short: "Mark a lane artifact ready for the user gate",
		Args:  cobra.RangeArgs(1, 2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return gateCompletion(cmd, args, toComplete)
			}
			return slugCompletion(cmd, args, toComplete)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			gate := args[0]
			slug := ""
			if len(args) == 2 {
				slug = args[1]
			}
			run, err := resolveRun(slug)
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("waive-verify") {
				if gate != "code" {
					return fmt.Errorf("--waive-verify only applies to the code gate")
				}
				if err := run.SubmitCodeWithWaiver(waiveVerify); err != nil {
					return err
				}
			} else if err := run.Submit(gate); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "submitted %s → %s\n", gate, run.Meta.Status)
			if gate == "code" && run.Meta.VerifyRequired {
				fmt.Fprintln(cmd.OutOrStdout(), "verify:")
				for _, line := range run.VerifyReport() {
					fmt.Fprintln(cmd.OutOrStdout(), "  "+line)
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "next: %s\n", run.NextAction())
			return nil
		},
	}
	cmd.Flags().StringVar(&waiveVerify, "waive-verify", "", "ship the code gate without full verification; give the reason (the user must have agreed)")
	return cmd
}

func newApproveCmd() *cobra.Command {
	var userSaidYes, agentJudgment, fast bool
	cmd := &cobra.Command{
		Use:   "approve <problem|plan|code|review> [slug]",
		Short: "Advance a gate after user approval or (autonomous) agent judgment",
		Long: `Pass exactly one of:
  --user-said-yes     human approved in chat (default interactive mode)
  --agent-judgment    agent self-approved (only if the run is autonomous)

Add --fast to "approve problem --user-said-yes" when the user chose the fast lane for a simple
change: repro, context, plan and review are skipped. Tests, gates, acceptance, the code gate and
the draft PR still happen. Never on autonomous runs.`,
		Args: cobra.RangeArgs(1, 2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return gateCompletion(cmd, args, toComplete)
			}
			return slugCompletion(cmd, args, toComplete)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			gate := args[0]
			slug := ""
			if len(args) == 2 {
				slug = args[1]
			}
			run, err := resolveRun(slug)
			if err != nil {
				return err
			}
			if userSaidYes && agentJudgment {
				return fmt.Errorf("pass only one of --user-said-yes or --agent-judgment")
			}
			var mode state.ApprovalMode
			switch {
			case userSaidYes:
				mode = state.ApprovalUser
			case agentJudgment:
				mode = state.ApprovalAgent
			default:
				return fmt.Errorf("approve requires --user-said-yes or --agent-judgment")
			}
			if fast && gate != "problem" {
				return fmt.Errorf("--fast only applies to the problem gate")
			}
			if fast {
				err = run.ApproveProblemFast(mode)
			} else {
				err = run.Approve(gate, mode)
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "approved %s → %s (mode=%s)\nnext: %s\n",
				gate, run.Meta.Status, mode, run.NextAction())
			return nil
		},
	}
	cmd.Flags().BoolVar(&userSaidYes, "user-said-yes", false, "human explicitly approved in chat")
	cmd.Flags().BoolVar(&agentJudgment, "agent-judgment", false, "agent self-approved (autonomous runs only)")
	cmd.Flags().BoolVar(&fast, "fast", false, "fast lane for a simple change: skip repro, context, plan and review (user's choice, problem gate only)")
	return cmd
}

func newRejectCmd() *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:   "reject <gate> [slug]",
		Short: "Stop the run at a gate",
		Args:  cobra.RangeArgs(1, 2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return gateCompletion(cmd, args, toComplete)
			}
			return slugCompletion(cmd, args, toComplete)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			gate := args[0]
			slug := ""
			if len(args) == 2 {
				slug = args[1]
			}
			run, err := resolveRun(slug)
			if err != nil {
				return err
			}
			if err := run.Reject(gate, reason); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "rejected (%s): %s\n", gate, reason)
			return nil
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "stopped by user", "why the run was rejected")
	return cmd
}

func newCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "check [slug]",
		Short:             "Run the repo check_command (set by load from the repo's task runner)",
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
			work := run.WorkDir()
			cfg, err := load.ReadConfig(run.Root)
			if err != nil {
				return err
			}
			cmdStr := cfg.CheckCommand
			fmt.Fprintf(cmd.OutOrStdout(), "running: %s\n(in %s)\n", cmdStr, work)
			c := exec.Command("sh", "-c", cmdStr)
			c.Dir = work
			tail := &tailWriter{max: state.GatesTailLines}
			outW := cmd.OutOrStdout()
			errW := cmd.ErrOrStderr()
			if outW == errW {
				shared := io.MultiWriter(outW, tail)
				c.Stdout = shared
				c.Stderr = shared
			} else {
				c.Stdout = io.MultiWriter(outW, tail)
				c.Stderr = io.MultiWriter(errW, tail)
			}
			err = c.Run()
			// Metrics are a side record; the gates file written next is what the code gate reads.
			_ = run.RecordCheck(err == nil)
			// The CLI, not the agent, writes the gates record, so the code gate can trust it.
			recordErr := run.RecordGates(cmdStr, err, tail.String(), time.Now())
			if err != nil {
				return errors.Join(fmt.Errorf("check failed: %w", err), recordErr)
			}
			if recordErr != nil {
				return recordErr
			}
			fmt.Fprintln(cmd.OutOrStdout(), "check: ok")
			return nil
		},
	}
}

func newPRCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "pr [slug]",
		Short:             "Push branch and open a draft GitHub PR (requires review_approved)",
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
			if run.Meta.Status != state.ReviewApproved {
				return fmt.Errorf("illegal pr: status is %s, want %s", run.Meta.Status, state.ReviewApproved)
			}
			if link, err := recoverPublication(run); err != nil {
				return err
			} else if link != "" {
				fmt.Fprintln(cmd.OutOrStdout(), link)
				return nil
			}
			if run.Meta.VerifyRequired {
				if problems := run.VerifyProblems(); len(problems) > 0 {
					return fmt.Errorf("verify is incomplete, so the PR would ship unverified:\n  - %s", strings.Join(problems, "\n  - "))
				}
			}
			work := run.WorkDir()
			head, err := repoutil.PublicationHead(work, run.Meta.BaseRef)
			if err != nil {
				return err
			}
			if dirty, err := repoutil.DirtyPaths(work, ".simple-factory"); err != nil {
				return fmt.Errorf("check uncommitted changes in %s: %w", work, err)
			} else if len(dirty) > 0 {
				return fmt.Errorf("uncommitted changes in %s (%s): commit or discard them before opening the PR (only committed code is pushed)",
					work, strings.Join(dirty, ", "))
			}

			if err := run.ValidateSubmittedTree(); err != nil {
				return err
			}
			target, err := targetFor(run)
			if err != nil {
				return err
			}
			branch := run.Meta.Branch
			if branch == "" {
				branch = prBranchName(resolvePRUser(work), run.Slug)
			}
			if err := validateShipBranch(run, branch, head); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "branch: %s\nworktree: %s\n", branch, work)
			if err := target.checkBase(run.Meta); err != nil {
				return err
			}
			// The PR body is built before the push, so a refusal leaves nothing half-published.
			ev, err := buildPREvidenceSection(work, run.Path("evidence"))
			if err != nil {
				return fmt.Errorf("evidence for PR body: %w", err)
			}
			if run.Meta.FastLane {
				ev += fastLaneNote
			}
			body, tmplRel, unfilled, err := buildPRBody(work, run.Slug, run.Meta.SourceURL, branch, ev, loadPRContent(run))
			if err != nil {
				return err
			}
			if tmplRel != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "pr template: %s\n", tmplRel)
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "pr template: (none — using pipeline default)")
			}
			for _, h := range unfilled {
				fmt.Fprintf(cmd.OutOrStdout(), "warning: PR template section %q is empty and was not recognised; fill it by hand with `gh pr edit`\n", h)
			}
			// Push the exact commit above, never a mutable branch or a different checkout.
			if err := gitRun(work, "push", "origin", head+":refs/heads/"+branch); err != nil {
				return fmt.Errorf("push failed (create remote/branch as needed): %w", err)
			}
			run.Meta.Branch, run.Meta.PublishedSHA, run.Meta.PublishPending = branch, head, true
			if err := run.Save(); err != nil {
				return err
			}
			link, err := target.create(run, body)
			if err != nil {
				return err
			}
			if err := run.MarkPR(link, branch); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), link)
			return nil
		},
	}
}
