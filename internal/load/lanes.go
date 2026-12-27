package load

// Lanes are on/off switches from [lanes] in config.toml.
type Lanes struct {
	Verify     bool
	Context    bool
	Learn      bool
	Autonomous bool
	Worktree   bool
}

// DefaultLanes is what a missing config.toml or [lanes] section means.
func DefaultLanes() Lanes {
	return Lanes{
		Verify:     true,
		Context:    false,
		Learn:      false,
		Autonomous: false,
		Worktree:   true,
	}
}
