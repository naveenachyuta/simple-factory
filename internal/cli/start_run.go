package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/naveenachyuta/simple-factory/internal/fetch"
	"github.com/naveenachyuta/simple-factory/internal/load"
	"github.com/naveenachyuta/simple-factory/internal/repoutil"
	"github.com/naveenachyuta/simple-factory/internal/state"
)

// ensureNewRun refuses to start over a run that already exists. Creating a run writes its status
// file, so starting the same issue twice would silently reset the first run.
func ensureNewRun(root, slug string) error {
	if _, err := os.Stat(state.RunDir(root, slug)); err == nil {
		return fmt.Errorf("run %s already exists: continue it with `simple-factory resume %s`", slug, slug)
	}
	return nil
}

// startRun fetches a source and creates a run for it. `start` and `run` both use it, so a run
// begun by hand and one begun by the watcher are the same thing.
func startRun(root, raw string, autonomous bool) (*state.Run, error) {
	return startRunFor(root, raw, autonomous, false)
}

// startRunFor is startRun. With fresh, a source that already has a run gets a new one beside it
// (slug-2, slug-3, …), so the watcher can start an issue over without touching the old run, its
// worktree or its branch.
func startRunFor(root, raw string, autonomous, fresh bool) (*state.Run, error) {
	src, err := fetch.Fetch(raw)
	if err != nil {
		return nil, err
	}
	slug := fetch.SlugFromSource(src, raw)
	if fresh {
		slug = freeSlug(root, slug)
	}
	if err := ensureNewRun(root, slug); err != nil {
		return nil, err
	}
	cfg, err := load.ReadConfig(root)
	if err != nil {
		return nil, err
	}
	base, _ := repoutil.GitOutput(root, "rev-parse", "HEAD")
	branch, _ := repoutil.GitOutput(root, "branch", "--show-current")
	run, err := state.CreateRun(root, slug, fetch.PublishableURL(src), strings.TrimSpace(base))
	if err != nil {
		return nil, err
	}
	run.Meta.BaseBranch = strings.TrimSpace(branch)
	run.Meta.TargetRepo = originRepo(root)
	if autonomous || cfg.Lanes.Autonomous {
		run.Meta.Autonomous = true
	}
	// Recorded now so a later config change cannot switch verify off for a run in flight.
	run.Meta.VerifyRequired = cfg.Lanes.Verify
	if err := run.Save(); err != nil {
		return nil, err
	}
	if err := fetch.WriteSource(run.Path("source.json"), src); err != nil {
		return nil, err
	}
	return run, nil
}

// freeSlug returns slug, or slug-2, slug-3, … whichever has no run yet.
func freeSlug(root, slug string) string {
	candidate := slug
	for n := 2; ensureNewRun(root, candidate) != nil; n++ {
		candidate = fmt.Sprintf("%s-%d", slug, n)
	}
	return candidate
}
