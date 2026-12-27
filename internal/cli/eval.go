package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/naveenachyuta/simple-factory/internal/eval"
	"github.com/naveenachyuta/simple-factory/internal/version"
	"github.com/spf13/cobra"
)

func newEvalCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "eval",
		Short: "Regression harness: smoke, suite run, compare, summary",
	}
	cmd.AddCommand(
		newEvalSmokeCmd(),
		newEvalRunCmd(),
		newEvalCompareCmd(),
		newEvalSummaryCmd(),
	)
	return cmd
}

func newEvalSmokeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "smoke",
		Short: "Run the trivial-bug fixture end-to-end (fast)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			tmp, err := os.MkdirTemp("", "cp-fixtures-*")
			if err != nil {
				return err
			}
			defer os.RemoveAll(tmp)
			fixtures, err := eval.MaterializeFixtures(tmp)
			if err != nil {
				return err
			}
			score, err := eval.RunFixture(filepath.Join(fixtures, "trivial-bug"))
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "smoke: pass=%v checks=%v\n", score.Pass, score.Checks)
			if !score.Pass {
				return fmt.Errorf("smoke failed: %s", score.Detail)
			}
			return nil
		},
	}
}

func newEvalRunCmd() *cobra.Command {
	var out, fixtures string
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run all fixtures and write a result JSON",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fixDir := fixtures
			if fixDir == "" {
				tmp, err := os.MkdirTemp("", "cp-fixtures-*")
				if err != nil {
					return err
				}
				defer os.RemoveAll(tmp)
				fixDir, err = eval.MaterializeFixtures(tmp)
				if err != nil {
					return err
				}
			}
			r, err := eval.RunSuite(fixDir, out, version.Get())
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "eval run: %d/%d passed → %s\n", r.Passed, r.Total, out)
			names := make([]string, 0, len(r.Fixtures))
			for name := range r.Fixtures {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				s := r.Fixtures[name]
				status := "PASS"
				if !s.Pass {
					status = "FAIL"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "  %s %s %v\n", status, name, s.Checks)
				if s.Detail != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "    detail: %s\n", s.Detail)
				}
			}
			if r.Passed < r.Total {
				return fmt.Errorf("eval suite incomplete: %d/%d", r.Passed, r.Total)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&out, "out", "eval/results/latest.json", "result JSON path")
	cmd.Flags().StringVar(&fixtures, "fixtures", "", "fixtures directory (default: embedded)")
	return cmd
}

func newEvalCompareCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "compare <baseline.json> <new.json>",
		Short: "Diff two eval results; exits non-zero on REGRESSION",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := eval.CompareStrict(args[0], args[1])
			fmt.Fprint(cmd.OutOrStdout(), s)
			return err
		},
	}
}

func newEvalSummaryCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "summary",
		Short: "Summarize metrics from local .simple-factory runs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := repoRoot()
			if err != nil {
				return err
			}
			s, err := eval.Summary(root)
			if err != nil {
				return err
			}
			fmt.Fprint(cmd.OutOrStdout(), s)
			return nil
		},
	}
}
