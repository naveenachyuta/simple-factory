//go:build !unix

package agent

import "os/exec"

// killWithChildren has no process groups to use here; a timeout stops only the agent itself.
func killWithChildren(cmd *exec.Cmd) {}
