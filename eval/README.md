# Eval & regression

Goal: if you change **skills**, CLI, or templates, you can tell whether the pipeline got **worse**.

## Layers

| Layer | Command | Speed | Catches |
|---|---|---|---|
| Unit / contract | `go test ./...` | seconds | State machine, load merge, fetch parse, **skill wording contracts**, score helpers |
| Smoke | `just smoke` / `simple-factory eval smoke` | ~seconds | One fixture e2e (`trivial-bug`) through cognitive gates |
| Full fixture suite | `just eval` / `simple-factory eval run` | ~seconds–minutes | All fixtures; structure + keywords + implement + verify/worktree when enabled |
| Compare | `simple-factory eval compare baseline.json new.json` | instant | **Fails** if passed count drops or any check pass→fail |

There is **no live-LLM e2e in CI** (flaky / expensive). Cognitive lanes are exercised by a **scripted agent** (`agent/*.md` + `agent/repo/` overlays) so skill/process regressions still fail deterministically. Real LLM runs are dogfooding + optional later.

## Workflow when you change skills

```bash
# before
just build && ./bin/simple-factory eval run --out eval/results/before.json

# change skills/CLI

just build && ./bin/simple-factory eval run --out eval/results/after.json
./bin/simple-factory eval compare eval/results/before.json eval/results/after.json
# non-zero exit on REGRESSION

just check   # lint + test + smoke + eval — use as the merge gate
```

## Fixture matrix

| Fixture | Scenario | What it proves |
|---|---|---|
| `trivial-bug` | happy | Bug ship path, structure + keywords, implement overlay (verify off) |
| `verify-bug` | happy | Same bug with `verify_required` + `worktree` and a runnable repro. The eval writes `verify-gates.md` from its own check run, as `simple-factory check` does |
| `verify-blocked-fallback` | happy | Bug whose local run is blocked: `result: blocked` + `verify-fallback.md` (unit/integration/smoke) passes `submit code` and discloses fallback in `VerifyReport()` |
| `trivial-feature` | happy | Feature type + demo verify + worktree |
| `fast-lane` | fast_lane | Human fast lane (`approve problem --fast`): skips plan/repro/review; still enforces worktree, standards-check, gates, and acceptance |
| `autonomous-bug` | autonomous | Full autonomous run (`--agent-judgment`); proves guardrails refuse `--fast` and `--waive-verify` |
| `reject-then-revise` | reject_revise | Plan reject records reason; fresh run recovers to `review_approved` |
| `negative-bad-problem` | negative_problem | Scorer **fails** bad `problem.md` (expected fail checks → suite Pass) |
| `negative-gate-guards` | negative_gates | CLI gate refuses missing `standards-check.md`, missing verify, failing `repro-after`, and stale `verify-gates.md`; scorers reject empty plan headings and invalid review verdicts |

## Fixture layout

```text
eval/fixtures/<name>/
  fixture.json          # name, check_command, scenario, verify_required, worktree, expect_fail_checks
  source.json           # canned issue/Slack
  repo/                 # starting code (*.go.txt — renamed to .go at run time)
    acceptance_test.go.txt  # independent TestAcceptance for positive fixtures
    cmd/demo/main.go.txt    # runnable repro or demo, when applicable
  agent/
    problem.md          # scripted intake output
    plan.md
    plan-reject.md      # required for reject_revise
    review.md
    standards-check.md
    verify/             # when verify_required: verify-*.md the CLI gate reads
    repo/               # files applied at implement lane (*.go.txt)
  expected/
    problem_keywords.txt
    plan_keywords.txt
    review_keywords.txt
    must_mention.txt    # optional; must appear in tree after implement
  rubric.md
```

Run `just sync-fixtures` after editing fixtures and commit both copies. CI and release run
`just verify-fixtures` to detect drift before a build refreshes `assets/eval/fixtures`.

Every positive fixture needs a real `agent/repo/` overlay that changes a non-test Go source
file. The agent may update its own tests, but not `repo/acceptance_test.go.txt`. The fixture's
check command must run `TestAcceptance` and fail on the untouched repo. Use an input distinct
from the agent's example so a hard-coded answer fails. The harness does not synthesize missing
standards checks or rejected plans. Do not supply `verify-gates.md` or a waiver.

The package tests run `go run ./cmd/demo` before and after the overlay for `verify-bug`,
`autonomous-bug` and `trivial-feature` and check the recorded output. The standalone eval
replays those artifacts and runs the configured check. The library-only blocked fixture has
no driver and records its unit-test fallback instead.

### Auto-checks (happy path)

`problem_quality`, `problem_structure`, `plan_quality`, `plan_structure`, `worktree`,
`implement`, `must_mention`, `standards_structure`, `verify_ok`, `review_quality`,
`review_structure`, `gates`, `pipeline_complete`.

Structure checks require a Summary with exactly one Type (`bug`, `feature`, or `learn`) and
problem text. Details are optional, but cannot be empty if included. Plans require
Approach/Steps/Tests/Out of scope. Reviews require Must-fix, Nits and an exact Verdict:
`approve` or `request_changes`. Only `approve` completes a positive fixture. Standards checks
require `## Standards check` and a populated `skills read:` line.

## Decision rule

A change is better only if:

1. `go test ./...` passes (includes skill contract tests)
2. `eval smoke` / `eval run` still all-pass
3. `eval compare` reports no REGRESSION vs the pre-change baseline
