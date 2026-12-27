// Package eval scores the pipeline against scripted fixtures, so a change to the CLI or the
// skills can be compared with a saved baseline. It never calls a model.
package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/naveenachyuta/simple-factory/internal/state"
)

type Result struct {
	At       time.Time        `json:"at"`
	Version  string           `json:"version"`
	Suite    string           `json:"suite"`
	Fixtures map[string]Score `json:"fixtures"`
	Total    int              `json:"total"`
	Passed   int              `json:"passed"`
}

type Score struct {
	Name   string          `json:"name"`
	Pass   bool            `json:"pass"`
	Checks map[string]bool `json:"checks"`
	Detail string          `json:"detail,omitempty"`
}

func Compare(baselinePath, newPath string) (string, error) {
	base, err := readResult(baselinePath)
	if err != nil {
		return "", err
	}
	neu, err := readResult(newPath)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "baseline %s (%s) → new %s (%s)\n", baselinePath, base.At.Format(time.RFC3339), newPath, neu.At.Format(time.RFC3339))
	fmt.Fprintf(&b, "passed: %d/%d → %d/%d\n", base.Passed, base.Total, neu.Passed, neu.Total)
	for _, name := range sortedFixtureNames(base.Fixtures) {
		bs := base.Fixtures[name]
		ns, ok := neu.Fixtures[name]
		if !ok {
			fmt.Fprintf(&b, "  %s: MISSING in new\n", name)
			continue
		}
		if bs.Pass == ns.Pass {
			fmt.Fprintf(&b, "  %s: %v (unchanged)\n", name, ns.Pass)
			continue
		}
		fmt.Fprintf(&b, "  %s: %v → %v\n", name, bs.Pass, ns.Pass)
	}
	for _, name := range sortedFixtureNames(neu.Fixtures) {
		if _, ok := base.Fixtures[name]; !ok {
			fmt.Fprintf(&b, "  %s: NEW in new (%v)\n", name, neu.Fixtures[name].Pass)
		}
	}
	return b.String(), nil
}

func sortedFixtureNames(m map[string]Score) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func readResult(path string) (Result, error) {
	var r Result
	data, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(data, &r)
	return r, err
}

func Summary(repoRoot string) (string, error) {
	slugs, err := state.ListSlugs(repoRoot)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, slug := range slugs {
		run, err := state.LoadRun(repoRoot, slug)
		if err != nil {
			continue
		}
		data, err := os.ReadFile(run.Path("metrics.json"))
		if err != nil {
			continue
		}
		var m state.Metrics
		if err := json.Unmarshal(data, &m); err != nil {
			continue
		}
		fmt.Fprintf(&b, "%s: illegal=%d revisions=%v pr=%v\n", slug, m.IllegalAttempts, m.Revisions, m.PROpened)
	}
	if b.Len() == 0 {
		return "no run metrics found\n", nil
	}
	return b.String(), nil
}
