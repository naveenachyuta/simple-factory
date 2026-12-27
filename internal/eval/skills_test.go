package eval

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/naveenachyuta/simple-factory/assets"
)

// Skill contract tests: changing skills must not drop required gate/CLI wording.
// These catch instruction regressions that fixture scoring alone would miss.

func TestOrchestratorSkillContracts(t *testing.T) {
	body := readSkill(t, "skills/simple-factory/SKILL.md")
	need := []string{
		"[skills]",
		"pipeline-skills.md",
		"simple-factory-intake",
		"simple-factory-plan",
		"simple-factory-implement",
		"simple-factory-review",
		"simple-factory-pr",
		"approve",
		"--user-said-yes",
		"--agent-judgment",
		"autonomous",
		"lanes.context",
		"lanes.worktree",
		"[standards]",
		"references/standards.md",
		"simple-factory doctor",
		"DEFAULT workflow",
		"work-kinds.md",
		"Learn track",
		"Ship track",
	}
	for _, s := range need {
		if !strings.Contains(body, s) {
			t.Errorf("orchestrator missing %q", s)
		}
	}
}

func TestStandardsConfigurability(t *testing.T) {
	ref, err := fs.ReadFile(assets.References, "references/standards.md")
	if err != nil {
		t.Fatal(err)
	}
	body := string(ref)
	for _, s := range []string{"principles", "testing", "quality_gates", "onboarding", "[standards]"} {
		if !strings.Contains(body, s) {
			t.Errorf("standards.md missing %q", s)
		}
	}
	cfg, err := fs.ReadFile(assets.Templates, "templates/config.toml")
	if err != nil {
		t.Fatal(err)
	}
	c := string(cfg)
	for _, s := range []string{
		"[standards]",
		`principles = "software-principles"`,
		`testing = "software-testing"`,
		`quality_gates = "quality-gates"`,
		`onboarding = "learn-new-repository"`,
	} {
		if !strings.Contains(c, s) {
			t.Errorf("config.toml missing %q", s)
		}
	}
	impl := readSkill(t, "skills/simple-factory-implement/SKILL.md")
	if !strings.Contains(impl, "[standards].principles") || !strings.Contains(impl, "[standards].testing") {
		t.Error("implement must resolve standards from config")
	}
}

func TestPipelineSkillsConfigurability(t *testing.T) {
	ref, err := fs.ReadFile(assets.References, "references/pipeline-skills.md")
	if err != nil {
		t.Fatal(err)
	}
	body := string(ref)
	for _, s := range []string{
		"[skills]", "review", "my-code-reviewer", "intake", "implement",
		"only plug-in path", "no separate adapters",
	} {
		if !strings.Contains(body, s) {
			t.Errorf("pipeline-skills.md missing %q", s)
		}
	}
	cfg, err := fs.ReadFile(assets.Templates, "templates/config.toml")
	if err != nil {
		t.Fatal(err)
	}
	c := string(cfg)
	for _, s := range []string{
		"[skills]",
		`orchestrator = "simple-factory"`,
		`learn = "learn-new-repository"`,
		`review = "simple-factory-review"`,
		`plan = "simple-factory-plan"`,
	} {
		if !strings.Contains(c, s) {
			t.Errorf("config.toml missing %q", s)
		}
	}
	if strings.Contains(c, "[adapters]") {
		t.Error("config.toml must not define [adapters]; plug-ins are [skills] only")
	}
	review := readSkill(t, "skills/simple-factory-review/SKILL.md")
	if strings.Contains(review, "adapters.") || strings.Contains(review, "external_review") {
		t.Error("review skill must not reference removed adapters")
	}
	orch := readSkill(t, "skills/simple-factory/SKILL.md")
	if strings.Contains(orch, "## Adapters") || strings.Contains(orch, "adapters/") {
		t.Error("orchestrator must not document removed adapters")
	}
}

