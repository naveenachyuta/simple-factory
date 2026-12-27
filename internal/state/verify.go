package state

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Names of the artifacts the verify lane writes into a run folder.
const (
	VerifyGatesFile       = "verify-gates.md"
	VerifyAcceptanceFile  = "verify-acceptance.md"
	VerifyDemoFile        = "verify-demo.md"
	VerifyReproBeforeFile = "verify-repro-before.md"
	VerifyReproAfterFile  = "verify-repro-after.md"
	VerifyFallbackFile    = "verify-fallback.md"
	VerifyWaiverFile      = "verify-waiver.md"
)

var (
	problemTypeLine = regexp.MustCompile("(?im)^\\s*[-* ]*\\*{0,2}type(?:\\*{0,2}:|:\\*{0,2})\\s*`?([a-z]+)`?")
	acceptanceItem  = regexp.MustCompile(`(?im)^\s*[-*]\s*\[(pass|fail|untested)\]`)
	// [ \t] rather than \s, so a line with an empty note cannot take the next line as its note.
	fallbackItem = regexp.MustCompile(`(?im)^[ \t]*[-*][ \t]*\[(pass|fail|not present)\][ \t]*(unit|integration|smoke)[ \t]*:[ \t]*(.*)$`)
)

// fallbackKinds are the test runs that stand in for the local run, in the order a reviewer reads them.
var fallbackKinds = []string{"unit", "integration", "smoke"}

// ProblemType returns the Type from problem.md ("bug", "feature", ...) in lower case,
// or "" when problem.md is missing or has no Type line.
func (r *Run) ProblemType() string {
	data, err := os.ReadFile(r.Path("problem.md"))
	if err != nil {
		return ""
	}
	m := problemTypeLine.FindStringSubmatch(string(data))
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1])
}

// VerifyProblems lists what is still missing before the code gate may be submitted.
// Every change that ships must be verified, so the checks run for bugs and features alike:
//
//   - gates: verify-gates.md (written by `simple-factory check`) says result: pass
//   - acceptance: verify-acceptance.md lists the done-when items and all are pass
//   - proof it works: a bug needs repro-after "fixed"; anything else needs verify-demo.md with
//     an after, and a before when one makes sense
//   - when the local run could not be made to work, the proof is blocked: the file says why,
//     and verify-fallback.md lists the unit, integration and smoke tests that ran instead
//
// A verify-waiver.md (written by `submit code --waive-verify`) clears all of them.
// The result is empty when nothing is missing.
func (r *Run) VerifyProblems() []string {
	if r.hasBody(VerifyWaiverFile) {
		if r.Meta.Autonomous {
			return []string{VerifyWaiverFile + " is not allowed on autonomous runs: delete it and record the tests fallback in " + VerifyFallbackFile}
		}
		if r.field(VerifyWaiverFile, "reason") == "" {
			return []string{VerifyWaiverFile + " has no `reason:` line: rerun `simple-factory submit code --waive-verify \"<reason>\"`"}
		}
		return nil
	}
	var problems []string
	problems = append(problems, r.gatesProblems()...)
	problems = append(problems, r.acceptanceProblems()...)
	if r.Meta.FastLane {
		return problems // repro and demo are skipped on purpose; gates and acceptance are the proof
	}
	if r.ProblemType() == "bug" {
		problems = append(problems, r.bugProofProblems()...)
	} else {
		problems = append(problems, r.demoProblems()...)
	}
	return problems
}

// verifyGate is the check Submit runs for the code gate. Runs started with lanes.verify off
// are not held to it (Meta.VerifyRequired is recorded at start, like Autonomous).
func (r *Run) verifyGate() error {
	if !r.Meta.VerifyRequired {
		return nil
	}
	problems := r.VerifyProblems()
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("verify is not done, so code cannot be submitted:\n  - %s\n"+
		"follow simple-factory-verify; if the user agrees to ship without this proof, rerun with --waive-verify \"<reason>\"",
		strings.Join(problems, "\n  - "))
}

