//go:build unix

package agent

import (
	"os/exec"
	"syscall"
	"time"
)

// killWithChildren makes a timeout stop the agent and everything it started (builds, browsers,
// test servers), not just the agent's own process.
func killWithChildren(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
}
