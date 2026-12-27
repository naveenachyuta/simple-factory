---
name: simple-factory-context
description: >
  Focused agent recon for an approved simple-factory problem: find entry points, files, and
  tests in the repo that matter and write context.md. Use only when lanes.context is true,
  after problem approval — never during intake. Not a human onboarding brief.
---

# simple-factory-context

Optional lane (`[lanes].context` in `.simple-factory/config.toml`, **default false**).

If `lanes.context = false`, log `lane:context skipped (disabled)` and stop — plan will recon itself.

When enabled, produce `.simple-factory/conversations/<slug>/context.md` from the **approved**
`problem.md` + `source.json` + the repo. Agent-oriented anchors only. Do **not** invoke
the configured onboarding skill (`[standards].onboarding`).

Run this **after** `problem_approved` (and after verify·repro when that runs), **before** plan —
not before the problem gate.

## Steps

1. Confirm `lanes.context = true`. Confirm problem is approved. Read `problem.md` (**Summary**
   first, then **Details** if any) and `source.json`. Treat Summary as the shared understanding
   of the problem.
2. Cheap recon: README/Makefile/CI/manifests only as needed to navigate.
3. Find code and tests that the **approved problem** likely touches (symbols, paths, error
   strings named in the problem/source).
4. Write `context.md`:

```markdown
## Likely surface
- path:line — why it matters

## Entry points
- …

## Tests nearby
- …

## Unknowns
- …
```

Cite `path:line`. Prefer depth on the hot surface over a whole-repo map. Keep “why it matters”
junior-clear (`plain-language.md`). Close with **`## Simple Factory · context (done)`** from
`user-updates.md` (include `next: plan`). Then continue to plan (or verify·repro if the
orchestrator schedules repro before context — follow the orchestrator order).
