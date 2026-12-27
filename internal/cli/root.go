// Package cli holds the simple-factory commands. Each command reads its arguments, calls the
// packages that hold the rules (state, load, fetch, watch, agent, eval) and prints the result.
package cli

import (
	"fmt"
	"os"

	"github.com/naveenachyuta/simple-factory/internal/version"
	"github.com/spf13/cobra"
)

func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "simple-factory",
		Short: "Gated coding runs for any repo",
		Long: `simple-factory drives intake → problem → plan → implement → review → draft PR
with a deterministic CLI spine and agent skills loaded into the target repo.

Install skills into a repo with "simple-factory load", then paste a GitHub issue
or Slack link in your coding agent.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       version.Get(),
	}
	root.SetVersionTemplate("{{.Version}}\n")

	root.AddCommand(
		newLoadCmd(),
		newUnloadCmd(),
		newDoctorCmd(),
		newStartCmd(),
		newStatusCmd(),
		newResumeCmd(),
		newSubmitCmd(),
		newApproveCmd(),
		newReviseCmd(),
		newRejectCmd(),
		newCheckCmd(),
		newWorktreeCmd(),
		newPRCmd(),
		newRunCmd(),
		newWatchCmd(),
		newAgentCmd(),
		newEvalCmd(),
	)

	// Cobra's built-in completion command (bash, zsh, fish, powershell).
	root.InitDefaultCompletionCmd()

	return root
}

func Execute() {
	root := NewRoot()
	if err := root.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
