// Package state is the pipeline's state machine: the status of a run, the gates that move it
// forward, and the files under .simple-factory/conversations/<slug>/ that record both.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
	"github.com/naveenachyuta/simple-factory/internal/version"
)

type Status string

const (
	Sourced         Status = "sourced"
	ProblemDraft    Status = "problem_draft"
	ProblemApproved Status = "problem_approved"
	PlanDraft       Status = "plan_draft"
	PlanApproved    Status = "plan_approved"
	CodeDraft       Status = "code_draft"
	CodeApproved    Status = "code_approved"
	ReviewDraft     Status = "review_draft"
	ReviewApproved  Status = "review_approved"
	PROpened        Status = "pr_opened"
	Rejected        Status = "rejected"
)

// Phase says in a few words which stage of the pipeline a run in this status is in, for logs.
func (s Status) Phase() string {
	switch s {
	case Sourced:
		return "problem phase: writing the problem statement"
	case ProblemDraft:
		return "problem phase: waiting for approval"
	case ProblemApproved:
		return "planning phase: writing the plan"
	case PlanDraft:
		return "planning phase: waiting for approval"
	case PlanApproved:
		return "implement phase: coding and verifying"
	case CodeDraft:
		return "implement phase: waiting for approval"
	case CodeApproved:
		return "review phase: reviewing the change"
	case ReviewDraft:
		return "review phase: waiting for approval"
	case ReviewApproved:
		return "PR phase: opening the draft PR"
	case PROpened:
		return "done: draft PR opened"
	case Rejected:
		return "stopped: rejected"
	default:
		return "unknown status " + string(s)
	}
}

