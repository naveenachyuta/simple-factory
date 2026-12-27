// Package agent runs a coding agent without a person at the keyboard. The pipeline is a set of
// instructions for an agent; this package is the one place that starts such an agent as a child
// process, hands it a prompt, and waits for it to finish. Everything else depends only on the
// Agent interface, so a different agent is one new preset here and nothing else.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// Job is one unit of work for an agent.
type Job struct {
	// Prompt is what the agent is asked to do.
	Prompt string
	// Dir is the working directory the agent starts in.
	Dir string
	// AddDirs are extra directories the agent may touch (a git worktree sits next to the checkout).
	AddDirs []string
	// Timeout kills the agent, and everything it started, when it runs this long. Zero means no limit.
	Timeout time.Duration
	// Log, when set, receives the agent's output as it is written, so an operator can follow along.
	Log io.Writer
}

// Result is what happened. A non-zero exit is a result, not an error: the run state on disk, not
// the exit code, says whether the pipeline finished.
type Result struct {
	// Output is the end of the agent's combined output.
	Output   string
	ExitCode int
	Duration time.Duration
	TimedOut bool
	// Canceled is true when the caller's context was canceled (for example, Ctrl+C or SIGTERM),
	// distinct from hitting Job.Timeout.
	Canceled bool
	// Denials are the tool calls the agent was refused because nobody could approve them.
	// Only agents that report them (claude) fill this in.
	Denials []string
}

// Agent runs a Job to completion. Run returns an error only when the agent could not be started.
type Agent interface {
	Name() string
	Run(ctx context.Context, job Job) (Result, error)
}

// Previewer is implemented by agents that can show the command they would run, for the smoke test.
type Previewer interface {
	Preview(job Job) string
}

// Config picks and tunes an agent. It comes from [watch] in .simple-factory/config.toml.
type Config struct {
	// Kind is "claude", "cursor" or "custom".
	Kind string
	// Bin overrides the program to run. Use the real binary's absolute path in a service.
	Bin string
	// Args replaces the preset's arguments when set. "{prompt}" is replaced by the prompt; when no
	// argument holds it, the prompt is sent on standard input instead.
	Args []string
	// AllowedTools lists the tools a claude agent may use without asking (it cannot ask).
	AllowedTools []string
	// BudgetUSD caps what one claude job may spend. Zero means no cap.
	BudgetUSD float64
	// Model optionally names a model.
	Model string
}

