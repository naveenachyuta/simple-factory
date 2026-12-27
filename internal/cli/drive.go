package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/naveenachyuta/simple-factory/internal/agent"
	"github.com/naveenachyuta/simple-factory/internal/load"
	"github.com/naveenachyuta/simple-factory/internal/repoutil"
	"github.com/naveenachyuta/simple-factory/internal/state"
	"github.com/naveenachyuta/simple-factory/internal/watch"
	"github.com/spf13/cobra"
)

// buildPrompt is what the agent is told. It points at the pipeline's own instructions rather than
// repeating them, so the skills stay the one place that says how a run goes.
func buildPrompt(slug string) string {
	return fmt.Sprintf(`You are running Simple Factory for run "%[1]s" in this repository. Nobody is available to answer questions.

1. Read AGENTS.md and the simple-factory skill it points to.
2. Run `+"`simple-factory status %[1]s`"+` and do what its "next:" line says. Repeat until `+"`simple-factory pr %[1]s`"+` has opened a draft PR.
3. This run is autonomous. Approve each gate yourself with `+"`simple-factory approve <gate> %[1]s --agent-judgment`"+`, only after that gate's own checks are honestly met.
4. If a skill says to ask the user, take that skill's own fallback instead. For verification, that is the tests fallback in verify-fallback.md. Say so in the gate update.
5. Never merge. Never push to the default branch. Never change files the plan does not name. Never use --waive-verify.
6. If you cannot continue, stop and print one last line that starts with "STOPPED:" and says why.
`, slug)
}

// agentFor builds the agent that [watch] describes. kind, when set, replaces the configured one.
func agentFor(w load.Watch, kind string) (agent.Agent, error) {
	if kind == "" {
		kind = w.Agent
	}
	return agent.New(agent.Config{
		Kind: kind, Bin: w.AgentBin, Args: w.AgentArgs, AllowedTools: w.AllowedTools, BudgetUSD: w.BudgetUSD,
	})
}

// addDirsFor lists the extra folders the agent may use. By default that is the folder holding the
// checkout, because the pipeline puts its git worktrees beside the checkout.
func addDirsFor(w load.Watch, root string) []string {
	if len(w.AddDirs) > 0 {
		return w.AddDirs
	}
	return []string{filepath.Dir(root)}
}

