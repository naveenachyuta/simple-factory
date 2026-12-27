---
name: simple-factory-plan
description: >
  Write an implementation plan from an approved simple-factory problem statement, following
  the configured principles skill ([standards].principles). Use as the plan lane after problem
  approval. When lanes.context is on, ground the plan in context.md.
---

# simple-factory-plan

## Steps

1. Confirm state: `simple-factory status` shows `problem_approved`.
2. Read `problem.md` (**Summary** / **Type**: bug vs feature; **Details** if present). Resolve
   `[standards].principles` (default `software-principles`) per `references/standards.md` and
   follow that skill.
3. **Context gate:**
   - If `lanes.context = true`: `context.md` **must** exist (from `simple-factory-context`).
     Read it and build the plan from that surface — cite its paths/symbols in Approach/Steps.
     Do not invent a different primary surface without updating `context.md` first.
   - If `lanes.context = false` (default): no `context.md` required; do bounded recon now as
     part of planning (find the hot files/tests yourself).
4. Write `.simple-factory/conversations/<slug>/plan.md` per `references/plan.md` and
   `references/plain-language.md`. **Bug / feature:** brief, to the point, one-screen —
   short Approach (2–4 sentences), optional tiny Diagram, 3–7 Steps, short Tests / Risks /
   Out of scope; no essays. **Architecture / PRD / design exploration:** may be long
   (tradeoffs, diagrams, open questions) but still junior-clear. No speculative or drive-by
   work. For **bugs**, plan a failing regression test first; for **features**, plan tests for
   the new behavior.
5. `simple-factory submit plan`
6. Present **`## Simple Factory · plan (gate)`** from `user-updates.md`. Include a **clickable**
   `plan:` Markdown link to `.simple-factory/conversations/<slug>/plan.md` (multi-root:
   prefix with the repo folder, e.g. `my-repo/…`). **Human:** approve / revise / stop →
   `approve plan --user-said-yes` only after yes. **Autonomous:** self-check →
   `approve plan --agent-judgment` and continue.
