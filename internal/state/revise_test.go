package state

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewRevisionArchivesOldProofAndKeepsThePlanAndBeforeEvidence(t *testing.T) {
	r := runReadyForCode(t, "bug", true)
	r.Meta.Branch, r.Meta.BaseBranch, r.Meta.WorktreePath = "fix", "main", t.TempDir()
	mustWrite(t, r.Path(VerifyReproBeforeFile), reproReproduced)
	mustWrite(t, r.Path("evidence/before.png"), "before")
	mustWrite(t, r.Path("evidence/pw-before/log"), "before log")
	mustWrite(t, r.Path(VerifyGatesFile), gatesPass)
	mustWrite(t, r.Path(VerifyAcceptanceFile), acceptanceOK)
	mustWrite(t, r.Path(VerifyReproAfterFile), "result: fixed\n")
	if err := r.Submit("code"); err != nil {
		t.Fatal(err)
	}
	if err := r.Approve("code", ApprovalUser); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, r.Path("review.md"), "fix this")
	if err := r.Submit("review"); err != nil {
		t.Fatal(err)
	}
	// All superseded artifacts must leave the active run, even if unused in this lane.
	mustWrite(t, r.Path("approvals/review.json"), "{}")
	mustWrite(t, r.Path(VerifyDemoFile), demoVerified)
	mustWrite(t, r.Path(VerifyFallbackFile), fallbackAll)
	mustWrite(t, r.Path("evidence/after.mp4"), "old recording")
	mustWrite(t, r.Path("evidence/pw-after/log"), "old log")
	if err := r.Revise("review"); err != nil {
		t.Fatal(err)
	}
	r, err := LoadRun(r.Root, r.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if m := r.Meta; m.Status != PlanApproved || m.SubmittedTree != "" || m.Branch != "fix" ||
		m.BaseBranch != "main" || m.WorktreePath == "" || !m.VerifyRequired {
		t.Fatalf("revised run: %+v", m)
	}
	for _, name := range []string{"problem.md", "plan.md", "approvals/problem.json", "approvals/plan.json",
		VerifyReproBeforeFile, "evidence/before.png", "evidence/pw-before/log"} {
		if !r.HasArtifact(name) {
			t.Errorf("lost %s", name)
		}
	}
	archives, err := os.ReadDir(r.Path("revisions"))
	if err != nil || len(archives) != 1 {
		t.Fatalf("archives = %v, err = %v", archives, err)
	}
	for _, name := range []string{"standards-check.md", "review.md", "approvals/code.json", "approvals/review.json",
		VerifyGatesFile, VerifyAcceptanceFile, VerifyReproAfterFile, VerifyDemoFile, VerifyFallbackFile,
		"evidence/after.mp4", "evidence/pw-after/log"} {
		if r.HasArtifact(name) || !r.HasArtifact(filepath.Join("revisions", archives[0].Name(), name)) {
			t.Errorf("%s should only be in the archive", name)
		}
	}
	if err := r.Submit("code"); err == nil || !strings.Contains(err.Error(), "standards-check.md") {
		t.Fatalf("resubmission must require fresh standards: %v", err)
	}
	mustWrite(t, r.Path("standards-check.md"), "new standards")
	if err := r.Submit("code"); err == nil || !strings.Contains(err.Error(), VerifyGatesFile) {
		t.Fatalf("resubmission must require a new check: %v", err)
	}
}

func TestRevisingFastLaneCodeRetiresTheWaiverAndKeepsTheLane(t *testing.T) {
	r := fastRunAtProblemGate(t, false)
	if err := r.ApproveProblemFast(ApprovalUser); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, r.Path("standards-check.md"), "standards")
	if err := r.SubmitCodeWithWaiver("docs only"); err != nil {
		t.Fatal(err)
	}
	if err := r.Revise("code"); err != nil {
		t.Fatal(err)
	}
	if !r.Meta.FastLane || r.Meta.Status != PlanApproved || r.HasArtifact(VerifyWaiverFile) {
		t.Fatalf("fast lane must survive but not its waiver: %+v", r.Meta)
	}
	mustWrite(t, r.Path("standards-check.md"), "fresh standards")
	if err := r.Submit("code"); err == nil || !strings.Contains(err.Error(), VerifyGatesFile) {
		t.Fatalf("waiver must not carry over: %v", err)
	}
}