// New builds the agent a Config describes.
func New(cfg Config) (Agent, error) {
	switch strings.ToLower(cfg.Kind) {
	case "claude", "":
		a := newCommand("claude", orDefault(cfg.Bin, "claude"), cfg.Args, claudeArgs(cfg))
		a.parse = parseClaudeResult
		return a, nil
	case "cursor":
		return newCommand("cursor", orDefault(cfg.Bin, "cursor-agent"), cfg.Args, cursorArgs(cfg)), nil
	case "custom":
		if cfg.Bin == "" {
			return nil, errors.New("agent \"custom\" needs agent_bin in [watch]")
		}
		return newCommand("custom", cfg.Bin, cfg.Args, nil), nil
	}
	return nil, fmt.Errorf("unknown agent %q: use claude, cursor or custom", cfg.Kind)
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// claudeArgs is the preset for Claude Code's print mode. The prompt goes on standard input, so a
// long prompt cannot be confused with the flags that take lists. --permission-mode dontAsk makes
// any tool outside AllowedTools a refusal instead of a question nobody is there to answer, and
// the JSON result lists those refusals. Checked against Claude Code 2.1 (`claude --help` and a
// refused WebFetch); `simple-factory agent smoke` checks the machine it runs on.
func claudeArgs(cfg Config) func(Job) []string {
	return func(job Job) []string {
		args := []string{"-p", "--output-format", "json", "--permission-mode", "dontAsk"}
		if cfg.BudgetUSD > 0 {
			args = append(args, "--max-budget-usd", fmt.Sprintf("%g", cfg.BudgetUSD))
		}
		if len(cfg.AllowedTools) > 0 {
			args = append(args, "--allowedTools="+strings.Join(cfg.AllowedTools, ","))
		}
		for _, d := range job.AddDirs {
			args = append(args, "--add-dir="+d)
		}
		if cfg.Model != "" {
			args = append(args, "--model", cfg.Model)
		}
		return args
	}
}

// cursorArgs is the preset for the Cursor command-line agent.
//
// UNVERIFIED: the documentation reachable when this was written did not describe a print mode for
// cursor-agent, and the program could not be run where this was built. The flags below are the
// common ones (-p to print and exit, --force to run commands without asking). Run
// `simple-factory agent smoke --agent cursor` on the target machine; if it fails, set agent_args
// in [watch] instead of changing this code.
func cursorArgs(cfg Config) func(Job) []string {
	return func(job Job) []string {
		args := []string{"-p", "{prompt}", "--force", "--output-format", "text"}
		if cfg.Model != "" {
			args = append(args, "--model", cfg.Model)
		}
		return args
	}
}

// commandAgent runs an external program in print mode.
type commandAgent struct {
	name     string
	bin      string
	override []string
	preset   func(Job) []string
	// parse, when set, reads the agent's raw output into its final text and refusals.
	parse func(raw string) (text string, denials []string, ok bool)
}

func newCommand(name, bin string, override []string, preset func(Job) []string) *commandAgent {
	return &commandAgent{name: name, bin: bin, override: override, preset: preset}
}

func (a *commandAgent) Name() string { return a.name }

// command returns the arguments to run and the text for standard input.
func (a *commandAgent) command(job Job) (args []string, stdin string) {
	template := a.override
	if len(template) == 0 && a.preset != nil {
		template = a.preset(job)
	}
	usedArg := false
	for _, t := range template {
		if strings.Contains(t, "{prompt}") {
			usedArg = true
			t = strings.ReplaceAll(t, "{prompt}", job.Prompt)
		}
		args = append(args, t)
	}
	if !usedArg {
		stdin = job.Prompt
	}
	return args, stdin
}

// Preview shows the command line, with the prompt shortened, for the smoke test.
func (a *commandAgent) Preview(job Job) string {
	args, stdin := a.command(job)
	shown := make([]string, len(args))
	for i, s := range args {
		if job.Prompt != "" && strings.Contains(s, job.Prompt) {
			s = strings.ReplaceAll(s, job.Prompt, "<prompt>")
		}
		shown[i] = s
	}
	line := a.bin + " " + strings.Join(shown, " ")
	if stdin != "" {
		line += "   (prompt on standard input)"
	}
	return line
}

func (a *commandAgent) Run(ctx context.Context, job Job) (Result, error) {
	parentCtx := ctx
	if job.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, job.Timeout)
		defer cancel()
	}
	args, stdin := a.command(job)
	cmd := exec.CommandContext(ctx, a.bin, args...)
	cmd.Dir = job.Dir
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	// 1 MiB keeps large Claude JSON result lines (summary + denials) intact while still bounding memory.
	tail := &tailBuffer{max: 1024 * 1024}
	var out io.Writer = tail
	if job.Log != nil {
		out = io.MultiWriter(tail, job.Log)
	}
	cmd.Stdout, cmd.Stderr = out, out
	killWithChildren(cmd)

	start := time.Now()
	err := cmd.Run()
	res := Result{Output: tail.String(), Duration: time.Since(start)}
	if a.parse != nil {
		if text, denials, ok := a.parse(res.Output); ok {
			res.Output, res.Denials = text, denials
		}
	}
	switch {
	case errors.Is(parentCtx.Err(), context.Canceled):
		res.Canceled = true
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		res.TimedOut = true
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		res.ExitCode = exit.ExitCode()
	default:
		return res, fmt.Errorf("start %s: %w", a.bin, err)
	}
	return res, nil
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	max int
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return string(t.buf) }

// SmokePrompt is the question the smoke test asks. It needs no tools and costs almost nothing.
const SmokePrompt = "Reply with the single word: ok"

// SmokeOK reports whether a smoke result shows an agent that started, finished in time and answered.
func SmokeOK(res Result) bool {
	return res.ExitCode == 0 && !res.TimedOut && !res.Canceled && strings.Contains(strings.ToLower(res.Output), "ok")
}

// claudeResult is the part of Claude Code's --output-format json result that the pipeline reads.
type claudeResult struct {
	Type              string `json:"type"`
	Result            string `json:"result"`
	PermissionDenials []struct {
		ToolName  string         `json:"tool_name"`
		ToolInput map[string]any `json:"tool_input"`
	} `json:"permission_denials"`
}

// parseClaudeResult reads the JSON result Claude Code prints last. ok is false when there is none
// (agent_args asked for text, or the agent died before finishing), and the raw output is kept.
func parseClaudeResult(raw string) (string, []string, bool) {
	start := strings.LastIndex(raw, "\n{")
	if start < 0 {
		start = strings.Index(raw, "{")
	} else {
		start++
	}
	if start < 0 {
		return "", nil, false
	}
	var r claudeResult
	if json.Unmarshal([]byte(strings.TrimSpace(raw[start:])), &r) != nil || r.Type != "result" {
		return "", nil, false
	}
	var denials []string
	count := map[string]int{}
	for _, d := range r.PermissionDenials {
		s := describeDenial(d.ToolName, d.ToolInput)
		if count[s] == 0 {
			denials = append(denials, s)
		}
		count[s]++
	}
	for i, s := range denials {
		if n := count[s]; n > 1 {
			denials[i] = fmt.Sprintf("%s (%d times)", s, n)
		}
	}
	return r.Result, denials, true
}

// describeDenial names a refused tool and the one input that says what it was for.
func describeDenial(tool string, input map[string]any) string {
	for _, key := range []string{"command", "url", "file_path", "path", "pattern", "description", "query"} {
		if v, ok := input[key].(string); ok && v != "" {
			v = strings.Join(strings.Fields(v), " ")
			if r := []rune(v); len(r) > 120 {
				v = string(r[:120]) + "…"
			}
			return tool + ": " + v
		}
	}
	return tool
}
