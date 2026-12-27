package load

// Default pipeline skill directory names (bundled by load).
const (
	DefaultOrchestrator = "simple-factory"
	DefaultIntake       = "simple-factory-intake"
	DefaultLearn        = "learn-new-repository"
	DefaultContext      = "simple-factory-context"
	DefaultPlan         = "simple-factory-plan"
	DefaultImplement    = "simple-factory-implement"
	DefaultVerify       = "simple-factory-verify"
	DefaultReview       = "simple-factory-review"
	DefaultPR           = "simple-factory-pr"
)

// PipelineSkills maps lane roles → skill directory names (configurable).
type PipelineSkills struct {
	Orchestrator string
	Intake       string
	Learn        string
	Context      string
	Plan         string
	Implement    string
	Verify       string
	Review       string
	PR           string
}

func DefaultPipelineSkills() PipelineSkills {
	return PipelineSkills{
		Orchestrator: DefaultOrchestrator,
		Intake:       DefaultIntake,
		Learn:        DefaultLearn,
		Context:      DefaultContext,
		Plan:         DefaultPlan,
		Implement:    DefaultImplement,
		Verify:       DefaultVerify,
		Review:       DefaultReview,
		PR:           DefaultPR,
	}
}

// RoleSkillPairs returns stable role→name pairs for doctor / display.
func (p PipelineSkills) RoleSkillPairs() []struct{ Role, Name string } {
	return []struct{ Role, Name string }{
		{"orchestrator", p.Orchestrator},
		{"intake", p.Intake},
		{"learn", p.Learn},
		{"context", p.Context},
		{"plan", p.Plan},
		{"implement", p.Implement},
		{"verify", p.Verify},
		{"review", p.Review},
		{"pr", p.PR},
	}
}
