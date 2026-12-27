package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
	"github.com/naveenachyuta/simple-factory/internal/state"
	"github.com/naveenachyuta/simple-factory/internal/watch"
)

// TestWatchOnceEndToEndFromIssueToMergedPRCleanup drives the real CLI binary through the full
// unattended lifecycle hermetically (no network, fake gh + fake headless agent):
//
//  1. `watch --once` picks up a trusted labelled issue, starts an autonomous run, drives the
//     scripted agent through problem → plan → worktree → implement → check → verify → review → pr,
//     pushes to a bare local remote, fills the repo's PR template with Closes owner/repo#N, and
//     comments the draft PR URL on the issue.
//  2. Once fake `gh` reports the PR as MERGED, a second `watch --once` removes the worktree and
//     local branch and records `pr_merged` in watch-state.json.
func TestWatchOnceEndToEndFromIssueToMergedPRCleanup(t *testing.T) {
	binDir := t.TempDir()
	cpBin := filepath.Join(binDir, "simple-factory")
	build := exec.Command("go", "build", "-o", cpBin, "../../cmd/simple-factory")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build simple-factory: %v\n%s", err, out)
	}

	// Build a fake agent script that executes every autonomous pipeline step using the real CLI.
	agentScript := filepath.Join(binDir, "fake-agent.sh")
	agentBody := `#!/bin/sh
set -eu
slug=$(simple-factory status | awk '/^slug:/ {print $2}')
dir=".simple-factory/conversations/$slug"

cat > "$dir/problem.md" <<'EOF'
# Summary

**Type:** bug

The widget is missing fixed.txt. Done when fixed.txt exists.

# Details

- **Done when**
  - [ ] fixed.txt exists
EOF
simple-factory submit problem "$slug"
simple-factory approve problem "$slug" --agent-judgment

cat > "$dir/plan.md" <<'EOF'
## Approach
Create fixed.txt in the worktree and commit it.

## Steps
1. Write fixed.txt.
2. Commit and run check.

## Tests
- test -f fixed.txt

## Out of scope
- Everything else.
EOF
simple-factory submit plan "$slug"
simple-factory approve plan "$slug" --agent-judgment

simple-factory worktree "$slug"
wt=$(simple-factory status "$slug" | awk '/^worktree:/ {print $2}')
printf 'fixed\n' > "$wt/fixed.txt"
git -C "$wt" add fixed.txt
git -C "$wt" commit -q -m "fix: add fixed.txt"

cat > "$dir/standards-check.md" <<'EOF'
## Standards check

skills read: software-principles, software-testing
scope: matches plan
EOF
cat > "$dir/verify-repro-before.md" <<'EOF'
result: reproduced
driver: ls fixed.txt failed before fix
EOF
cat > "$dir/verify-repro-after.md" <<'EOF'
result: fixed
driver: ls fixed.txt succeeded after fix
EOF
cat > "$dir/verify-acceptance.md" <<'EOF'
- [pass] fixed.txt exists: created and committed in worktree
EOF

simple-factory check "$slug"
simple-factory submit code "$slug"
simple-factory approve code "$slug" --agent-judgment

cat > "$dir/review.md" <<'EOF'
### Must-fix
None. Diff adds fixed.txt matching the plan.

### Verdict
approve
EOF
simple-factory submit review "$slug"
simple-factory approve review "$slug" --agent-judgment

simple-factory pr "$slug"
`
	if err := os.WriteFile(agentScript, []byte(agentBody), 0o755); err != nil {
		t.Fatal(err)
	}

	// Fake `gh` covering watch (list, events, permission, comment, pr view), fetch (issue view),
	// and pr (api user, pr create).
	prStateFile := filepath.Join(binDir, "pr-state.txt")
	if err := os.WriteFile(prStateFile, []byte("OPEN\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prLogFile := filepath.Join(binDir, "pr-create.log")
	commentLogFile := filepath.Join(binDir, "comments.log")

	ghScript := filepath.Join(binDir, "gh")
	ghBody := `#!/bin/sh
case "$1 $2" in
  "issue list")
    echo '[{"number":7,"title":"Fix widget","url":"https://github.example.com/acme/shop/issues/7","author":{"login":"alice"},"updatedAt":"2026-01-02T00:00:00Z"}]'
    ;;
  "issue view")
    echo '{"number":7,"title":"Fix widget","body":"Widget is broken","url":"https://github.example.com/acme/shop/issues/7","author":{"login":"alice"},"comments":[]}'
    ;;
  "issue comment")
    printf '%s\n---\n' "$*" >> "` + commentLogFile + `"
    ;;
  "pr create")
    printf '%s\n' "$@" > "` + prLogFile + `"
    echo "https://github.example.com/acme/shop/pull/42"
    ;;
  "pr view")
    cat "` + prStateFile + `"
    ;;
  "api --paginate")
    case "$*" in
      *".actor.login"*) echo "alice" ;;
      *".created_at"*) echo "2026-01-02T00:00:00Z" ;;
      *) exit 1 ;;
    esac
    ;;
  "api repos/acme/shop/collaborators/alice/permission")
    echo "write"
    ;;
  "api repos/acme/shop/compare/"*)
    ref=${2##*/}
    echo "${ref%%...*}"
    ;;
  "api user")
    echo "botuser"
    ;;
  *)
    echo "unexpected gh call: $*" >&2
    exit 1
    ;;
esac
`
	if err := os.WriteFile(ghScript, []byte(ghBody), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	// Create repo with a PR template and point origin fetch URL at github.example.com while
	// pushing to the local bare origin repository so git push works hermetically.
	cfgExtra := `check_command = "test -f fixed.txt"

[watch]
label = "agent"
agent = "custom"
agent_bin = "` + agentScript + `"
agent_args = ["--run"]
`
	root := commandRepo(t, cfgExtra)
	bareOrigin, err := repoutil.GitOutput(root, "remote", "get-url", "origin")
	if err != nil {
		t.Fatal(err)
	}
	bareOrigin = strings.TrimSpace(bareOrigin)
	runGit(t, root, "remote", "set-url", "origin", "https://github.example.com/acme/shop.git")
	runGit(t, root, "remote", "set-url", "--push", "origin", bareOrigin)

	mustWrite(t, filepath.Join(root, ".github", "PULL_REQUEST_TEMPLATE.md"),
		"## Change Description\n<!-- describe -->\n\n## Test Plan\n<!-- test -->\n")
	runGit(t, root, "add", ".github/PULL_REQUEST_TEMPLATE.md")
	runGit(t, root, "commit", "-m", "add PR template")

	// Pass 1: watch --once discovers issue #7 and drives it to a draft PR.
	out := mustCLI(t, "watch", "--once")
	if !strings.Contains(out, `watching acme/shop on github.example.com for label "agent"`) {
		t.Fatalf("unexpected watch output:\n%s", out)
	}

	run := latestRun(t, root)
	if run.Meta.Status != state.PROpened || !run.Meta.Autonomous {
		t.Fatalf("expected autonomous pr_opened run, got %+v", run.Meta)
	}
	if run.Meta.PRURL != "https://github.example.com/acme/shop/pull/42" {
		t.Fatalf("pr_url = %q", run.Meta.PRURL)
	}
	wtPath := run.Meta.WorktreePath
	if wtPath == "" {
		t.Fatal("expected worktree to be created")
	}
	if _, err := os.Stat(wtPath); err != nil {
		t.Fatalf("worktree should exist before merge: %v", err)
	}

	// Verify the branch was pushed to the bare remote.
	if _, err := repoutil.GitOutput(bareOrigin, "rev-parse", "--verify", "refs/heads/"+run.Meta.Branch); err != nil {
		t.Fatalf("branch %s not found on bare remote: %v", run.Meta.Branch, err)
	}

	// Verify the PR template was filled and Closes acme/shop#7 was included.
	prArgs, err := os.ReadFile(prLogFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"--draft",
		"--repo\nacme/shop\n--base\nmain\n--head\nbotuser/simple-factory/gh-7-fix-widget",
		"fix: " + run.Slug,
		"The widget is missing fixed.txt.",
		"Closes acme/shop#7",
		"Gates: `test -f fixed.txt` → pass",
	} {
		if !strings.Contains(string(prArgs), want) {
			t.Errorf("gh pr create missing %q:\n%s", want, prArgs)
		}
	}

	// Verify the issue comment announced the draft PR.
	comments, err := os.ReadFile(commentLogFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(comments), "https://github.example.com/acme/shop/pull/42") {
		t.Errorf("issue comment missing PR URL:\n%s", comments)
	}

	// Pass 2: fake `gh` reports the PR as MERGED -> watch --once removes worktree and local branch.
	if err := os.WriteFile(prStateFile, []byte("MERGED\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustCLI(t, "watch", "--once")

	if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
		t.Fatalf("worktree %s should be removed after PR merge", wtPath)
	}
	if _, err := repoutil.GitOutput(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+run.Meta.Branch); err == nil {
		t.Fatalf("local branch %s should be deleted after PR merge", run.Meta.Branch)
	}
	stateBytes, err := os.ReadFile(filepath.Join(state.PipelineDir(root), "watch-state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var st map[string]watch.Entry
	if err := json.Unmarshal(stateBytes, &st); err != nil {
		t.Fatal(err)
	}
	if st["7"].Status != "pr_merged" {
		t.Fatalf("watch-state[7] = %+v, want pr_merged", st["7"])
	}
}