type Meta struct {
	Slug           string    `json:"slug"`
	Status         Status    `json:"status"`
	SourceURL      string    `json:"source_url"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	BaseRef        string    `json:"base_ref,omitempty"`
	BaseBranch     string    `json:"base_branch,omitempty"`
	TargetRepo     string    `json:"target_repo,omitempty"`
	PRURL          string    `json:"pr_url,omitempty"`
	PublishedSHA   string    `json:"published_sha,omitempty"`
	PublishPending bool      `json:"publish_pending,omitempty"`
	RejectReason   string    `json:"reject_reason,omitempty"`
	// Autonomous skips human Approve/Revise/Stop; agent uses --agent-judgment.
	Autonomous bool `json:"autonomous,omitempty"`
	// WorktreePath is an absolute git worktree used for implement → PR when lanes.worktree.
	WorktreePath string `json:"worktree_path,omitempty"`
	// Branch is the ship branch ({user}/simple-factory/{slug}), set when the worktree is created.
	Branch string `json:"branch,omitempty"`
	// SubmittedTree pins both approvals to the code submitted, independently of later checks.
	SubmittedTree string `json:"submitted_tree,omitempty"`
	// VerifyRequired is lanes.verify at start. When true, submit code is refused until the verify
	// artifacts exist (see VerifyProblems). Runs started before this field existed stay unchecked.
	VerifyRequired bool `json:"verify_required,omitempty"`
	// FastLane is set when the user, at the problem gate, chose to skip repro, context, plan and
	// review for a simple change. It is never set on autonomous runs.
	FastLane bool `json:"fast_lane,omitempty"`
}

// ApprovalMode records how a gate was advanced.
type ApprovalMode string

const (
	ApprovalUser  ApprovalMode = "user"  // --user-said-yes
	ApprovalAgent ApprovalMode = "agent" // --agent-judgment (autonomous runs only)
)

type Metrics struct {
	PipelineVersion string            `json:"pipeline_version"`
	StageStarted    map[string]string `json:"stage_started,omitempty"`
	Revisions       map[string]int    `json:"revisions,omitempty"`
	IllegalAttempts int               `json:"illegal_attempts"`
	CheckPassFirst  *bool             `json:"check_pass_first,omitempty"`
	PROpened        bool              `json:"pr_opened"`
}

type Run struct {
	Root string
	Slug string
	Dir  string
	Meta Meta
}

// ConversationsDir holds per-run folders (Slack/GitHub history) under .simple-factory/.
const ConversationsDir = "conversations"

func PipelineDir(repoRoot string) string {
	return filepath.Join(repoRoot, ".simple-factory")
}

func ConversationsRoot(repoRoot string) string {
	return filepath.Join(PipelineDir(repoRoot), ConversationsDir)
}

func RunDir(repoRoot, slug string) string {
	return filepath.Join(ConversationsRoot(repoRoot), slug)
}

// legacyRunDir is the pre-conversations/ layout (slug directly under .simple-factory/).
func legacyRunDir(repoRoot, slug string) string {
	return filepath.Join(PipelineDir(repoRoot), slug)
}

// ValidSlug refuses a slug that would not stay a single folder name under conversations/.
func ValidSlug(slug string) error {
	if slug == "" || strings.HasPrefix(slug, ".") || strings.ContainsAny(slug, `/\`) {
		return fmt.Errorf("invalid run name %q: use a plain folder name with no slashes or leading dot", slug)
	}
	return nil
}

func LoadRun(repoRoot, slug string) (*Run, error) {
	if err := ValidSlug(slug); err != nil {
		return nil, err
	}
	dir := RunDir(repoRoot, slug)
	metaPath := filepath.Join(dir, "meta.json")
	data, err := os.ReadFile(metaPath)
	if err != nil {
		// Prefer new layout; fall back so in-flight root-level runs still work.
		legacy := legacyRunDir(repoRoot, slug)
		data, err = os.ReadFile(filepath.Join(legacy, "meta.json"))
		if err != nil {
			return nil, fmt.Errorf("load meta: %w", err)
		}
		dir = legacy
	}
	var meta Meta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("parse meta: %w", err)
	}
	return &Run{Root: repoRoot, Slug: slug, Dir: dir, Meta: meta}, nil
}

// ListSlugs returns conversation slugs (new layout first, then any legacy root-level runs).
func ListSlugs(repoRoot string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	addFrom := func(parent string) {
		entries, err := os.ReadDir(parent)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			name := e.Name()
			if parent == PipelineDir(repoRoot) && isPipelineInfraDir(name) {
				continue
			}
			if _, err := os.Stat(filepath.Join(parent, name, "meta.json")); err != nil {
				continue
			}
			if seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	addFrom(ConversationsRoot(repoRoot))
	addFrom(PipelineDir(repoRoot))
	return out, nil
}

func LatestSlug(repoRoot string) (string, error) {
	slugs, err := ListSlugs(repoRoot)
	if err != nil {
		return "", err
	}
	var bestSlug string
	var bestTime time.Time
	for _, slug := range slugs {
		r, err := LoadRun(repoRoot, slug)
		if err != nil {
			continue
		}
		if r.Meta.UpdatedAt.After(bestTime) {
			bestTime = r.Meta.UpdatedAt
			bestSlug = slug
		}
	}
	if bestSlug == "" {
		return "", fmt.Errorf("no pipeline conversations in %s", ConversationsRoot(repoRoot))
	}
	return bestSlug, nil
}

func isPipelineInfraDir(name string) bool {
	switch name {
	case ConversationsDir, "references", "adapters":
		return true
	default:
		return false
	}
}

func (r *Run) Save() error {
	r.Meta.UpdatedAt = time.Now().UTC()
	if err := os.MkdirAll(r.Dir, 0o755); err != nil {
		return err
	}
	return writeJSON(filepath.Join(r.Dir, "meta.json"), r.Meta)
}

func (r *Run) Path(name string) string {
	return filepath.Join(r.Dir, name)
}

// WorkDir never falls back to an unrelated checkout if the run's worktree disappears.
func (r *Run) WorkDir() string {
	if r.Meta.WorktreePath != "" {
		return r.Meta.WorktreePath
	}
	return r.Root
}

// CodeTree identifies the code the run would ship as it is now (see repoutil.WorkTreeHash). The
// pipeline's own folder is left out, so writing artifacts does not count as changing the code.
func (r *Run) CodeTree() (string, error) {
	return workTreeHash(r.WorkDir(), ".simple-factory")
}

// workTreeHash is a variable so tests can stand in for git.
var workTreeHash = repoutil.WorkTreeHash

func (r *Run) HasArtifact(name string) bool {
	st, err := os.Stat(r.Path(name))
	return err == nil && st.Size() > 0
}

func CreateRun(repoRoot, slug, sourceURL, baseRef string) (*Run, error) {
	if err := ValidSlug(slug); err != nil {
		return nil, err
	}
	dir := RunDir(repoRoot, slug)
	if err := os.MkdirAll(filepath.Join(dir, "approvals"), 0o755); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	r := &Run{
		Root: repoRoot,
		Slug: slug,
		Dir:  dir,
		Meta: Meta{
			Slug:      slug,
			Status:    Sourced,
			SourceURL: sourceURL,
			CreatedAt: now,
			UpdatedAt: now,
			BaseRef:   baseRef,
		},
	}
	if err := r.Save(); err != nil {
		return nil, err
	}
	m := Metrics{
		PipelineVersion: version.Get(),
		StageStarted:    map[string]string{"sourced": now.Format(time.RFC3339)},
		Revisions:       map[string]int{},
	}
	if err := writeJSON(r.Path("metrics.json"), m); err != nil {
		return nil, err
	}
	return r, nil
}

// writeJSON replaces the file in one step (write a temporary file, then rename), so a crash or a
// second process reading at the same moment never sees half a file.
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once the rename has happened
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

type transition struct {
	from     Status
	to       Status
	artifact string
}

var submitTransitions = map[string]transition{
	"problem": {Sourced, ProblemDraft, "problem.md"},
	"plan":    {ProblemApproved, PlanDraft, "plan.md"},
	"code":    {PlanApproved, CodeDraft, "standards-check.md"},
	"review":  {CodeApproved, ReviewDraft, "review.md"},
}

var approveTransitions = map[string]transition{
	"problem": {ProblemDraft, ProblemApproved, "problem.md"},
	"plan":    {PlanDraft, PlanApproved, "plan.md"},
	"code":    {CodeDraft, CodeApproved, "standards-check.md"},
	"review":  {ReviewDraft, ReviewApproved, "review.md"},
}

func (r *Run) Submit(gate string) error {
	t, ok := submitTransitions[gate]
	if !ok {
		return fmt.Errorf("unknown submit gate %q", gate)
	}
	if r.Meta.Status != t.from {
		r.bumpIllegal()
		return fmt.Errorf("illegal submit %s: status is %s, want %s", gate, r.Meta.Status, t.from)
	}
	if t.artifact != "" && !r.HasArtifact(t.artifact) {
		return fmt.Errorf("missing artifact %s", t.artifact)
	}
	if gate == "code" {
		if err := r.verifyGate(); err != nil {
			return err
		}
		tree, err := r.submissionTree()
		if err != nil {
			return err
		}
		r.Meta.SubmittedTree = tree
	}
	r.Meta.Status = t.to
	// Metrics are a side record: failing to count a revision must not block the gate.
	_ = r.bumpRevision(gate)
	return r.Save()
}

// SubmitCodeWithWaiver submits the code gate without full verification after the user agreed.
// Every precondition (non-autonomous, non-empty reason, plan_approved status, standards-check.md)
// is checked before verify-waiver.md is written, so a refused command never leaves a waiver behind.
func (r *Run) SubmitCodeWithWaiver(reason string) error {
	if r.Meta.Autonomous {
		return fmt.Errorf("--waive-verify needs a person to agree, and this run is autonomous: " +
			"when the local run cannot be made to work, record the tests fallback in verify-fallback.md instead")
	}
	reason = strings.Join(strings.Fields(reason), " ")
	if reason == "" {
		return fmt.Errorf("--waive-verify needs a reason explaining why verification was waived")
	}
	t := submitTransitions["code"]
	if r.Meta.Status != t.from {
		r.bumpIllegal()
		return fmt.Errorf("illegal submit code: status is %s, want %s", r.Meta.Status, t.from)
	}
	if !r.HasArtifact(t.artifact) {
		return fmt.Errorf("missing artifact %s", t.artifact)
	}
	tree, err := r.snapshotSubmission()
	if err != nil {
		return err
	}
	body := fmt.Sprintf("# Verify waived\n\nreason: %s\nat: %s\n", reason, time.Now().UTC().Format(time.RFC3339))
	if err := os.WriteFile(r.Path(VerifyWaiverFile), []byte(body), 0o644); err != nil {
		return err
	}
	r.Meta.SubmittedTree = tree
	r.Meta.Status = t.to
	_ = r.bumpRevision("code")
	return r.Save()
}

func (r *Run) Approve(gate string, mode ApprovalMode) error {
	switch mode {
	case ApprovalUser:
		// ok
	case ApprovalAgent:
		if !r.Meta.Autonomous {
			return fmt.Errorf("approve %s --agent-judgment requires autonomous mode (set lanes.autonomous or start --autonomous)", gate)
		}
	default:
		return fmt.Errorf("approve %s requires --user-said-yes or --agent-judgment", gate)
	}
	t, ok := approveTransitions[gate]
	if !ok {
		return fmt.Errorf("unknown approve gate %q", gate)
	}
	if r.Meta.Status != t.from {
		r.bumpIllegal()
		return fmt.Errorf("illegal approve %s: status is %s, want %s", gate, r.Meta.Status, t.from)
	}
	if t.artifact != "" && !r.HasArtifact(t.artifact) {
		return fmt.Errorf("missing artifact %s", t.artifact)
	}
	if gate == "code" || gate == "review" {
		if err := r.ValidateSubmittedTree(); err != nil {
			return err
		}
	}
	to := t.to
	if gate == "code" && r.Meta.FastLane {
		to = ReviewApproved
	}
	return r.advance(gate, mode, to, false)
}

// ApproveProblemFast approves the problem and takes the fast lane: the run jumps to plan_approved,
// so repro, context, plan and the plan gate are skipped. Only a user can choose it, and never on
// an autonomous run.
func (r *Run) ApproveProblemFast(mode ApprovalMode) error {
	if mode != ApprovalUser {
		return fmt.Errorf("the fast lane needs the user's own yes (--user-said-yes)")
	}
	if r.Meta.Autonomous {
		return fmt.Errorf("the fast lane is not available on autonomous runs: follow the full process")
	}
	t := approveTransitions["problem"]
	if r.Meta.Status != t.from {
		r.bumpIllegal()
		return fmt.Errorf("illegal approve problem: status is %s, want %s", r.Meta.Status, t.from)
	}
	if !r.HasArtifact(t.artifact) {
		return fmt.Errorf("missing artifact %s", t.artifact)
	}
	return r.advance("problem", mode, PlanApproved, true)
}

func (r *Run) advance(gate string, mode ApprovalMode, to Status, fast bool) error {
	approval := map[string]any{
		"gate": gate,
		"at":   time.Now().UTC().Format(time.RFC3339),
		"mode": string(mode),
	}
	if mode == ApprovalUser {
		approval["user_said"] = true
	}
	if mode == ApprovalAgent {
		approval["agent_judgment"] = true
	}
	if fast {
		approval["fast_lane"] = true
	}
	if err := writeJSON(r.Path(filepath.Join("approvals", gate+".json")), approval); err != nil {
		return err
	}
	r.Meta.Status = to
	r.Meta.FastLane = r.Meta.FastLane || fast
	return r.Save()
}

// Reject stops the run for good. gate names where it stopped and must be one of the four gates.
func (r *Run) Reject(gate, reason string) error {
	if _, ok := submitTransitions[gate]; !ok {
		return fmt.Errorf("unknown reject gate %q: use problem, plan, code or review", gate)
	}
	if r.Meta.Status == PROpened || r.Meta.Status == Rejected {
		return fmt.Errorf("cannot reject from status %s", r.Meta.Status)
	}
	r.Meta.Status = Rejected
	r.Meta.RejectReason = fmt.Sprintf("%s: %s", gate, reason)
	return r.Save()
}

// MarkPR records the draft PR and the branch it was opened from, and ends the run.
func (r *Run) MarkPR(url, branch string) error {
	if r.Meta.Status != ReviewApproved {
		r.bumpIllegal()
		return fmt.Errorf("illegal pr: status is %s, want %s", r.Meta.Status, ReviewApproved)
	}
	r.Meta.Status = PROpened
	r.Meta.PRURL = url
	r.Meta.PublishPending = false
	if branch != "" {
		r.Meta.Branch = branch
	}
	if err := r.Save(); err != nil {
		return err
	}
	// Metrics are a side record: the PR is open and recorded either way.
	if m, err := r.loadMetrics(); err == nil {
		m.PROpened = true
		_ = writeJSON(r.Path("metrics.json"), m)
	}
	return nil
}

func (r *Run) NextAction() string {
	switch r.Meta.Status {
	case Sourced:
		return "agent: write problem.md from source only (no code), then simple-factory submit problem"
	case ProblemDraft:
		return "user gate: approve/revise/stop → simple-factory approve problem --user-said-yes"
	case ProblemApproved:
		return "agent: verify repro (bugs) if enabled → context.md if lanes.context → plan.md → submit plan"
	case PlanDraft:
		return "user gate: approve/revise/stop → simple-factory approve plan --user-said-yes"
	case PlanApproved:
		if r.Meta.FastLane {
			return "agent (fast lane: no plan or repro): simple-factory worktree (if lanes.worktree) → read standards → implement in worktree → standards-check.md → verify (simple-factory check writes verify-gates.md; also write verify-acceptance.md) → submit code"
		}
		return "agent: simple-factory worktree (if lanes.worktree) → read standards → implement in worktree → standards-check.md → verify (simple-factory check writes verify-gates.md; also write verify-acceptance.md and a demo or repro artifact) → submit code"
	case CodeDraft:
		if r.Meta.FastLane {
			return "user gate (fast lane: review is skipped, the PR follows): approve/revise/stop → simple-factory approve code --user-said-yes or simple-factory revise code"
		}
		return "user gate: approve/revise/stop → simple-factory approve code --user-said-yes or simple-factory revise code"
	case CodeApproved:
		return "agent: zero-context review → review.md, then simple-factory submit review"
	case ReviewDraft:
		return "user gate: approve/revise/stop → simple-factory approve review --user-said-yes or simple-factory revise review"
	case ReviewApproved:
		return "agent: simple-factory pr"
	case PROpened:
		return "done: draft PR " + r.Meta.PRURL
	case Rejected:
		return "rejected: " + r.Meta.RejectReason
	default:
		return "unknown status"
	}
}

// bumpIllegal counts a command that was refused. It is best effort: the refusal itself is the
// error the caller reports.
func (r *Run) bumpIllegal() {
	m, err := r.loadMetrics()
	if err != nil {
		return
	}
	m.IllegalAttempts++
	_ = writeJSON(r.Path("metrics.json"), m)
}

func (r *Run) bumpRevision(gate string) error {
	m, err := r.loadMetrics()
	if err != nil {
		return err
	}
	if m.Revisions == nil {
		m.Revisions = map[string]int{}
	}
	m.Revisions[gate]++
	return writeJSON(r.Path("metrics.json"), m)
}

func (r *Run) loadMetrics() (Metrics, error) {
	var m Metrics
	data, err := os.ReadFile(r.Path("metrics.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Metrics{Revisions: map[string]int{}}, nil
	}
	if err != nil {
		return Metrics{}, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return Metrics{}, fmt.Errorf("parse metrics.json: %w", err)
	}
	return m, nil
}

func (r *Run) RecordCheck(pass bool) error {
	m, err := r.loadMetrics()
	if err != nil {
		return err
	}
	if m.CheckPassFirst == nil {
		m.CheckPassFirst = &pass
	}
	return writeJSON(r.Path("metrics.json"), m)
}
