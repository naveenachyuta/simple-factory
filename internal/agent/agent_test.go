//go:build unix

package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// script writes an executable shell script that stands in for a real agent.
func script(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-agent")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestClaudePresetSendsThePromptOnStandardInputWithItsLimits(t *testing.T) {
	record := filepath.Join(t.TempDir(), "seen")
	bin := script(t, `printf '%s\n' "$@" > `+record+`; cat >> `+record+`; echo ok`)
	a, err := New(Config{Kind: "claude", Bin: bin, BudgetUSD: 5, AllowedTools: []string{"Bash", "Edit"}, Model: "m1"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := a.Run(context.Background(), Job{Prompt: "do the thing", Dir: t.TempDir(), AddDirs: []string{"/work/dir"}})
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("run: %v, exit %d", err, res.ExitCode)
	}
	seen, _ := os.ReadFile(record)
	for _, want := range []string{"-p", "--permission-mode\ndontAsk", "--output-format\njson", "--max-budget-usd\n5", "--allowedTools=Bash,Edit", "--add-dir=/work/dir", "--model\nm1", "do the thing"} {
		if !strings.Contains(string(seen), want) {
			t.Errorf("claude command missing %q:\n%s", want, seen)
		}
	}
}

func TestClaudeResultGivesTheFinalTextAndTheRefusedTools(t *testing.T) {
	result := `{"type":"result","result":"STOPPED: no network","permission_denials":[` +
		`{"tool_name":"WebFetch","tool_input":{"url":"https://example.com","prompt":"x"}},` +
		`{"tool_name":"WebFetch","tool_input":{"url":"https://example.com","prompt":"y"}},` +
		`{"tool_name":"Task","tool_input":{"description":"review the diff"}}]}`
	bin := script(t, "echo 'warning: something on stderr' >&2; echo '"+result+"'")
	a, _ := New(Config{Kind: "claude", Bin: bin})
	res, err := a.Run(context.Background(), Job{Prompt: "p", Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if res.Output != "STOPPED: no network" {
		t.Errorf("output should be the final text, got %q", res.Output)
	}
	want := []string{"WebFetch: https://example.com (2 times)", "Task: review the diff"}
	if strings.Join(res.Denials, "|") != strings.Join(want, "|") {
		t.Errorf("denials = %q, want %q", res.Denials, want)
	}

	plain := script(t, "echo 'plain text answer'")
	a, _ = New(Config{Kind: "claude", Bin: plain})
	if res, _ := a.Run(context.Background(), Job{Prompt: "p", Dir: t.TempDir()}); !strings.Contains(res.Output, "plain text answer") {
		t.Errorf("output that is not a JSON result must be kept as is, got %q", res.Output)
	}
}

func TestCursorPresetPassesThePromptAsAnArgument(t *testing.T) {
	record := filepath.Join(t.TempDir(), "seen")
	bin := script(t, `printf '%s\n' "$@" > `+record)
	a, err := New(Config{Kind: "cursor", Bin: bin})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Run(context.Background(), Job{Prompt: "do the thing", Dir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	seen, _ := os.ReadFile(record)
	if !strings.Contains(string(seen), "do the thing") || !strings.Contains(string(seen), "--force") {
		t.Errorf("cursor command should carry the prompt and --force:\n%s", seen)
	}
}

func TestArgsFromConfigReplaceThePreset(t *testing.T) {
	record := filepath.Join(t.TempDir(), "seen")
	bin := script(t, `printf '%s\n' "$@" > `+record)
	a, err := New(Config{Kind: "cursor", Bin: bin, Args: []string{"--print", "{prompt}", "--yolo"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Run(context.Background(), Job{Prompt: "hi", Dir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	seen, _ := os.ReadFile(record)
	if string(seen) != "--print\nhi\n--yolo\n" {
		t.Errorf("config args should replace the preset exactly, got %q", seen)
	}
}

func TestCustomAgentNeedsABinaryButArgumentsAreOptional(t *testing.T) {
	if _, err := New(Config{Kind: "custom", Args: []string{"--run"}}); err == nil || !strings.Contains(err.Error(), "agent_bin") {
		t.Error("custom with no binary must be refused")
	}
	if _, err := New(Config{Kind: "nope"}); err == nil {
		t.Error("an unknown agent must be refused")
	}
	bin := script(t, `printf '%s:%s:' "$#" "$*"; cat`)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "0::do the thing"},
		{[]string{"--run"}, "1:--run:do the thing"},
		{[]string{"--text", "{prompt}"}, "2:--text do the thing:"},
	} {
		a, err := New(Config{Kind: "custom", Bin: bin, Args: tc.args})
		if err != nil {
			t.Fatal(err)
		}
		res, err := a.Run(context.Background(), Job{Prompt: "do the thing", Dir: t.TempDir()})
		if err != nil || res.ExitCode != 0 || res.Output != tc.want {
			t.Errorf("custom args %q: %+v, %v; want %q", tc.args, res, err, tc.want)
		}
	}
}

func TestANonZeroExitIsAResultNotAnError(t *testing.T) {
	a, _ := New(Config{Kind: "claude", Bin: script(t, `echo "boom"; exit 3`)})
	res, err := a.Run(context.Background(), Job{Prompt: "x", Dir: t.TempDir()})
	if err != nil {
		t.Fatalf("a failing agent still ran: %v", err)
	}
	if res.ExitCode != 3 || !strings.Contains(res.Output, "boom") {
		t.Errorf("result = %+v", res)
	}
}

func TestAMissingBinaryIsAnError(t *testing.T) {
	a, _ := New(Config{Kind: "claude", Bin: "/nonexistent/agent"})
	if _, err := a.Run(context.Background(), Job{Prompt: "x", Dir: t.TempDir()}); err == nil {
		t.Error("an agent that cannot be started must return an error")
	}
}

func TestATimeoutStopsTheAgentAndItsChildren(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "child-survived")
	// The child sleeps, then would write the marker. Killing only the parent would let it finish.
	bin := script(t, `(sleep 2; touch `+marker+`) & wait`)
	a, _ := New(Config{Kind: "claude", Bin: bin})
	start := time.Now()
	res, err := a.Run(context.Background(), Job{Prompt: "x", Dir: t.TempDir(), Timeout: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if !res.TimedOut {
		t.Error("the result should say it timed out")
	}
	if time.Since(start) > 4*time.Second {
		t.Errorf("a timeout must return promptly, took %s", time.Since(start))
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Error("the agent's child process outlived the timeout")
	}
}

func TestOutputGoesToTheLogAsItIsWritten(t *testing.T) {
	var log strings.Builder
	a, _ := New(Config{Kind: "claude", Bin: script(t, `echo first; echo second`)})
	if _, err := a.Run(context.Background(), Job{Prompt: "x", Dir: t.TempDir(), Log: &log}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "first") || !strings.Contains(log.String(), "second") {
		t.Errorf("log = %q", log.String())
	}
}

func TestSmokeOKNeedsAFinishedAnswer(t *testing.T) {
	cases := []struct {
		name string
		res  Result
		want bool
	}{
		{"answered ok", Result{Output: "OK\n"}, true},
		{"non-zero exit", Result{Output: "ok", ExitCode: 1}, false},
		{"timed out", Result{Output: "ok", TimedOut: true}, false},
		{"no answer", Result{Output: "error: not logged in"}, false},
	}
	for _, c := range cases {
		if got := SmokeOK(c.res); got != c.want {
			t.Errorf("%s: SmokeOK = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPreviewHidesThePromptAndSaysWhereItGoes(t *testing.T) {
	a, _ := New(Config{Kind: "claude", Bin: "claude"})
	p := a.(Previewer).Preview(Job{Prompt: "secret instructions"})
	if strings.Contains(p, "secret instructions") || !strings.Contains(p, "standard input") {
		t.Errorf("preview = %q", p)
	}
	c, _ := New(Config{Kind: "cursor", Bin: "cursor-agent"})
	if p := c.(Previewer).Preview(Job{Prompt: "secret instructions"}); !strings.Contains(p, "<prompt>") {
		t.Errorf("cursor preview = %q", p)
	}
}

func TestCancelingTheContextMarksTheResultCanceledNotTimedOut(t *testing.T) {
	bin := script(t, `sleep 10`)
	a, _ := New(Config{Kind: "claude", Bin: bin})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	res, err := a.Run(ctx, Job{Prompt: "x", Dir: t.TempDir(), Timeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Canceled || res.TimedOut {
		t.Errorf("expected Canceled=true, TimedOut=false; got %+v", res)
	}
}

func TestDescribeDenialTruncatesByRunesWithoutSplittingUTF8(t *testing.T) {
	// 125 multi-byte runes ("é" is 2 bytes each): byte-slicing at 120 would split a rune.
	long := strings.Repeat("é", 125)
	got := describeDenial("Bash", map[string]any{"command": long})
	if !strings.HasSuffix(got, "…") || len([]rune(strings.TrimPrefix(got, "Bash: "))) != 121 {
		t.Errorf("got %q", got)
	}
	// Large (>64 KiB) Claude JSON results must still parse cleanly.
	big := `{"type":"result","result":"` + strings.Repeat("a", 80*1024) + `"}`
	text, _, ok := parseClaudeResult(big)
	if !ok || len(text) != 80*1024 {
		t.Errorf("parseClaudeResult on >64 KiB payload: ok=%v len=%d", ok, len(text))
	}
}
