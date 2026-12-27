---
name: simple-factory-implement
description: >
  Implement an approved simple-factory plan with tests per the configured testing skill.
  Stay strictly in-scope of problem/plan — no drive-by edits. Final fmt/lint/test gates and bug
  regress belong to simple-factory-verify. Use after plan approval.
---

# simple-factory-implement

## Scope lock (non-negotiable)

Only change what the approved `problem.md` + `plan.md` require to meet acceptance criteria.
**Fast lane:** there is no `plan.md`. Use the approved `problem.md` and its acceptance criteria
as the scope for every step below. Stop and ask if the change would expand that scope.

- **In scope:** files/symbols listed in the plan (and the tests those steps call for).
- **Out of scope:** drive-by cleanups, “while I’m here” fixes, unrelated lint/format in other
  files, renaming/refactors that are not required for this bug/feature, docs/comments elsewhere.
- If you notice an unrelated issue (e.g. a bad print in another module while adding `Add`),
  **do not fix it** in this run — note it under Open questions / handoff for a separate change.
- If the plan is missing a file you truly need, **stop and revise the plan** with the user;
  do not silently expand scope.

Diff smell test: every hunk should map to a plan step or acceptance criterion. If it doesn’t, drop it.

## Steps

1. Confirm `plan_approved`. Read `plan.md` (except on the fast lane) and `problem.md` (**Summary** / **Type**; **Details**
   for constraints / out of scope / done-when).
2. **Worktree (ship default):** if `lanes.worktree = true` (default), run
   `simple-factory worktree <slug>` and do **all product edits** in the printed path (see
   `references/worktree.md`). If `lanes.worktree = false`, stay in the checkout where the run started.
3. **Before any product code edit:** resolve `[standards].principles` and `[standards].testing`
   (defaults `software-principles`, `software-testing`) per `references/standards.md`. Open and
   read those skills fully (Read tool / load skill). Do not start implementing until both are
   in context. Apply them for the rest of this lane.
4. Make the smallest change that meets acceptance criteria. If Type is **bug**: failing regression
   test first when practical (unit and/or integration). If repro was **skipped**, those tests are
   the main proof the fix works — prefer a focused regression test over nothing. If Type is
   **feature**: add tests for the new behavior before or with the change.
5. Before handoff, re-read the diff: remove anything unrelated to the intended bug/feature.
6. Write `standards-check.md` from `.simple-factory/references/standards-check.md` (skills read,
   principles/testing checkboxes for this diff, test command result, out-of-scope notes).
   `simple-factory submit code` **fails without this file**.
7. Stop when the change is ready for verification — do **not** call `submit code` yet if
   `lanes.verify` is true; the orchestrator runs **`simple-factory-verify`** next (regress /
   gates / acceptance). If verify is disabled, run `simple-factory check` yourself, then
   `submit code` (still requires `standards-check.md`).
8. Close coding with **`## Simple Factory · implement (done)`** from `user-updates.md` (and
   `plain-language.md`). Required fields:
   - **`what I did`** — junior-clear: what was wrong/missing and what you changed to fix it.
   - **`next:`** — verify or submit code (whatever actually follows).
   Mid-implement narration may stay open-ended but still simple. After `submit code`: **human**
   waits for code-gate yes → `--user-said-yes`; **autonomous** → `--agent-judgment` and
   continue to review.
