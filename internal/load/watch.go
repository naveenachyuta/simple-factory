package load

import "time"

// Watch is the [watch] section of config.toml: how `simple-factory watch` finds work and which
// agent it hands the work to.
type Watch struct {
	// Label is the issue label that asks the pipeline to take an issue.
	Label string
	// Interval is the time between looks at the issue list.
	Interval time.Duration
	// Agent is "claude", "cursor" or "custom".
	Agent string
	// AgentBin overrides the program to run.
	AgentBin string
	// AgentArgs replaces the agent preset's arguments. "{prompt}" stands for the prompt.
	AgentArgs []string
	// AllowedTools are the tools a claude agent may use without asking.
	AllowedTools []string
	// BudgetUSD caps the spend of one agent job (claude only). Zero means no cap.
	BudgetUSD float64
	// Timeout stops one agent job. Zero means no limit.
	Timeout time.Duration
	// Attempts is how many times one issue is tried before the watcher gives up on it.
	Attempts int
	// IssueLimit is the most labelled open issues one look asks GitHub for.
	IssueLimit int
	// AddDirs are extra directories the agent may use. Empty means the folder that holds the
	// checkout, which is where the pipeline puts its git worktrees.
	AddDirs []string
}

// DefaultWatch is what an empty or missing [watch] section means.
func DefaultWatch() Watch {
	return Watch{
		Label:        "agent",
		Interval:     5 * time.Minute,
		Agent:        "claude",
		AllowedTools: []string{"Bash", "Read", "Edit", "Write", "Glob", "Grep"},
		BudgetUSD:    5,
		Timeout:      2 * time.Hour,
		Attempts:     2,
		IssueLimit:   50,
	}
}
