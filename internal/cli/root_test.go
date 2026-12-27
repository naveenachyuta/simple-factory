package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRootHelp(t *testing.T) {
	root := NewRoot()
	buf := new(bytes.Buffer)
	root.SetOut(buf)
	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"load", "start", "approve", "eval", "completion"} {
		if !strings.Contains(out, want) {
			t.Errorf("help missing %q\n%s", want, out)
		}
	}
}

func TestCompletionCommandRegistered(t *testing.T) {
	root := NewRoot()
	found := false
	for _, c := range root.Commands() {
		if c.Name() == "completion" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("completion command not registered")
	}
	root.SetArgs([]string{"completion", "bash"})
	root.SetOut(new(bytes.Buffer))
	root.SetErr(new(bytes.Buffer))
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
}

func TestApproveRequiresFlagInHelp(t *testing.T) {
	root := NewRoot()
	buf := new(bytes.Buffer)
	root.SetOut(buf)
	root.SetArgs([]string{"approve", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"user-said-yes", "agent-judgment"} {
		if !strings.Contains(out, want) {
			t.Fatalf("approve help missing %q\n%s", want, out)
		}
	}
}