func (r *Run) gatesProblems() []string {
	if !r.hasBody(VerifyGatesFile) {
		return []string{VerifyGatesFile + " is missing: run `simple-factory check`, which writes it"}
	}
	switch res := strings.ToLower(r.field(VerifyGatesFile, "result")); res {
	case "pass":
		return r.staleGatesProblems()
	case "":
		return []string{VerifyGatesFile + " has no `result:` line: run `simple-factory check` again"}
	default:
		return []string{fmt.Sprintf("%s says result: %s: fix the failures and run `simple-factory check` again", VerifyGatesFile, res)}
	}
}

// staleGatesProblems refuses a passing check that ran on other code than the code now in the
// checkout, so an edit made after `simple-factory check` cannot ship on its old result.
func (r *Run) staleGatesProblems() []string {
	checked := r.field(VerifyGatesFile, "tree")
	if checked == "" {
		return []string{VerifyGatesFile + " does not say which code it checked: run `simple-factory check` again"}
	}
	now, err := r.CodeTree()
	if err != nil {
		return []string{fmt.Sprintf("cannot tell whether the code changed since `simple-factory check` ran: %v", err)}
	}
	if now != checked {
		return []string{"the code changed after `simple-factory check` ran, so its pass no longer counts: run `simple-factory check` again"}
	}
	return nil
}

func (r *Run) acceptanceProblems() []string {
	if !r.hasBody(VerifyAcceptanceFile) {
		return []string{VerifyAcceptanceFile + " is missing: list each done-when item as `- [pass] item: evidence`"}
	}
	pass, fail, untested := r.acceptanceCounts()
	var problems []string
	if pass+fail+untested == 0 {
		problems = append(problems, VerifyAcceptanceFile+" has no items: write each as `- [pass] item: evidence` (or fail / untested)")
	}
	if fail > 0 {
		problems = append(problems, fmt.Sprintf("%s has %d failed item(s): the change does not meet its done-when", VerifyAcceptanceFile, fail))
	}
	if untested > 0 {
		problems = append(problems, fmt.Sprintf("%s has %d untested item(s): test them or ask the user to waive", VerifyAcceptanceFile, untested))
	}
	return problems
}

// bugProofProblems: a bug is proven fixed by the same driver after the fix. When no local driver
// exists and the user chose to skip, repro-before says blocked and tests (gates) are the proof.
func (r *Run) bugProofProblems() []string {
	if !r.hasBody(VerifyReproBeforeFile) {
		return []string{VerifyReproBeforeFile + " is missing: reproduce the bug before the fix, or write it with `result: blocked` and why"}
	}
	before := strings.ToLower(r.field(VerifyReproBeforeFile, "result"))
	switch before {
	case "reproduced", "not_reproduced", "blocked":
		// valid before result
	case "":
		return []string{VerifyReproBeforeFile + " has no `result:` line: use `result: reproduced`, `not_reproduced`, or `blocked`"}
	default:
		return []string{fmt.Sprintf("%s has result: %s: use `reproduced`, `not_reproduced`, or `blocked`", VerifyReproBeforeFile, before)}
	}
	after := strings.ToLower(r.field(VerifyReproAfterFile, "result"))
	switch {
	case after == "fixed":
		return nil
	case before == "blocked":
		return r.blockedProblems(VerifyReproBeforeFile)
	case !r.hasBody(VerifyReproAfterFile):
		return []string{VerifyReproAfterFile + " is missing: run the same driver after the fix"}
	default:
		return []string{fmt.Sprintf("%s says result: %s: the bug is not shown fixed", VerifyReproAfterFile, after)}
	}
}