func TestReviseOnlyAcceptsTheMatchingCodeOrReviewDraft(t *testing.T) {
	r := runReadyForCode(t, "bug", false)
	for _, status := range []Status{Sourced, ProblemDraft, ProblemApproved, PlanDraft, PlanApproved, CodeDraft,
		CodeApproved, ReviewDraft, ReviewApproved, Rejected, PROpened} {
		for _, gate := range []string{"problem", "plan", "code", "review", "other"} {
			if (gate == "code" && status == CodeDraft) || (gate == "review" && status == ReviewDraft) {
				continue
			}
			r.Meta.Status = status
			if err := r.Revise(gate); err == nil || r.Meta.Status != status || !r.HasArtifact("standards-check.md") {
				t.Fatalf("revise %s from %s changed the run: status %s, err %v", gate, status, r.Meta.Status, err)
			}
		}
	}
}

func TestFailedRevisionRestoresTheDraftAndItsProof(t *testing.T) {
	r := runReadyForCode(t, "feature", true)
	if err := r.SubmitCodeWithWaiver("docs only"); err != nil {
		t.Fatal(err)
	}
	// Force the final metadata rename to fail after the artifacts were moved.
	if err := os.Rename(r.Path("meta.json"), r.Path("saved.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(r.Path("meta.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := r.Revise("code"); err == nil {
		t.Fatal("expected save to fail")
	}
	if r.Meta.Status != CodeDraft || r.Meta.SubmittedTree != checkedTree ||
		!r.HasArtifact("standards-check.md") || !r.HasArtifact(VerifyWaiverFile) {
		t.Fatalf("failed revision lost the draft: %+v", r.Meta)
	}
}

func TestTheCodeGatePinsEvenWaivedAndDisabledVerificationToTheSubmittedTree(t *testing.T) {
	for _, waiver := range []bool{false, true} {
		r := runReadyForCode(t, "feature", waiver)
		var err error
		if waiver {
			err = r.SubmitCodeWithWaiver("docs only")
		} else {
			err = r.Submit("code")
		}
		if err != nil {
			t.Fatal(err)
		}
		codeNowIs(t, "changed", nil)
		if err := r.Approve("code", ApprovalUser); err == nil || !strings.Contains(err.Error(), "revise code") {
			t.Fatalf("approved changed code (waiver %t): %v", waiver, err)
		}
		if r.Meta.Status != CodeDraft || r.HasArtifact("approvals/code.json") {
			t.Fatal("a refused approval must leave the draft untouched")
		}
		codeNowIs(t, checkedTree, nil)
	}
}

func TestSnapshotErrorsBlockSubmissionInACheckoutButNotStandaloneRuns(t *testing.T) {
	r := runReadyForCode(t, "feature", false)
	codeNowIs(t, "", errors.New("index unreadable"))
	mustWrite(t, filepath.Join(r.Root, ".git"), "gitdir: missing")
	if err := r.SubmitCodeWithWaiver("docs only"); err == nil || r.HasArtifact(VerifyWaiverFile) {
		t.Fatalf("failed snapshot must not record a waiver: %v", err)
	}
	if err := r.Submit("code"); err == nil || r.Meta.Status != PlanApproved {
		t.Fatalf("failed snapshot must not advance the gate: %v", err)
	}
	standalone := runReadyForCode(t, "bug", false)
	if err := standalone.Submit("code"); err != nil {
		t.Fatal(err)
	}
	if err := standalone.Approve("code", ApprovalUser); err != nil {
		t.Fatal(err)
	}
}
