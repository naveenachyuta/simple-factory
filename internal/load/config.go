package load

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/BurntSushi/toml"
)

// DefaultCheckCommand is what `simple-factory check` runs when config.toml names nothing else.
const DefaultCheckCommand = "make check"

// Config is everything the CLI reads from .simple-factory/config.toml. A key the file leaves out
// keeps its default.
type Config struct {
	// CheckCommand is the repo's own check (lint, tests, build), run by `simple-factory check`.
	CheckCommand string
	Lanes        Lanes
	Skills       PipelineSkills
	Standards    Standards
	Watch        Watch
	// Unknown lists keys the file sets that the CLI does not know, most often a typing mistake.
	// They are not an error, so a newer config still works with an older CLI; doctor shows them.
	Unknown []string
}

// RetiredKeys are keys older configs set that no longer do anything, with what to do instead.
var RetiredKeys = map[string]string{
	"verify.repro":      retiredVerifySwitch,
	"verify.regress":    retiredVerifySwitch,
	"verify.gates":      retiredVerifySwitch,
	"verify.acceptance": retiredVerifySwitch,
	"verify.security":   "it was never implemented: delete the line",
}

const retiredVerifySwitch = "lanes.verify alone decides what must be proven: delete the line"

// DefaultConfig is what a missing config.toml means.
func DefaultConfig() Config {
	return Config{
		CheckCommand: DefaultCheckCommand,
		Lanes:        DefaultLanes(),
		Skills:       DefaultPipelineSkills(),
		Standards:    DefaultStandards(),
		Watch:        DefaultWatch(),
	}
}

// ConfigPath is where a repository's config.toml lives.
func ConfigPath(repoRoot string) string {
	return filepath.Join(repoRoot, ".simple-factory", ConfigFile)
}

// configFile is config.toml as written. Pointers tell a key that is absent from one set to its
// zero value, so `verify = false` is not mistaken for "use the default".
type configFile struct {
	CheckCommand *string `toml:"check_command"`
	Lanes        struct {
		Verify     *bool `toml:"verify"`
		Context    *bool `toml:"context"`
		Learn      *bool `toml:"learn"`
		Autonomous *bool `toml:"autonomous"`
		Worktree   *bool `toml:"worktree"`
	} `toml:"lanes"`
	// Verify is read by the verify skill, not by the CLI. It is named here so its key is not
	// reported as unknown. What must be proven is decided by lanes.verify alone.
	Verify struct {
		Record bool `toml:"record"`
	} `toml:"verify"`
	Skills struct {
		Orchestrator string `toml:"orchestrator"`
		Intake       string `toml:"intake"`
		Learn        string `toml:"learn"`
		Context      string `toml:"context"`
		Plan         string `toml:"plan"`
		Implement    string `toml:"implement"`
		Verify       string `toml:"verify"`
		Review       string `toml:"review"`
		PR           string `toml:"pr"`
	} `toml:"skills"`
	Standards struct {
		Principles   string `toml:"principles"`
		Testing      string `toml:"testing"`
		QualityGates string `toml:"quality_gates"`
		Onboarding   string `toml:"onboarding"`
	} `toml:"standards"`
	Watch struct {
		Label        *string  `toml:"label"`
		Interval     *string  `toml:"interval"`
		Agent        *string  `toml:"agent"`
		AgentBin     *string  `toml:"agent_bin"`
		AgentArgs    []string `toml:"agent_args"`
		AllowedTools []string `toml:"allowed_tools"`
		BudgetUSD    *float64 `toml:"budget_usd"`
		Timeout      *string  `toml:"timeout"`
		Attempts     *int     `toml:"attempts"`
		IssueLimit   *int     `toml:"issue_limit"`
		AddDirs      []string `toml:"add_dirs"`
	} `toml:"watch"`
}

