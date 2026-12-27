package state

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// GatesTailLines is how much of the check output is kept in verify-gates.md. Enough to see why it
// failed, short enough that the file stays readable.
const GatesTailLines = 40

// RecordGates writes verify-gates.md for a run of the repo's check command that ended with runErr
// (nil when it passed). It names the code in the checkout as it is after the command, so files the
// check itself rewrites (formatters, generated code) are part of what it vouches for. When that
// code cannot be named, the record is still written without it and the error is returned: the code
// gate will not accept such a record.
func (r *Run) RecordGates(command string, runErr error, tail string, at time.Time) error {
	tree, treeErr := r.CodeTree()
	body := gatesRecord(command, exitCode(runErr), runErr == nil, tree, tail, at)
	if err := os.WriteFile(r.Path(VerifyGatesFile), []byte(body), 0o644); err != nil {
		return err
	}
	if treeErr != nil {
		return fmt.Errorf("which code the check ran on could not be recorded, so the code gate will not accept it: %w", treeErr)
	}
	return nil
}

// gatesRecord renders verify-gates.md. The header lines are what the code gate reads; the output
// tail is for people. An empty tree is left out.
func gatesRecord(command string, exit int, pass bool, tree, tail string, at time.Time) string {
	result := "fail"
	if pass {
		result = "pass"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Verify: gates\n\nmode: gates\ncommand: %s\nexit: %d\nresult: %s\n", command, exit, result)
	if tree != "" {
		fmt.Fprintf(&b, "tree: %s\n", tree)
	}
	fmt.Fprintf(&b, "at: %s\n", at.UTC().Format(time.RFC3339))
	if strings.TrimSpace(tail) != "" {
		fmt.Fprintf(&b, "\nLast %d lines of output:\n\n```\n%s\n```\n", GatesTailLines, strings.TrimRight(tail, "\n"))
	}
	return b.String()
}

// exitCode is the process exit code behind err: 0 for nil, -1 when the command did not run at all.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}
