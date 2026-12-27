---
name: simple-factory-review
description: >
  Run a zero-context subagent review of a simple-factory change (problem + plan + diff only),
  write review.md, then submit the review gate. Swap this lane via [skills].review.
---

# simple-factory-review

## Zero-context rule

Spawn a **fresh** subagent — a new agent session with no memory of this conversation, started
however your harness starts one. Its prompt may include only:

- `.simple-factory/conversations/<slug>/problem.md`
- `.simple-factory/conversations/<slug>/plan.md`
- `git diff` from merge-base / start tip (and uncommitted diff)
- Principles + DoD checklists from the skills named in `[standards].principles` /
  `[standards].quality_gates` (see `references/standards.md`)
- `references/review-brief.md`

**Forbidden:** implementation narrative, prior chat, “why we chose X”, coaching the reviewer.

## Steps

1. Confirm `code_approved`.
2. Build the brief; run the subagent; write `.simple-factory/conversations/<slug>/review.md` from its output.
3. `simple-factory submit review`
4. Present **`## Simple Factory · review (gate)`** from `user-updates.md`. Treat **out-of-scope / drive-by diffs** as must-fix.
   **Human:** ask whether to fix, accept or stop. Only after an explicit yes to this review,
   run `simple-factory approve review --user-said-yes`.
   **Autonomous:** allow one in-scope correction round. If still blocked or the fix needs a
   new plan, `simple-factory reject review --reason "<why>"`. When clear, run
   `simple-factory approve review --agent-judgment` and continue.

## Correcting a draft

1. **Before editing**, run `simple-factory revise review [slug]` from `review_draft`
   (`simple-factory revise code [slug]` from `code_draft`). This returns to `plan_approved`.
   Read the findings from the run's `revisions/` archive. Keep the original before proof;
   for a feature, the archived `verify-demo.md` holds the original `before:` line.
2. Follow the configured implement and verify skills in the same checkout. Rewrite
   `standards-check.md`, rerun `simple-factory check` and refresh after proof and
   `verify-acceptance.md` when verification is enabled. A previous waiver does not carry over.
3. Run `simple-factory submit code` and obtain **new code approval** in the run's mode.
   Unless on the fast lane, repeat this skill with a **fresh** reviewer and new `review.md`.
   Never pass the archived review to that reviewer. A new check alone cannot renew approval.