// ReadConfig reads .simple-factory/config.toml. A missing file gives the defaults. A file that is
// not valid TOML, or holds a value the CLI cannot use, is an error that names the file and the
// key: running with settings the user did not write would be worse than stopping.
func ReadConfig(repoRoot string) (Config, error) {
	cfg := DefaultConfig()
	path := ConfigPath(repoRoot)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	var f configFile
	md, err := toml.Decode(string(data), &f)
	if err != nil {
		var perr toml.ParseError
		if errors.As(err, &perr) {
			return cfg, fmt.Errorf("%s: line %d: %s", path, perr.Position.Line, perr.Message)
		}
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	for _, key := range md.Undecoded() {
		cfg.Unknown = append(cfg.Unknown, key.String())
	}
	sort.Strings(cfg.Unknown)

	setString(&cfg.CheckCommand, f.CheckCommand)

	setBool(&cfg.Lanes.Verify, f.Lanes.Verify)
	setBool(&cfg.Lanes.Context, f.Lanes.Context)
	setBool(&cfg.Lanes.Learn, f.Lanes.Learn)
	setBool(&cfg.Lanes.Autonomous, f.Lanes.Autonomous)
	setBool(&cfg.Lanes.Worktree, f.Lanes.Worktree)

	setString(&cfg.Skills.Orchestrator, &f.Skills.Orchestrator)
	setString(&cfg.Skills.Intake, &f.Skills.Intake)
	setString(&cfg.Skills.Learn, &f.Skills.Learn)
	setString(&cfg.Skills.Context, &f.Skills.Context)
	setString(&cfg.Skills.Plan, &f.Skills.Plan)
	setString(&cfg.Skills.Implement, &f.Skills.Implement)
	setString(&cfg.Skills.Verify, &f.Skills.Verify)
	setString(&cfg.Skills.Review, &f.Skills.Review)
	setString(&cfg.Skills.PR, &f.Skills.PR)

	setString(&cfg.Standards.Principles, &f.Standards.Principles)
	setString(&cfg.Standards.Testing, &f.Standards.Testing)
	setString(&cfg.Standards.QualityGates, &f.Standards.QualityGates)
	setString(&cfg.Standards.Onboarding, &f.Standards.Onboarding)

	w := &cfg.Watch
	setString(&w.Label, f.Watch.Label)
	setString(&w.Agent, f.Watch.Agent)
	setString(&w.AgentBin, f.Watch.AgentBin)
	if f.Watch.AgentArgs != nil {
		w.AgentArgs = f.Watch.AgentArgs
	}
	if f.Watch.AllowedTools != nil {
		w.AllowedTools = f.Watch.AllowedTools
	}
	if f.Watch.AddDirs != nil {
		w.AddDirs = f.Watch.AddDirs
	}
	bad := func(key string, value any, want string) (Config, error) {
		return cfg, fmt.Errorf("%s: [watch] %s = %v: %s", path, key, value, want)
	}
	if v := f.Watch.Interval; v != nil {
		d, err := time.ParseDuration(*v)
		if err != nil || d <= 0 {
			return bad("interval", *v, `want a time above zero such as "5m"`)
		}
		w.Interval = d
	}
	if v := f.Watch.Timeout; v != nil {
		d, err := time.ParseDuration(*v)
		if err != nil || d < 0 {
			return bad("timeout", *v, `want a time such as "2h", or "0s" for no limit`)
		}
		w.Timeout = d
	}
	if v := f.Watch.BudgetUSD; v != nil {
		if math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0 {
			return bad("budget_usd", *v, "want a finite number of zero (no cap) or more")
		}
		w.BudgetUSD = *v
	}
	if v := f.Watch.Attempts; v != nil {
		if *v < 1 {
			return bad("attempts", *v, "want 1 or more")
		}
		w.Attempts = *v
	}
	if v := f.Watch.IssueLimit; v != nil {
		if *v < 1 {
			return bad("issue_limit", *v, "want 1 or more")
		}
		w.IssueLimit = *v
	}
	return cfg, nil
}

// setString keeps the default when the key is absent or empty.
func setString(dst *string, v *string) {
	if v != nil && *v != "" {
		*dst = *v
	}
}

func setBool(dst *bool, v *bool) {
	if v != nil {
		*dst = *v
	}
}