// driveRun hands a run to the agent, waits, then reads the run folder to see what became of it.
// Everything the agent prints goes to agent.log; out gets only its final words. progress, when
// set, is told each phase the run moves into and each tool the agent was refused.
func driveRun(ctx context.Context, root string, run *state.Run, ag agent.Agent, w load.Watch, out io.Writer, progress func(string)) watch.Outcome {
	if run.Meta.Status == state.PROpened {
		return outcomeOf(run, agent.Result{}, nil)
	}
	logFile, err := os.OpenFile(run.Path("agent.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	var log io.Writer = out
	if err == nil {
		defer logFile.Close()
		fmt.Fprintf(logFile, "\n=== %s attempt: %s agent ===\n", time.Now().UTC().Format(time.RFC3339), ag.Name())
		log = logFile
	}
	var stopPhases func()
	if progress != nil {
		progress(fmt.Sprintf("agent %s working, run is in %s (status %s)", ag.Name(), run.Meta.Status.Phase(), run.Meta.Status))
		stopPhases = followPhases(root, run.Slug, run.Meta.Status, phasePoll, phaseHeartbeat, progress)
	}
	res, runErr := ag.Run(ctx, agent.Job{
		Prompt:  buildPrompt(run.Slug),
		Dir:     root,
		AddDirs: addDirsFor(w, root),
		Timeout: w.Timeout,
		Log:     log,
	})
	if stopPhases != nil {
		stopPhases()
	}
	if log != out && strings.TrimSpace(res.Output) != "" {
		fmt.Fprintf(out, "agent %s said (full output in %s):\n%s\n", ag.Name(), run.Path("agent.log"), indent(lastLines(res.Output, 20)))
	}
	if progress != nil {
		for _, d := range res.Denials {
			progress("agent was refused " + d)
		}
	}
	// The run folder is the truth: the agent may have done real work before it failed or timed out.
	if fresh, err := state.LoadRun(root, run.Slug); err == nil {
		run = fresh
	}
	return outcomeOf(run, res, runErr)
}

// outcomeOf turns what the agent did and what the run folder says into one report.
func outcomeOf(run *state.Run, res agent.Result, runErr error) watch.Outcome {
	out := watch.Outcome{Slug: run.Slug, Status: string(run.Meta.Status), PRURL: run.Meta.PRURL}
	for _, d := range res.Denials {
		out.Problems = append(out.Problems, "refused "+d)
	}
	if run.Meta.Status == state.PROpened {
		return out
	}
	var notes []string
	switch {
	case runErr != nil:
		out.Status = "error"
		notes = append(notes, "The agent could not be started: "+runErr.Error())
	case res.Canceled:
		out.Canceled = true
		notes = append(notes, "The run was interrupted.")
	case res.TimedOut:
		notes = append(notes, fmt.Sprintf("The agent was stopped after %s, its time limit.", res.Duration.Round(time.Second)))
	case res.ExitCode != 0:
		notes = append(notes, fmt.Sprintf("The agent exited with code %d.", res.ExitCode))
	default:
		notes = append(notes, "The agent finished without opening a PR.")
	}
	if why := stoppedReason(res.Output); why != "" {
		notes = append(notes, "The agent said: "+strings.TrimRight(why, ".")+".")
	}
	out.Note = strings.Join(notes, " ")
	out.Next = run.NextAction()
	return out
}

// stoppedReason finds the agent's last "STOPPED:" line, shortened.
func stoppedReason(output string) string {
	lines := strings.Split(output, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if why, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), "STOPPED:"); ok {
			why = strings.TrimSpace(why)
			if runes := []rune(why); len(runes) > 300 {
				why = string(runes[:300]) + "…"
			}
			return why
		}
	}
	return ""
}

func newRunCmd() *cobra.Command {
	var agentKind, resume string
	cmd := &cobra.Command{
		Use:   "run [<github-issue-url|slack-url|text>]",
		Short: "Start an autonomous run and drive it to a draft PR with a headless agent",
		Long: `Starts a run (or continues one with --resume), then hands it to the agent set in [watch]
in .simple-factory/config.toml and waits. The run is autonomous: the agent approves its own gates.
The same thing "simple-factory watch" does for each new issue, by hand.`,
		Args: func(cmd *cobra.Command, args []string) error {
			if resume != "" {
				if len(args) > 0 {
					return fmt.Errorf("--resume does not take a source argument")
				}
				return nil
			}
			return cobra.MinimumNArgs(1)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := repoRoot()
			if err != nil {
				return err
			}
			var run *state.Run
			if resume != "" {
				run, err = state.LoadRun(root, resume)
				if err != nil {
					return err
				}
				if link, err := recoverPublication(run); err != nil {
					return err
				} else if link != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "draft PR: %s\n", link)
					return nil
				}
			}
			cfg, err := load.ReadConfig(root)
			if err != nil {
				return err
			}
			w := cfg.Watch
			ag, err := agentFor(w, agentKind)
			if err != nil {
				return err
			}
			if run == nil {
				run, err = startRun(root, strings.Join(args, " "), true)
				if err != nil {
					return err
				}
			}
			if run.Meta.FastLane {
				return fmt.Errorf("cannot resume fast-lane run %s autonomously: finish it interactively", run.Slug)
			}
			if !run.Meta.Autonomous {
				run.Meta.Autonomous = true
				if err := run.Save(); err != nil {
					return err
				}
			}
			outW := &syncWriter{w: cmd.OutOrStdout()}
			fmt.Fprintf(outW, "run %s: %s (status %s), agent %s\n", run.Slug, run.Meta.Status.Phase(), run.Meta.Status, ag.Name())
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			progress := func(msg string) {
				fmt.Fprintf(outW, "%s run %s: %s\n", time.Now().Format(time.RFC3339), run.Slug, msg)
			}
			out := driveRun(ctx, root, run, ag, w, outW, progress)
			if out.Done() {
				fmt.Fprintf(outW, "draft PR: %s\n", out.PRURL)
				return nil
			}
			return fmt.Errorf("run %s stopped at %s. %s Next step for this run: %s", out.Slug, out.Status, out.Note, out.Next)
		},
	}
	cmd.Flags().StringVar(&agentKind, "agent", "", "claude, cursor or custom (default: agent in [watch])")
	cmd.Flags().StringVar(&resume, "resume", "", "continue this run instead of starting a new one")
	return cmd
}

