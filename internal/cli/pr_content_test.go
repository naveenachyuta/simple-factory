package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/naveenachyuta/simple-factory/internal/state"
)

// commentOnlyTemplate is the shape that shipped an empty PR: headings with only a comment under them.
const commentOnlyTemplate = `## Change Description
<!-- Brief description of your change. -->

## Test Plan
<!-- Describe the tests that were performed. -->
`

var sampleContent = prContent{
	Summary:  "The admin UI shows a table of queued devices. That table should go away.",
	Approach: "Delete the table component and the code that feeds it.",
	Verified: []string{"Gates: `make check` → pass", "Demo: verified. Before: before.png. After: after.png"},
}

func TestFillPRTemplateFillsCommentOnlySections(t *testing.T) {
	got, unfilled, err := fillPRTemplate(commentOnlyTemplate, sampleContent)
	if err != nil {
		t.Fatal(err)
	}
	if len(unfilled) != 0 {
		t.Errorf("unfilled = %v, want none", unfilled)
	}
	for _, want := range []string{
		"## Change Description",
		"The admin UI shows a table of queued devices.",
		"**Approach.** Delete the table component",
		"## Test Plan",
		"- Gates: `make check` → pass",
		"- Demo: verified.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("filled template missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<!--") {
		t.Errorf("the empty-section comments should be replaced by content:\n%s", got)
	}
}

func TestFillPRTemplateRefusesToLeaveASectionEmpty(t *testing.T) {
	_, _, err := fillPRTemplate(commentOnlyTemplate, prContent{})
	if err == nil {
		t.Fatal("a PR with an empty Change Description and Test Plan must be refused")
	}
	for _, want := range []string{"Change Description", "Test Plan"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should name %q: %v", want, err)
		}
	}
}

func TestFillPRTemplateKeepsSectionsTheAuthorFilled(t *testing.T) {
	tmpl := "## Checklist\n- [ ] I read the contributing guide\n\n## Change Description\n<!-- why -->\n"
	got, unfilled, err := fillPRTemplate(tmpl, sampleContent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "- [ ] I read the contributing guide") || len(unfilled) != 0 {
		t.Errorf("a section with real text must stay as it is:\n%s (unfilled %v)", got, unfilled)
	}
}

func TestFillPRTemplateReportsSectionsItDoesNotKnow(t *testing.T) {
	_, unfilled, err := fillPRTemplate("## Rollout\n<!-- how -->\n\n## Change Description\n<!-- why -->\n", sampleContent)
	if err != nil {
		t.Fatal(err)
	}
	if len(unfilled) != 1 || unfilled[0] != "Rollout" {
		t.Errorf("unfilled = %v, want [Rollout]", unfilled)
	}
}

func TestFillPRTemplateLeavesParentHeadingsToTheirChildren(t *testing.T) {
	tmpl := "## Test Plan\n\n### Manual testing\n<!-- steps -->\n"
	got, _, err := fillPRTemplate(tmpl, sampleContent)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(got, "- Gates") != 1 || !strings.Contains(got, "### Manual testing\n\n- Gates") {
		t.Errorf("the child section should be filled, not the parent:\n%s", got)
	}
}

func TestTemplatesAlwaysIncludeTheVerificationReportEvenWithPrefilledTests(t *testing.T) {
	c := prContent{Summary: "A change.", Verified: []string{
		"Verify waived by the user: a documented exception",
		"Gates: `make check` → pass",
		"Demo not done. Could not do full local verification. Only unit tests ran.",
	}}
	for _, tmpl := range []string{
		"## Description\n",
		"## Testing\n- [ ] Run extra checks\n",
		"## Testing\n<!-- results -->\n",
		"## Testing\n### Checklist\n- [ ] keep\n",
	} {
		got, _, err := fillPRTemplate(tmpl, c)
		if err != nil || strings.Count(got, c.testPlan()) != 1 {
			t.Errorf("template %q: report missing or duplicated (%v):\n%s", tmpl, err, got)
		}
		if strings.Contains(tmpl, "- [ ]") && !strings.Contains(got, tmpl) {
			t.Errorf("template checklist was replaced:\n%s", got)
		}
	}
}

func TestTestPlanFallsBackToPlannedTestsWhenNothingWasVerified(t *testing.T) {
	got := prContent{PlannedTests: "- run the unit tests"}.testPlan()
	if !strings.Contains(got, "no verify results were recorded") || !strings.Contains(got, "run the unit tests") {
		t.Errorf("fallback should say the tests were only planned:\n%s", got)
	}
}