func TestContextLaneOptional(t *testing.T) {
	ctx := readSkill(t, "skills/simple-factory-context/SKILL.md")
	for _, s := range []string{"lanes.context", "default false", "skipped (disabled)"} {
		if !strings.Contains(ctx, s) {
			t.Errorf("context skill missing optional-lane wording %q", s)
		}
	}
	plan := readSkill(t, "skills/simple-factory-plan/SKILL.md")
	for _, s := range []string{"lanes.context = true", "context.md", "bounded recon"} {
		if !strings.Contains(plan, s) {
			t.Errorf("plan skill must gate on context; missing %q", s)
		}
	}
	cfg, err := fs.ReadFile(assets.Templates, "templates/config.toml")
	if err != nil {
		t.Fatal(err)
	}
	c := string(cfg)
	if !strings.Contains(c, "context = false") {
		t.Error("config.toml should default lanes.context to false")
	}
	if !strings.Contains(c, "worktree = true") {
		t.Error("config.toml should default lanes.worktree to true")
	}
	if _, err := fs.Stat(assets.References, "references/worktree.md"); err != nil {
		t.Errorf("missing worktree.md: %v", err)
	}
}

func TestReviewSkillZeroContext(t *testing.T) {
	body := readSkill(t, "skills/simple-factory-review/SKILL.md")
	need := []string{"Zero-context", "Forbidden", "problem.md", "plan.md", "fresh"}
	for _, s := range need {
		if !strings.Contains(strings.ToLower(body), strings.ToLower(s)) {
			t.Errorf("review skill missing %q", s)
		}
	}
	if strings.Contains(body, "implementation narrative") == false {
		t.Error("review skill should forbid implementation narrative")
	}
}

func TestIntakeSubmitsProblem(t *testing.T) {
	body := readSkill(t, "skills/simple-factory-intake/SKILL.md")
	if !strings.Contains(body, "submit problem") {
		t.Error("intake must submit problem gate")
	}
	for _, s := range []string{
		"Source-only", "source.json", "work-kinds.md", "lanes.learn",
		"bug", "feature",
	} {
		if !strings.Contains(body, s) {
			t.Errorf("intake must stay source-only with simple Summary/Details; missing %q", s)
		}
	}
	if strings.Contains(body, "context.md") && !strings.Contains(body, "does not exist yet") {
		t.Error("intake must not rely on context.md for problem drafting")
	}
	ref, err := fs.ReadFile(assets.References, "references/problem-statement.md")
	if err != nil {
		t.Fatal(err)
	}
	r := string(ref)
	for _, s := range []string{"# Summary", "# Details", "plain language", "Do not invent", "important"} {
		if !strings.Contains(r, s) {
			t.Errorf("problem-statement.md missing %q", s)
		}
	}
}

func TestImplementDefersGatesToVerify(t *testing.T) {
	body := readSkill(t, "skills/simple-factory-implement/SKILL.md")
	if !strings.Contains(body, "simple-factory-verify") {
		t.Error("implement must hand off gates to simple-factory-verify")
	}
	for _, s := range []string{
		"[standards].principles", "[standards].testing", "Scope lock", "drive-by",
		"what I did", "next:", "Before any product code edit", "standards-check.md",
		"simple-factory worktree", "lanes.worktree",
	} {
		if !strings.Contains(body, s) {
			t.Errorf("implement must reference %s", s)
		}
	}
}

// The CLI enforces verify for bugs and features alike; the skill must say what it needs, so an
// agent is not first told by an error message.
func TestVerifySkillDescribesWhatTheCodeGateEnforces(t *testing.T) {
	body := readSkill(t, "skills/simple-factory-verify/SKILL.md")
	for _, s := range []string{
		"Everything that ships is verified", "Mode: demo", "verify-demo.md", "before:", "after:", "n/a:",
		"--waive-verify", "written by `simple-factory check`", "- [pass]", "- [untested]",
		"verify-fallback.md", "two real attempts", "Could not do full local verification",
		"- [not present] smoke:",
	} {
		if !strings.Contains(body, s) {
			t.Errorf("verify skill missing %q", s)
		}
	}
	ref, err := fs.ReadFile(assets.References, "references/verify.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Lines the CLI reads", "verify-demo.md", "verify-waiver.md"} {
		if !strings.Contains(string(ref), s) {
			t.Errorf("references/verify.md missing %q", s)
		}
	}
	pr := readSkill(t, "skills/simple-factory-pr/SKILL.md")
	for _, s := range []string{"fills the template", "before.png", "Screenshots"} {
		if !strings.Contains(pr, s) {
			t.Errorf("pr skill missing %q", s)
		}
	}
}