// demoProblems: anything that is not a bug is shown working with a demo. The after is always
// required. The before is required too, either as evidence or as "n/a" with the reason it makes
// no sense (for example, something brand new has no before).
func (r *Run) demoProblems() []string {
	if !r.hasBody(VerifyDemoFile) {
		return []string{VerifyDemoFile + " is missing: show the change working (after, and before when it changes something that exists today)"}
	}
	switch res := strings.ToLower(r.field(VerifyDemoFile, "result")); res {
	case "verified":
		var problems []string
		if r.field(VerifyDemoFile, "after") == "" {
			problems = append(problems, VerifyDemoFile+" has no `after:` line: say what you ran and saw on the changed code")
		}
		if !beforeDecided(r.field(VerifyDemoFile, "before")) {
			problems = append(problems, VerifyDemoFile+" has no `before:` line: give the before evidence, or `n/a: <why there is no before>`")
		}
		return problems
	case "blocked":
		return r.blockedProblems(VerifyDemoFile)
	case "":
		return []string{VerifyDemoFile + " has no `result:` line: use `result: verified` or `result: blocked`"}
	default:
		return []string{fmt.Sprintf("%s has result: %s: use `verified` or `blocked`", VerifyDemoFile, res)}
	}
}

// blockedProblems applies when the local run could not be done, whether for a demo or a repro. The
// file must say why, and the proof falls back to the repo's own tests, which must be recorded.
func (r *Run) blockedProblems(file string) []string {
	var problems []string
	if r.field(file, "reason") == "" {
		problems = append(problems, file+" is blocked with no `reason:` line: say what was tried and where it failed")
	}
	return append(problems, r.fallbackProblems()...)
}

// fallbackProblems checks verify-fallback.md. Unit must pass, since it is the check command.
// Integration and smoke must each pass, or be "not present" with the reason the repo has none.
func (r *Run) fallbackProblems() []string {
	if !r.hasBody(VerifyFallbackFile) {
		return []string{VerifyFallbackFile + " is missing: the local run could not be made to work, so list the unit, integration and smoke tests that ran instead, one line each: `- [pass] integration: <command>` or `- [not present] smoke: <why the repo has none>`"}
	}
	runs := r.fallbackRuns()
	var problems []string
	for _, kind := range fallbackKinds {
		run, ok := runs[kind]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("%s has no %s line: write `- [pass] %s: <command>` or `- [not present] %s: <why>`", VerifyFallbackFile, kind, kind, kind))
		case run.status == "fail":
			problems = append(problems, fmt.Sprintf("%s says %s failed: fix it and run it again", VerifyFallbackFile, kind))
		case kind == "unit" && run.status != "pass":
			problems = append(problems, VerifyFallbackFile+" says unit is not pass: the unit tests are the check command and must pass")
		case run.status == "not present" && run.note == "":
			problems = append(problems, fmt.Sprintf("%s says %s is not present without a reason", VerifyFallbackFile, kind))
		case run.status == "pass" && run.note == "":
			problems = append(problems, fmt.Sprintf("%s says %s passed but names no command", VerifyFallbackFile, kind))
		}
	}
	return problems
}

type fallbackRun struct {
	status string // pass, fail or not present
	note   string // the command that ran, or the reason it does not exist
}

// fallbackRuns reads verify-fallback.md. A kind with no line is absent from the map.
func (r *Run) fallbackRuns() map[string]fallbackRun {
	runs := map[string]fallbackRun{}
	data, err := os.ReadFile(r.Path(VerifyFallbackFile))
	if err != nil {
		return runs
	}
	for _, m := range fallbackItem.FindAllStringSubmatch(string(data), -1) {
		runs[strings.ToLower(m[2])] = fallbackRun{
			status: strings.ToLower(m[1]),
			note:   strings.Trim(strings.TrimSpace(m[3]), "`"),
		}
	}
	return runs
}

// fallbackStatement is the sentence the code gate and the PR test plan use when the local run could
// not be done. It says so in plain words, then lists what ran instead.
func (r *Run) fallbackStatement(reason string) string {
	var b strings.Builder
	b.WriteString("Could not do full local verification")
	if reason != "" {
		b.WriteString(" (" + reason + ")")
	}
	b.WriteString(". Only unit, integration and smoke tests were run: ")
	runs := r.fallbackRuns()
	var parts []string
	for _, kind := range fallbackKinds {
		run, ok := runs[kind]
		switch {
		case !ok:
			parts = append(parts, kind+" not recorded")
		case run.note == "":
			parts = append(parts, kind+" "+run.status)
		default:
			parts = append(parts, fmt.Sprintf("%s %s (%s)", kind, run.status, run.note))
		}
	}
	b.WriteString(strings.Join(parts, "; ") + ".")
	return b.String()
}