func TestMarkdownSectionStopsAtTheNextHeadingOfTheSameLevel(t *testing.T) {
	md := "# Summary\n\n**Type:** feature\n\nThe words.\n\n## Aside\nkept\n\n# Details\n- x\n"
	if got := markdownSection(md, "summary"); !strings.Contains(got, "The words.") || !strings.Contains(got, "kept") || strings.Contains(got, "- x") {
		t.Errorf("section = %q", got)
	}
	if got := dropTypeLine(markdownSection(md, "summary")); strings.Contains(got, "Type") || !strings.HasPrefix(got, "The words.") {
		t.Errorf("type line should be dropped: %q", got)
	}
	if got := markdownSection(md, "missing"); got != "" {
		t.Errorf("a missing heading should give an empty section, got %q", got)
	}
}

func TestTailWriterKeepsOnlyTheLastLines(t *testing.T) {
	w := &tailWriter{max: 2}
	_, _ = w.Write([]byte("a\nb\nc\nd"))
	_, _ = w.Write([]byte("e\nf"))
	// Complete lines are a, b, c, de. Only the last two are kept, plus the unfinished "f".
	if got := w.String(); got != "c\nde\nf" {
		t.Errorf("tail = %q, want %q", got, "c\nde\nf")
	}
}

// A PR whose local run could not be done must say so in its test plan, and name the tests that ran.
func TestPRTestPlanSaysWhenFullVerificationWasNotDone(t *testing.T) {
	run, err := state.CreateRun(t.TempDir(), "slug-1", "source", "")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"problem.md":               "# Summary\n\n**Type:** feature\n\nAdd the thing.\n",
		"plan.md":                  "# Approach\n\nAdd it.\n",
		state.VerifyGatesFile:      "mode: gates\ncommand: make check\nexit: 0\nresult: pass\n",
		state.VerifyAcceptanceFile: "- [pass] the thing exists: ran the unit tests\n",
		state.VerifyDemoFile:       "result: blocked\nreason: the bring-up fails at the database migration\n",
		state.VerifyFallbackFile:   "- [pass] unit: make check\n- [pass] integration: make test-integration\n- [not present] smoke: the Makefile has no smoke target\n",
	}
	for name, body := range files {
		if err := os.WriteFile(run.Path(name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	filled, _, err := fillPRTemplate(commentOnlyTemplate, loadPRContent(run))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Could not do full local verification (the bring-up fails at the database migration)",
		"Only unit, integration and smoke tests were run",
		"integration pass (make test-integration)",
		"smoke not present (the Makefile has no smoke target)",
	} {
		if !strings.Contains(filled, want) {
			t.Errorf("PR test plan missing %q:\n%s", want, filled)
		}
	}
}

func TestPRTitleFollowsTheProblemType(t *testing.T) {
	cases := map[string]string{
		"# Summary\n\n**Type:** feature\n\nAdd it.\n": "feat: add-export",
		"# Summary\n\n**Type:** bug\n\nBroken.\n":     "fix: add-export",
		"# Summary\n\nNo type line.\n":                "fix: add-export",
	}
	for problem, want := range cases {
		run, err := state.CreateRun(t.TempDir(), "add-export", "u", "")
		if err != nil {
			t.Fatal(err)
		}
		mustWrite(t, run.Path("problem.md"), problem)
		if got := prTitle(run); got != want {
			t.Errorf("problem %q: title %q, want %q", problem, got, want)
		}
	}
}

func TestMarkdownSectionAndTemplateIgnoreHeadingsInsideFencedCodeBlocks(t *testing.T) {
	md := "## Approach\nRun the script:\n```bash\n# install deps\nmake deps\n```\nThen restart.\n\n## Tests\nRun go test.\n"
	got := markdownSection(md, "approach")
	if !strings.Contains(got, "# install deps") || !strings.Contains(got, "Then restart.") {
		t.Fatalf("markdownSection truncated at comment inside fenced code block:\n%s", got)
	}

	tmpl := "## Examples\n```bash\n# Change Description\necho hi\n```\n\n## Change Description\n<!-- fill me -->\n"
	filled, _, err := fillPRTemplate(tmpl, sampleContent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(filled, "# Change Description\necho hi") {
		t.Fatalf("fenced code block comment was altered:\n%s", filled)
	}
	if !strings.Contains(filled, "The admin UI shows a table of queued devices.") {
		t.Fatalf("real Change Description section was not filled:\n%s", filled)
	}
}

func TestShortRunsOfBackticksOrTildesDoNotHideHeadings(t *testing.T) {
	for _, line := range []string{"~100 requests", "~~obsolete~~", "`unfinished", "  ``example"} {
		md := "# Summary\n" + line + "\n# Details\nprivate\n"
		if got := markdownSection(md, "summary"); got != strings.TrimSpace(line) {
			t.Errorf("summary after %q: %q", line, got)
		}
		got, _, err := fillPRTemplate(line+"\n## Description\n", sampleContent)
		if err != nil || !strings.Contains(got, sampleContent.Summary) {
			t.Errorf("description hidden after %q (%v):\n%s", line, err, got)
		}
	}
}