// handlerFor makes the watcher's Handler: start a run for a new issue, or continue the run an
// earlier attempt left behind, then drive it. logf gets the run's phase changes, tagged with the issue.
func handlerFor(root string, store *watch.Store, ag agent.Agent, w load.Watch, out io.Writer, logf func(format string, args ...any)) watch.Handler {
	return func(ctx context.Context, issue watch.Issue, prev watch.Entry) watch.Outcome {
		var run *state.Run
		var err error
		if prev.Slug != "" {
			run, err = state.LoadRun(root, prev.Slug)
		} else {
			run, err = startRunFor(root, issue.URL, true, true)
		}
		if err != nil {
			return watch.Outcome{Slug: prev.Slug, Status: "error", Note: "The run could not be started: " + err.Error()}
		}
		if run.Meta.Status == state.PROpened {
			return outcomeOf(run, agent.Result{}, nil)
		}
		if run.Meta.FastLane {
			return watch.Outcome{Slug: run.Slug, Status: "error", Note: "Cannot resume a fast-lane run autonomously."}
		}
		if !run.Meta.Autonomous {
			run.Meta.Autonomous = true
			if err := run.Save(); err != nil {
				return watch.Outcome{Slug: run.Slug, Status: "error", Note: "Could not save autonomous run: " + err.Error()}
			}
		}
		if err := store.Begin(issue.Number, prev, run.Slug, string(run.Meta.Status)); err != nil {
			return watch.Outcome{Slug: run.Slug, CheckpointErr: err}
		}
		return driveRun(ctx, root, run, ag, w, out, func(msg string) {
			logf("#%d %s: %s", issue.Number, run.Slug, msg)
		})
	}
}

func openedPRFor(root string) func(string) (string, error) {
	return func(slug string) (string, error) {
		run, err := state.LoadRun(root, slug)
		if err != nil {
			return "", err
		}
		return recoverPublication(run)
	}
}

