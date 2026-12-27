package eval

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProblemPlanReviewStructure(t *testing.T) {
	goodProblem := "# Summary\n\n**Type:** bug\nAdd should subtract.\n\n# Details\n\nDone when\n- [ ] fixed\n"
	if !problemStructure(goodProblem) {
		t.Fatal("expected good problem structure")
	}
	if problemStructure("just a note") {
		t.Fatal("bad problem should fail structure")
	}
	goodPlan := "## Approach\nx\n## Steps\n1.\n## Tests\n- t\n## Out of scope\n- none\n"
	if !planStructure(goodPlan) {
		t.Fatal("expected good plan structure")
	}
	if !reviewStructure("### Must-fix\nNone\n### Nits\nNone\n### Verdict\napprove\n") {
		t.Fatal("expected good review structure")
	}
	if !standardsStructure("## Standards check\nskills read: software-principles\n") {
		t.Fatal("expected good standards structure")
	}
}

func TestStructureScorersRequireRealNonEmptySections(t *testing.T) {
	// Empty headings must not fool the structure checks.
	emptyPlan := "## Approach\n\n## Steps\n\n## Tests\n\n## Out of scope\n"
	if planStructure(emptyPlan) {
		t.Error("planStructure must reject empty headings")
	}

	// Headings hidden inside fenced code blocks must not count.
	fencedPlan := "```markdown\n## Approach\nx\n## Steps\ny\n## Tests\nz\n## Out of scope\nw\n```\n"
	if planStructure(fencedPlan) {
		t.Error("planStructure must ignore headings inside fenced code blocks")
	}

	goodPlan := "## Approach\nFix Add.\n\n## Steps\n1. Edit calc.go.\n\n## Tests\nRun go test.\n\n## Out of scope\nOther ops.\n"
	if !planStructure(goodPlan) {
		t.Error("planStructure should accept a complete plan")
	}

	if reviewStructure("### Must-fix\n\n### Nits\nNone.\n### Verdict\napprove\n") {
		t.Error("reviewStructure must reject an empty Must-fix section")
	}
	if reviewStructure("### Must-fix\nNone.\n\n### Verdict\napprove\n") {
		t.Error("reviewStructure must reject missing Nits")
	}

	// The Summary must stand on its own.
	if problemStructure("# Summary\nNo type here.\n\n# Details\nDone when tests pass.\n") {
		t.Error("problemStructure must reject Summary without Type")
	}
	if problemStructure("# Summary\n**Type:** bug\n\n# Details\nJust notes.\n") {
		t.Error("problemStructure must reject a type-only Summary")
	}
	if !problemStructure("# Summary\n**Type:** bug\nBroken.\n\n# Details\n- Done when: passes.\n") {
		t.Error("problemStructure should accept a complete problem")
	}

	// Standards check must have a non-empty skills read value under ## Standards check.
	if standardsStructure("## Standards check\nskills read:\nscope: matches plan\n") {
		t.Error("standardsStructure must reject empty skills read")
	}
	if !standardsStructure("## Standards check\nskills read: software-principles\n") {
		t.Error("standardsStructure should accept populated skills read")
	}
}

func TestProblemAcceptsOptionalDetailsButRequiresExactlyOneTypeAndSummaryText(t *testing.T) {
	for _, text := range []string{
		"# Summary\n**Type:** bug\nAdd should subtract.",
		"# Summary\n- **Type**: `feature`\nUse hello instead of hi.\n# Details\nKeep the name.",
		"# Summary\nType: learn\nHow does the check work?",
	} {
		if !problemStructure(text) {
			t.Errorf("rejected valid problem: %q", text)
		}
	}
	for _, text := range []string{
		"# Summary\nType: bug",
		"# Summary\nType: bug\nFix Add.\n# Details\n",
		"# Summary\nType: bug | feature\nFix Add.",
		"# Summary\nType: bug\nType: learn\nFix Add.",
		"# Summary\nType: bug-fix\nFix Add.",
	} {
		if problemStructure(text) {
			t.Errorf("accepted invalid problem: %q", text)
		}
	}
}

func TestReviewAcceptsOnlyExactVerdictsFromTheBrief(t *testing.T) {
	const prefix = "### Must-fix\nNone.\n### Nits\nNone.\n### Verdict\n"
	for _, verdict := range []string{"approve", "request_changes", "`approve`", "`request_changes`"} {
		if !reviewStructure(prefix + verdict + "\n") {
			t.Errorf("rejected verdict %q", verdict)
		}
	}
	for _, verdict := range []string{
		"", "maybe later", "do not approve", "approved", "revise", "reject", "rejected",
		"approve\nrequest_changes", "approve | request_changes", "approve\n### Verdict\nrequest_changes",
	} {
		if reviewStructure(prefix + verdict) {
			t.Errorf("accepted verdict %q", verdict)
		}
	}
}

func TestMustMentionInTree(t *testing.T) {
	dir := t.TempDir()
	kwDir := t.TempDir() // keep keyword file outside the scanned tree
	if err := os.WriteFile(filepath.Join(dir, "calc.go"), []byte("func Add() int { return a - b }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	kw := filepath.Join(kwDir, "must.txt")
	if err := os.WriteFile(kw, []byte("Add\na - b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !mustMentionInTree(dir, kw) {
		t.Fatal("expected must_mention to pass")
	}
	if err := os.WriteFile(kw, []byte("calc.go\nAdd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !mustMentionInTree(dir, kw) {
		t.Fatal("expected path+content must_mention to pass")
	}
	if err := os.WriteFile(kw, []byte("Add\nMISSING_TOKEN\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if mustMentionInTree(dir, kw) {
		t.Fatal("expected must_mention to fail")
	}
	if !mustMentionInTree(dir, filepath.Join(kwDir, "absent.txt")) {
		t.Fatal("missing must_mention file is optional → true")
	}
}

func TestScorePassExpectFail(t *testing.T) {
	checks := map[string]bool{
		"problem_quality":   false,
		"problem_structure": false,
	}
	if !scorePass(checks, []string{"problem_quality", "problem_structure"}) {
		t.Fatal("expected failures should yield pass")
	}
	checks["problem_quality"] = true
	if scorePass(checks, []string{"problem_quality", "problem_structure"}) {
		t.Fatal("unexpected true on an expect_fail check should fail")
	}
}
