package cli

import (
	"fmt"

	"github.com/naveenachyuta/simple-factory/internal/load"
	"github.com/spf13/cobra"
)

func newLoadCmd() *cobra.Command {
	var force, upgrade, upgradeStandards bool
	var harness string
	cmd := &cobra.Command{
		Use:   "load",
		Short: "Install pipeline skills and AGENTS wiring into the current repo",
		Long: `Copies simple-factory + standards skills into .cursor/skills and .claude/skills,
upserts a marked AGENTS.md block, and writes .simple-factory/config.toml.
Use --harness agents to install only .agents/skills and the generic AGENTS.md hook.
Reloads remember the layout. Run unload before switching layouts.

Existing unrelated skills are left alone. Use --force only to replace pipeline
skill directories, including local additions. It does not overwrite standards.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := repoRoot()
			if err != nil {
				return err
			}
			rep, err := load.Load(root, load.Options{
				Force:            force,
				Harness:          harness,
				Upgrade:          upgrade,
				UpgradeStandards: upgradeStandards,
			})
			rep.Print(cmd.OutOrStdout())
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "load: ok")
			return nil
		},
	}
	cmd.Flags().StringVar(&harness, "harness", "", "use agents for generic-only installation (default: Cursor and Claude on first load)")
	cmd.Flags().BoolVar(&force, "force", false, "replace conflicting managed skill directories")
	cmd.Flags().BoolVar(&upgrade, "upgrade", false, "refresh managed pipeline skills")
	cmd.Flags().BoolVar(&upgradeStandards, "upgrade-standards", false, "overwrite bundled default standards skills (see [standards] for custom names)")
	return cmd
}

func newUnloadCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "unload",
		Short: "Remove skills and AGENTS block added by load",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := repoRoot()
			if err != nil {
				return err
			}
			rep, err := load.Unload(root)
			rep.Print(cmd.OutOrStdout())
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "unload: ok")
			return nil
		},
	}
}

func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Verify the current repo is loaded and prerequisites exist",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := repoRoot()
			if err != nil {
				return err
			}
			return load.Doctor(root, cmd.OutOrStdout())
		},
	}
}
