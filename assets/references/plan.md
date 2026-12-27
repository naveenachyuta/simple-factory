# Plan template

Write `.simple-factory/conversations/<slug>/plan.md` with the sections below.
Always junior-clear (`plain-language.md`). Length depends on **Type** from `problem.md`.

## Length by type

| Type / kind of work | Length bar |
|---|---|
| **`bug` or `feature`** (ship track) | **Brief.** To the point. Prefer bullets. Aim for one screen. No design essays. |
| **`learn`** | **No ship plan** — use the learn track / onboarding skill instead of this template. If exploration produces a design note, it may be long; still junior-clear. |

### Soft limits — bug / feature only

| Section | Rule |
|---|---|
| Approach | 2–4 short sentences max |
| Diagram | one small Mermaid (or ASCII) when it clarifies; skip if a sentence is enough |
| Steps | 3–7 bullets; each names file(s) + what changes there |
| Tests / Risks / Out of scope | a few bullets each |

Architecture / PRD plans may expand Approach, Diagram, and Steps; still end with clear
Out of scope and what “done” means.

## Approach
What we will change and why, in everyday words. For bug/feature: smallest change that meets
the approved problem. Cite **only** the files/symbols needed. Respect **Type**. No drive-bys.

## Diagram
Optional for trivial one-file bug fixes. Preferred when it helps a junior see flow / before→after.
Architecture / PRD: use as many diagrams as needed (still readable).

```mermaid
flowchart LR
  A[caller] --> B[file that changes]
  B --> C[fixed behavior]
```

## Steps
Ordered, verifiable. Each step: file(s) + simple “what happens”.
Bug/feature: keep short. Architecture/PRD: may include phases or decision checkpoints.

1. …
2. …

## Tests
Plain bullets (per `[standards].testing`) when the work is a code change.
Bugs: regression first. Features: cover new behavior.
Architecture/PRD: say how you’ll validate the design (review, spike, prototype) if not code tests.

## Risks
Concrete. What could go wrong / what to watch. Keep short for bug/feature; expand if needed for architecture/PRD.

## Out of scope
Echo problem non-goals. List unrelated cleanups / decisions **not** to do this run.
