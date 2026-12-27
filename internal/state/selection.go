package state

import (
	"fmt"
	"os"
	"strings"
)

// ResolveRun prefers the checkout's own run. Recency is useful for status, but
// cannot identify which of several live runs a person intended to approve.
func ResolveRun(root, slug string, readOnly bool) (*Run, error) {
	if slug != "" {
		return LoadRun(root, slug)
	}
	slugs, err := ListSlugs(root)
	if err != nil {
		return nil, err
	}
	here, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	var owners, active []*Run
	var latest *Run
	for _, name := range slugs {
		run, err := LoadRun(root, name)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve run %s: %w; pass an explicit slug", name, err)
		}
		if latest == nil || run.Meta.UpdatedAt.After(latest.Meta.UpdatedAt) {
			latest = run
		}
		if path := run.Meta.WorktreePath; path != "" {
			if info, err := os.Stat(path); err == nil && os.SameFile(here, info) {
				owners = append(owners, run)
			}
		}
		if run.Meta.Status != PROpened && run.Meta.Status != Rejected {
			active = append(active, run)
		}
	}
	if latest == nil {
		return nil, fmt.Errorf("no pipeline conversations in %s", ConversationsRoot(root))
	}
	if len(owners) != 0 {
		active = owners
	} else if readOnly || len(active) == 0 {
		return latest, nil
	}
	if len(active) == 1 {
		return active[0], nil
	}
	var choices []string
	for _, run := range active {
		choices = append(choices, run.Slug)
	}
	return nil, fmt.Errorf("multiple pipeline runs: pass an explicit slug (%s)", strings.Join(choices, ", "))
}
