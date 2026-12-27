package repoutil

import (
	"fmt"
	"strings"
)

// PublicationHead identifies the commit to push and checks the entire outgoing
// history. A later deletion does not remove a recording from an earlier commit.
func PublicationHead(dir, base string) (string, error) {
	if base == "" {
		return "", fmt.Errorf("missing base commit: start a run from a committed branch")
	}
	head, err := GitOutput(dir, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", fmt.Errorf("resolve HEAD in %s: %w", dir, err)
	}
	head = strings.TrimSpace(head)
	if _, err := GitOutput(dir, "merge-base", "--is-ancestor", base, head); err != nil {
		return "", fmt.Errorf("HEAD does not descend from the run's base %s: restore the reviewed branch", base)
	}
	files, err := CommittedArtifacts(dir, base, head)
	if err != nil {
		return "", err
	}
	if len(files) > 0 {
		return "", fmt.Errorf("outgoing commits include pipeline files: %s; remove them from unpublished history, not just the final tree", strings.Join(files, ", "))
	}
	return head, nil
}

func CommittedArtifacts(dir, base, head string) ([]string, error) {
	// Old run folders can still contain local evidence after an upgrade.
	out, err := GitOutput(dir, "log", "--format=", "--name-only", "-z", "--full-history", "-m",
		"--no-renames", "--diff-filter=AMT", strings.TrimSpace(base)+".."+head, "--",
		"pipeline-evidence", ".simple-factory", ".coding-pipeline")
	if err != nil {
		return nil, fmt.Errorf("check outgoing commits for pipeline files: %w", err)
	}
	var files []string
	seen := make(map[string]bool)
	for _, path := range strings.Split(out, "\x00") {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		switch path {
		case ".simple-factory/config.toml", ".simple-factory/loaded.json":
			continue
		}
		files = append(files, path)
	}
	return files, nil
}
