# State machine

Legal states: `sourced` → `problem_draft` → `problem_approved` → `plan_draft` → `plan_approved` → `code_draft` → `code_approved` → `review_draft` → `review_approved` → `pr_opened`.

Terminal: `rejected` and `pr_opened`.

| From | Command | To | Requires |
|---|---|---|---|
| (none) | `start` | `sourced` | source fetched |
| `sourced` | `submit problem` | `problem_draft` | `problem.md` |
| `problem_draft` | `approve problem --user-said-yes` | `problem_approved` | `problem.md` |
| `problem_approved` | `submit plan` | `plan_draft` | `plan.md` |
| `plan_draft` | `approve plan --user-said-yes` | `plan_approved` | `plan.md` |
| `plan_approved` | `submit code` | `code_draft` | `standards-check.md` and verification when enabled |
| `code_draft` | `revise code` | `plan_approved` | current code draft |
| `code_draft` | `approve code --user-said-yes` | `code_approved` | `standards-check.md`, submitted code unchanged |
| `code_approved` | `submit review` | `review_draft` | `review.md` |
| `review_draft` | `revise review` | `plan_approved` | current review draft |
| `review_draft` | `approve review --user-said-yes` | `review_approved` | `review.md`, submitted code unchanged |
| `review_approved` | `pr` | `pr_opened` | submitted code unchanged, verification when enabled, successful publication |

**Fast lane** (user's choice, human mode only): `approve problem --user-said-yes --fast` takes
`problem_draft` → `plan_approved` (skips repro, context, plan, plan gate) and records `fast_lane` in
`meta.json`. On such a run, `approve code` takes `code_draft` → `review_approved` (skips review).
Verify still needs `verify-gates.md` and `verify-acceptance.md`; repro and demo are not required.
The CLI refuses `--fast` on autonomous runs and at any other gate.

`reject <gate>` → `rejected` from any draft/approved state before `pr_opened`.

**Corrections:** Before changing code, use `simple-factory revise code [slug]` at the code
draft or `simple-factory revise review [slug]` at the review draft. Only the matching draft
can be revised. The approved problem and plan, checkout, lane settings, `verify-repro-before.md`
and `evidence/before.*` stay in place. The run's `revisions/` folder keeps each superseded
standards check, code/review approval, review, verification (including waivers) and remaining
evidence. Reuse the original `before:` from the archived `verify-demo.md`, not its `after:`.
Implement the correction, repeat standards and verification, then submit and approve code
again. Repeat zero-context review and its gate unless on the fast lane.

**Submitted code:** `submit code` records the checkout's tree in `meta.json` as
`submitted_tree`, even when verification is waived or disabled. Code approval, review approval
and `pr` compare against that snapshot. Committing the same files and writing pipeline
artifacts are fine. Running `simple-factory check` on different code does **not** transfer
approval. After final approval, restore the submitted code or start a new run for changes.

**Intake** writes `problem.md` from Slack/issue/inline source only — no code recon.

**Context** (`context.md`) is skill-driven between gates — not a CLI state. After
`problem_approved` (and verify·repro when that runs), before plan. Toggle via
`[lanes].context` (default **false**). When false, plan does its own recon. When true, plan
must read `context.md` and ground Approach/Steps in it.

**Implement** (when `lanes.worktree = true`, default): `simple-factory worktree` then edit in
the sibling checkout `<repo>-simple-factory-<slug>`. Must read the configured
`[standards].principles` + `[standards].testing` skills before coding, then write
`standards-check.md`. The CLI refuses `submit code` without that artifact. See `standards.md`
and `worktree.md`.

**Verification** (`simple-factory-verify`) is skill-driven between gates — not a new CLI state.
After `problem_approved` (bugs): mode `repro`. After implement, before `submit code`: `regress` (bugs) or `demo` (features), `gates`, `acceptance`.
The CLI **enforces** the result: when the run was started with `lanes.verify = true` (recorded in
`meta.json` as `verify_required`), `submit code` also needs the verify artifacts to exist and pass
(see `verify.md`, "Lines the CLI reads"), and `pr` checks them again. `--waive-verify "<reason>"`
is the only way past, and it is shown in the code gate update.
Toggle via `[lanes].verify` in config; runs started with it off are not checked.

**Autonomous** (`lanes.autonomous` or `start --autonomous`): same transitions; `approve` uses `--agent-judgment`
instead of `--user-said-yes`. Recorded on the run as `meta.autonomous` and in `approvals/*.json` (`mode: agent`).
