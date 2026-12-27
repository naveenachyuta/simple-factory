// Package repoutil holds small git helpers shared by the other packages.
package repoutil

import (
	"fmt"
	"os/exec"
	"strings"
)

// GitRoot returns the top folder of the git checkout that holds dir (the working directory when
// dir is empty).
func GitRoot(dir string) (string, error) {
	out, err := GitOutput(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("not a git repository: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// GitOutput runs git in dir and returns what it printed on standard output.
func GitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return string(out), err
}

// GitCombined runs git in dir and returns standard output and standard error together, which is
// what an error message about a failed git command needs.
func GitCombined(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}
