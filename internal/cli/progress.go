package cli

import (
	"fmt"
	"time"

	"github.com/naveenachyuta/simple-factory/internal/state"
)

const (
	phasePoll      = 5 * time.Second
	phaseHeartbeat = 10 * time.Minute
)

// followPhases reads the run folder every poll while an agent works and reports each phase change,
// plus a "still in" line after every heartbeat without one, so the log shows whether a run is
// moving. The agent's own output usually arrives only when it exits, so this is the live signal.
// stop ends the follower after one last look, so a change made just before the agent exited is
// still reported.
func followPhases(root, slug string, from state.Status, poll, heartbeat time.Duration, report func(string)) (stop func()) {
	done := make(chan struct{})
	finished := make(chan struct{})
	last := from
	phaseStart := time.Now()
	lastReport := phaseStart
	check := func() {
		run, err := state.LoadRun(root, slug)
		if err != nil || run.Meta.Status == last {
			return
		}
		now := time.Now()
		report(fmt.Sprintf("now in %s (status %s; previous phase took %s)",
			run.Meta.Status.Phase(), run.Meta.Status, now.Sub(phaseStart).Round(time.Second)))
		last, phaseStart, lastReport = run.Meta.Status, now, now
	}
	go func() {
		defer close(finished)
		tick := time.NewTicker(poll)
		defer tick.Stop()
		for {
			select {
			case <-done:
				check()
				return
			case <-tick.C:
				check()
				if now := time.Now(); now.Sub(lastReport) >= heartbeat {
					report(fmt.Sprintf("still in %s (%s so far)", last.Phase(), now.Sub(phaseStart).Round(time.Minute)))
					lastReport = now
				}
			}
		}
	}()
	return func() {
		close(done)
		<-finished
	}
}