// beforeDecided is true when the before line holds evidence, or "n/a" plus a reason.
func beforeDecided(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	if strings.HasPrefix(strings.ToLower(v), "n/a") {
		return strings.Trim(v[len("n/a"):], " -—–:") != ""
	}
	return true
}

// VerifyReport describes the verify results as short markdown bullets. The code gate update and
// the PR test plan both use it, so what the user approves is what the reviewer reads.
func (r *Run) VerifyReport() []string {
	var out []string
	if r.hasBody(VerifyWaiverFile) {
		out = append(out, "Verify waived by the user: "+r.field(VerifyWaiverFile, "reason"))
	}
	if r.hasBody(VerifyGatesFile) {
		out = append(out, fmt.Sprintf("Gates: `%s` → %s", r.field(VerifyGatesFile, "command"), orNone(r.field(VerifyGatesFile, "result"))))
	}
	if r.hasBody(VerifyAcceptanceFile) {
		pass, fail, untested := r.acceptanceCounts()
		line := fmt.Sprintf("Acceptance: %d of %d done-when items pass", pass, pass+fail+untested)
		if fail+untested > 0 {
			line += fmt.Sprintf(" (%d failed, %d untested)", fail, untested)
		}
		out = append(out, line)
	}
	if r.hasBody(VerifyDemoFile) {
		if strings.EqualFold(r.field(VerifyDemoFile, "result"), "blocked") {
			out = append(out, "Demo not done. "+r.fallbackStatement(r.field(VerifyDemoFile, "reason")))
		} else {
			out = append(out, fmt.Sprintf("Demo: %s. Before: %s. After: %s",
				orNone(r.field(VerifyDemoFile, "result")), orNone(r.field(VerifyDemoFile, "before")), orNone(r.field(VerifyDemoFile, "after"))))
		}
	}
	if r.hasBody(VerifyReproBeforeFile) {
		if strings.EqualFold(r.field(VerifyReproBeforeFile, "result"), "blocked") {
			out = append(out, "Repro before the fix not done. "+r.fallbackStatement(r.field(VerifyReproBeforeFile, "reason")))
		} else {
			out = append(out, "Repro before the fix: "+orNone(r.field(VerifyReproBeforeFile, "result")))
		}
	}
	if r.hasBody(VerifyReproAfterFile) {
		out = append(out, "Repro after the fix: "+orNone(r.field(VerifyReproAfterFile, "result")))
	}
	return out
}

func orNone(s string) string {
	if s == "" {
		return "none recorded"
	}
	return s
}

func (r *Run) acceptanceCounts() (pass, fail, untested int) {
	data, err := os.ReadFile(r.Path(VerifyAcceptanceFile))
	if err != nil {
		return 0, 0, 0
	}
	for _, m := range acceptanceItem.FindAllStringSubmatch(string(data), -1) {
		switch strings.ToLower(m[1]) {
		case "pass":
			pass++
		case "fail":
			fail++
		case "untested":
			untested++
		}
	}
	return pass, fail, untested
}

func (r *Run) hasBody(name string) bool {
	return r.HasArtifact(name)
}

// field returns the value of the first "key: value" line in an artifact, or "" when the file or
// the line is missing. Keys match without case, and bullets, bold and backticks are ignored.
func (r *Run) field(file, key string) string {
	data, err := os.ReadFile(r.Path(file))
	if err != nil {
		return ""
	}
	return fieldValue(string(data), key)
}

func fieldValue(body, key string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimLeft(strings.TrimSpace(line), "-* ")
		k, v, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(strings.Trim(k, "* `"), key) {
			continue
		}
		return strings.Trim(strings.TrimSpace(v), "* `")
	}
	return ""
}