func TestVerifyProductModes(t *testing.T) {
	body := readSkill(t, "skills/simple-factory-verify/SKILL.md")
	for _, s := range []string{
		"repro", "regress", "gates", "acceptance", "simple-factory check", "tree:",
		"asciinema", "Playwright", "record", "local-style",
		"Demo ≠ unit tests", "local product run",
		"Show local bring-up", "--no-loop",
		"Ask the user", "need driver", "resilient ladder",
		"When repro is skipped", "integration", "smoke", "proof via tests",
	} {
		if !strings.Contains(body, s) {
			t.Errorf("verify skill missing %q", s)
		}
	}
	for _, ref := range []string{"references/asciinema-record.md", "references/playwright-record.md"} {
		if _, err := fs.Stat(assets.References, ref); err != nil {
			t.Errorf("missing %s: %v", ref, err)
		}
	}
	asciinema, err := fs.ReadFile(assets.References, "references/asciinema-record.md")
	if err != nil {
		t.Fatal(err)
	}
	a := string(asciinema)
	for _, s := range []string{"Must show: how you ran it locally", "--no-loop", "--font-size", "before.mp4"} {
		if !strings.Contains(a, s) {
			t.Errorf("asciinema-record.md missing %q", s)
		}
	}
}

var (
	localReference = regexp.MustCompile(`(?i)(?:/(?:users|home)/[^/\s]+/|[a-z]:\\users\\|[a-z0-9-]+\.(?:corp|internal|local)\b)`)
	assetHost      = regexp.MustCompile(`(?i)https?://([a-z0-9.-]+)`)
)

func nonPortableReference(text string, privateTerms []string) string {
	if match := localReference.FindString(text); match != "" {
		return match
	}
	for _, m := range assetHost.FindAllStringSubmatch(text, -1) {
		switch strings.ToLower(m[1]) {
		case "localhost", "127.0.0.1", "example.com", "example.org", "example.net",
			"github.com", "docs.asciinema.org", "playwright.dev":
		default:
			return m[1]
		}
	}
	lower := strings.ToLower(text)
	for _, term := range privateTerms {
		if term = strings.TrimSpace(term); term != "" && !strings.HasPrefix(term, "#") && strings.Contains(lower, strings.ToLower(term)) {
			return "term from local policy"
		}
	}
	return ""
}

func TestAssetChecksDetectLocalReferencesWithoutPublishingPrivateTerms(t *testing.T) {
	for _, bad := range []string{"/home/user/project", "https://tracker.invalid/ticket", "service.internal", "LOCAL-ONLY"} {
		if nonPortableReference(bad, []string{"", "# ignored", "local-only"}) == "" {
			t.Errorf("missed %q", bad)
		}
	}
}

