---
name: add-eval-fixture
description: >
  Workflow for adding or updating scripted eval fixtures under eval/fixtures/ and scorers or
  scenarios in internal/eval/, including .go.txt naming and syncing embedded assets.
---

# add-eval-fixture

Use this skill when adding a new fixture under `eval/fixtures/` or modifying `internal/eval/`.

## Fixture conventions

```text
eval/fixtures/<name>/
  fixture.json          # name, description, check_command, verify_required, worktree, scenario, expect_fail_checks
  source.json           # canned source payload
  repo/                 # starting code (use *.go.txt so go:embed includes them and go test skips them)
    acceptance_test.go.txt # independent TestAcceptance, failing before the implementation
  agent/
    problem.md          # non-empty # Summary with Type:, optional # Details with Done when
    plan.md             # must have non-empty ## Approach, ## Steps, ## Tests, ## Out of scope
    review.md           # non-empty ### Must-fix, ### Nits, ### Verdict (approve|request_changes)
    standards-check.md  # must have non-empty ## Standards check with populated skills read:
    verify/             # when verify_required: verify-acceptance.md, verify-repro-*.md / verify-demo.md / verify-fallback.md
                        # NEVER include verify-gates.md — RunFixture generates it via RecordGates
    repo/               # positive fixtures must change production code; never overlay acceptance_test.go
  expected/
    problem_keywords.txt
    plan_keywords.txt
    review_keywords.txt
    must_mention.txt    # optional
  rubric.md
```

Supported scenarios in `internal/eval/suite.go`:
- `happy` (default), `fast_lane`, `autonomous`, `reject_revise`, `negative_problem`, `negative_gates`.

## Steps

1. Create the fixture under `eval/fixtures/<name>/` using `.go.txt` for any Go source/test files
   and keeping all text vendor-neutral.
2. If adding a new `scenario`, implement it in `internal/eval/suite.go` and add unit tests for
   any new scorer logic in `internal/eval/score_test.go`.
3. Add a dedicated test in `internal/eval/suite_test.go`, update the minimum fixture count in
   `TestRunSuiteAndCompareNoRegression`, and document the fixture in `eval/README.md`.
4. **Sync embedded fixtures** (mandatory — CI fails if `assets/eval/fixtures/` drifts):
   ```bash
   just sync-fixtures
   ```
5. Run the full gate:
   ```bash
   just check
   ```