func newWatchCmd() *cobra.Command {
	var once bool
	var interval time.Duration
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Keep running: start an autonomous run for each issue that carries the trigger label",
		Long: `Looks at this repository's open issues every [watch] interval. For each issue whose label was
added by someone with write access, it starts an autonomous run, hands it to the agent set in
[watch], and comments the result on the issue. Runs one issue at a time. Safe to stop and start:
what it has done is kept in .simple-factory/watch-state.json.

Create .simple-factory/watch-paused to make it do nothing until the file is removed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := repoRoot()
			if err != nil {
				return err
			}
			cfg, err := load.ReadConfig(root)
			if err != nil {
				return err
			}
			w := cfg.Watch
			if interval > 0 {
				w.Interval = interval
			}
			remote, err := repoutil.GitOutput(root, "remote", "get-url", "origin")
			if err != nil {
				return fmt.Errorf("watch needs an origin remote to find issues: %w", err)
			}
			host, owner, repo, ok := parseRemote(remote)
			if !ok {
				return fmt.Errorf("cannot read owner and repository from the origin remote %q", strings.TrimSpace(remote))
			}
			src, err := watch.NewGitHub(host, owner, repo, w.Label, nil)
			if err != nil {
				return err
			}
			src.Limit = w.IssueLimit
			ag, err := agentFor(w, "")
			if err != nil {
				return err
			}
			dir := state.PipelineDir(root)
			release, err := watch.Lock(filepath.Join(dir, "watch.lock"))
			if err != nil {
				return err
			}
			defer release()
			store, err := watch.OpenStore(filepath.Join(dir, "watch-state.json"))
			if err != nil {
				return err
			}
			errW := &syncWriter{w: cmd.ErrOrStderr()}
			log := func(format string, args ...any) {
				fmt.Fprintf(errW, "%s watch: %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
			}
			wt := &watch.Watcher{
				Source: src, Store: store, Handle: handlerFor(root, store, ag, w, errW, log),
				OpenedPR:    openedPRFor(root),
				MaxAttempts: w.Attempts, PausedPath: filepath.Join(dir, "watch-paused"),
				Interval: w.Interval, Log: log, Label: w.Label,
				Cleanup: func(_ context.Context, slug string) error { return removeRunWorktree(root, slug) },
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			log("watching %s/%s on %s for label %q (up to %d issues per look) every %s with agent %s", owner, repo, host, w.Label, w.IssueLimit, w.Interval, ag.Name())
			if once {
				return wt.Tick(ctx)
			}
			return wt.Run(ctx)
		},
	}
	cmd.Flags().BoolVar(&once, "once", false, "look once, drive what is found, and exit")
	cmd.Flags().DurationVar(&interval, "interval", 0, "time between looks (default: interval in [watch])")
	return cmd
}

func newAgentCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "agent", Short: "Work with the headless agent that run and watch use"}
	var kind string
	var timeout time.Duration
	smoke := &cobra.Command{
		Use:   "smoke",
		Short: "Check that the configured agent starts, runs without a person, and answers",
		Long: `Runs the agent once with a tiny prompt ("` + agent.SmokePrompt + `") in an empty folder and checks that it
exits cleanly and answers. Run it on the machine that will run "watch", as the user that will run it:
it is what tells you whether the agent is installed, logged in for headless use, and given the
right flags. If it fails, fix [watch] in config.toml (agent_bin, agent_args) and run it again.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			w := load.DefaultWatch()
			if root, err := repoRoot(); err == nil {
				cfg, err := load.ReadConfig(root)
				if err != nil {
					return err
				}
				w = cfg.Watch
			}
			ag, err := agentFor(w, kind)
			if err != nil {
				return err
			}
			dir, err := os.MkdirTemp("", "agent-smoke-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(dir)
			job := agent.Job{Prompt: agent.SmokePrompt, Dir: dir, Timeout: timeout}
			out := cmd.OutOrStdout()
			if p, ok := ag.(agent.Previewer); ok {
				fmt.Fprintf(out, "agent: %s\ncommand: %s\n", ag.Name(), p.Preview(job))
			}
			res, err := ag.Run(cmd.Context(), job)
			if err != nil {
				return fmt.Errorf("smoke failed: %w\nIs the agent installed? Set agent_bin in [watch] to its full path", err)
			}
			fmt.Fprintf(out, "exit: %d   time: %s   timed out: %v\noutput:\n%s\n", res.ExitCode, res.Duration.Round(time.Millisecond), res.TimedOut, indent(lastLines(res.Output, 15)))
			if !agent.SmokeOK(res) {
				return fmt.Errorf("smoke failed: the agent did not exit cleanly with an answer.\n" +
					"Common causes: not logged in for headless use (set the agent's credential in the service environment),\n" +
					"or flags this version does not accept (set agent_args in [watch], with {prompt} where the prompt goes)")
			}
			fmt.Fprintln(out, "agent smoke: ok")
			return nil
		},
	}
	smoke.Flags().StringVar(&kind, "agent", "", "claude, cursor or custom (default: agent in [watch])")
	smoke.Flags().DurationVar(&timeout, "timeout", 2*time.Minute, "give up after this long")
	cmd.AddCommand(smoke)
	return cmd
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func indent(s string) string {
	return "  " + strings.ReplaceAll(s, "\n", "\n  ")
}
