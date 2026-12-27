package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newReviseCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "revise <code|review> [slug]",
		Short: "Send a code or review draft back to implementation and verification",
		Args:  cobra.RangeArgs(1, 2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return []string{"code", "review"}, cobra.ShellCompDirectiveNoFileComp
			}
			return slugCompletion(cmd, args, toComplete)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			gate, slug := args[0], ""
			if len(args) == 2 {
				slug = args[1]
			}
			run, err := resolveRun(slug)
			if err != nil {
				return err
			}
			if err := run.Revise(gate); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "revising %s → %s\nprevious artifacts: %s\nnext: %s\n",
				gate, run.Meta.Status, run.Path("revisions"), run.NextAction())
			return nil
		},
	}
}
