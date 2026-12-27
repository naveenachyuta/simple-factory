package load

import (
	"os"
	"path/filepath"
)

// DefaultStandardsSkillNames are the bundled skill directory names.
const (
	DefaultPrinciples   = "software-principles"
	DefaultTesting      = "software-testing"
	DefaultQualityGates = "quality-gates"
	DefaultOnboarding   = "learn-new-repository"
)

// Standards maps pipeline roles → skill directory names (configurable).
type Standards struct {
	Principles   string
	Testing      string
	QualityGates string
	Onboarding   string
}

func DefaultStandards() Standards {
	return Standards{
		Principles:   DefaultPrinciples,
		Testing:      DefaultTesting,
		QualityGates: DefaultQualityGates,
		Onboarding:   DefaultOnboarding,
	}
}

// SkillDirExists checks all supported locations, including generic-only installs.
func SkillDirExists(repoRoot, name string) bool {
	return skillExists(repoRoot, name, append(skillRoots(""), skillRoots(agentsHarness)...))
}

func skillExists(repoRoot, name string, roots []string) bool {
	for _, root := range roots {
		if info, err := os.Stat(filepath.Join(repoRoot, root, name, "SKILL.md")); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}