func TestPublicAssetsStayVendorNeutral(t *testing.T) {
	var privateTerms []string
	// Keep existing CI policies active while installations change names.
	for _, key := range []string{"SIMPLE_FACTORY_PRIVATE_TERMS", "CODING_PIPELINE_PRIVATE_TERMS"} {
		policy := os.Getenv(key)
		if policy == "" {
			continue
		}
		data, err := os.ReadFile(policy)
		if err != nil {
			t.Fatal(err)
		}
		privateTerms = append(privateTerms, strings.Split(string(data), "\n")...)
	}
	type rootFS struct {
		name string
		fsys fs.FS
		dir  string
	}
	for _, root := range []rootFS{
		{"skills", assets.Skills, "skills"},
		{"references", assets.References, "references"},
		{"templates", assets.Templates, "templates"},
		{"eval", assets.Eval, "eval"},
	} {
		err := fs.WalkDir(root.fsys, root.dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := fs.ReadFile(root.fsys, path)
			if err != nil {
				return err
			}
			if match := nonPortableReference(path+"\n"+string(data), privateTerms); match != "" {
				t.Errorf("%s/%s contains non-portable reference: %s", root.name, path, match)
			}
			return nil
		})
		if err != nil {
			t.Errorf("walk %s: %v", root.name, err)
		}
	}
}

func TestPlainLanguageUniversal(t *testing.T) {
	plain, err := fs.ReadFile(assets.References, "references/plain-language.md")
	if err != nil {
		t.Fatal(err)
	}
	p := string(plain)
	for _, s := range []string{"junior engineer", "Everyday words", "Universal rule"} {
		if !strings.Contains(p, s) {
			t.Errorf("plain-language.md missing %q", s)
		}
	}
	orch := readSkill(t, "skills/simple-factory/SKILL.md")
	if !strings.Contains(orch, "plain-language.md") {
		t.Error("orchestrator must require plain-language.md")
	}
	planRef, err := fs.ReadFile(assets.References, "references/plan.md")
	if err != nil {
		t.Fatal(err)
	}
	pr := string(planRef)
	for _, s := range []string{
		"plain-language.md", "Brief", "Diagram", "mermaid", "2–4 short sentences",
		"bug", "feature", "learn", "ship track",
	} {
		if !strings.Contains(pr, s) {
			t.Errorf("plan.md template missing %q", s)
		}
	}
}

func TestUserUpdateFormats(t *testing.T) {
	data, err := fs.ReadFile(assets.References, "references/user-updates.md")
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	for _, s := range []string{
		"## Simple Factory · problem (gate)",
		"## Simple Factory · plan (gate)",
		"## Simple Factory · implement (done)",
		"## Simple Factory · draft PR",
		"pr: <url>",
		"summary:",
		"open-ended",
		"Autonomous mode",
		"Every step update ends with `next:`",
		"what I did:",
		"simple words",
		"plain-language.md",
		"Clickable artifacts",
		"plan: [plan.md]",
		"## Simple Factory · verify (need driver)",
		"Simple Factory · learn (done)",
		"bug | feature | learn",
	} {
		if !strings.Contains(body, s) {
			t.Errorf("user-updates.md missing %q", s)
		}
	}
	pr := readSkill(t, "skills/simple-factory-pr/SKILL.md")
	if !strings.Contains(pr, "pr: <url>") || !strings.Contains(pr, "summary:") {
		t.Error("pr skill must finish with pr: + summary: format")
	}
}

func TestAllPipelineSkillsPresent(t *testing.T) {
	want := []string{
		"simple-factory",
		"simple-factory-context",
		"simple-factory-intake",
		"simple-factory-verify",
		"simple-factory-plan",
		"simple-factory-implement",
		"simple-factory-review",
		"simple-factory-pr",
	}
	for _, name := range want {
		path := "skills/" + name + "/SKILL.md"
		if _, err := fs.Stat(assets.Skills, path); err != nil {
			t.Errorf("missing embedded skill %s: %v", path, err)
		}
	}
}

func TestAllStandardsSkillsPresent(t *testing.T) {
	want := []string{
		"software-principles",
		"software-testing",
		"quality-gates",
		"learn-new-repository",
	}
	for _, name := range want {
		path := "skills/" + name + "/SKILL.md"
		if !strings.HasPrefix(readSkill(t, path), "---\nname: "+name+"\n") {
			t.Errorf("skill name must match installed folder %s", path)
		}
	}
}

func readSkill(t *testing.T, path string) string {
	t.Helper()
	data, err := fs.ReadFile(assets.Skills, path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
