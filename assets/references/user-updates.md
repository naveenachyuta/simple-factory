# User-facing update formats

Use these shapes when talking to the user at each lane. Keep labels exact so updates are
scannable. Artifacts still live under `.simple-factory/conversations/<slug>/`.

**Plain language:** every block below must follow `plain-language.md` — junior-clear, short
sentences, everyday words. Same bar for chat between blocks.

**Every step update ends with `next:`** — one short line naming what happens next (lane or
gate). Never leave the user guessing.

**Clickable artifacts:** whenever you mention a pipeline file in chat (`plan.md`, `problem.md`,
…), include a **Markdown link** the user can click to open it. Prefer a repo-root relative
path; in a multi-root workspace, prefix with the repo folder (e.g. `my-repo/…`):

`plan: [plan.md](my-repo/.simple-factory/conversations/<slug>/plan.md)`

Never say “I wrote the plan” without that link.

**Exploring / mid-coding** (context recon, tool noise): short progress lines are fine; when a
lane finishes, use the matching block below (always include `next:`).

**Autonomous mode:** still emit these blocks so the user can follow along, but do **not** ask
Approve / Revise / Stop — continue with `approve <gate> --agent-judgment` after a self-check.
Prefix the heading with `(autonomous)` when helpful, e.g. `## Simple Factory · problem (gate, autonomous)`.

---

## After start (sourced)

```text
## Simple Factory · started
slug: <slug>
source: <url or text>
status: sourced
next: drafting problem statement from source only (no code)
```

---

## Problem gate (after intake / `submit problem` — source-only, no code yet)

Paste **Summary** from `problem.md` so the user can approve from plain language alone.
Include **Details** when that section exists.

```text
## Simple Factory · problem (gate)

# Summary
**Type:** bug | feature | learn
**Track:** ship | learn
<plain-language summary from problem.md>

# Details
<only if present in problem.md — otherwise omit this block>

next: your Approve / Revise / Stop → then ship (repro/context/plan…) or learn track

Approve / Revise / Stop?
```

**Fast lane question (human mode only).** If the change looks simple (a few lines, one concern),
also ask: "Use the fast lane?" and list exactly what would be skipped: repro, context, the plan
and plan gate, the independent review and review gate. Say what stays: tests and gates,
acceptance, the code gate, the draft PR. Approve + fast → `approve problem --user-said-yes --fast`.
Approve alone → the full process. Never ask in autonomous mode.

---

## Learn track (only if `lanes.learn = true`)

If `lanes.learn = false`, do not emit this block — answer outside the pipeline.

```text
## Simple Factory · learn (done)
question: <1 line from problem Summary>
skill: <resolved learn skill name>
brief: <path if written, or none>
next: stop — or start a bug/feature run if you want to ship something
```

---

## Verify · need driver (bugs — local run not found yet)

Emit this **instead of** skipping when docs/source don’t say how to run the product. Wait for
the user’s answer (human mode) before continuing repro.

```text
## Simple Factory · verify (need driver)
why: no local-dev docs / run steps in the source
tried: <short — what you checked: README, Makefile, …>
ask: How do you run this locally, and what command/request shows the bug?
      (Or say "skip repro" — we will rely on unit/integration/smoke tests after the fix.)
next: waiting for your run steps — then repro → plan
```

## Verify · repro (bugs, before plan)

```text
## Simple Factory · verify (repro)
result: reproduced | not_reproduced | blocked
driver: <one line> | skipped (no driver / user said skip)
record: asciinema→gif+mp4 | playwright→webm | skipped (…)
artifact: conversations/<slug>/verify-repro-before.md
next: context → plan | (user verifies their own way if skipped)
```

---

## Context (only when `lanes.context = true`)

```text
## Simple Factory · context (done)
surface: <1–2 lines what you found that matters>
next: plan
```

When `lanes.context = false`, skip this block (no context lane).

---

## Plan gate (after `submit plan`)

Bug/feature: keep this update as short as the plan — paste Approach (and note Diagram if
present). Architecture/PRD: summarize the recommendation in a few lines and link to the full
plan. Always junior-clear. **`plan:` link is required** (clickable).

```text
## Simple Factory · plan (gate)
plan: [plan.md](<repo>/.simple-factory/conversations/<slug>/plan.md)
approach: <1–3 short sentences from plan Approach>
diagram: <one-line “yes — open plan link” | none>
files: <comma-separated paths from Steps>
out of scope: <one line>
next: your Approve / Revise / Stop → then implement

Approve / Revise / Stop?
```

`<repo>/` = repo folder name in a multi-root workspace (e.g. `my-repo/`), or omit when the
workspace root *is* the repo (then `.simple-factory/conversations/<slug>/plan.md`).

---

## After implement (handoff to verify / code gate)

Stay open-ended while coding. When the change is ready, close with a **plain-language** explanation —
everyday words, no jargon pile-up. Say what was wrong (or missing) and what you changed to fix
it. A non-engineer should get it. Then list files and the next step.

```text
## Simple Factory · implement (done)
what I did: <2–5 short sentences in simple words — the bug/gap and the fix, not a design essay>
changed: <files>
tests: <added/updated — one plain line>
standards-check: written
worktree: <path or skipped>
notes: <optional; out-of-scope issues noticed but not fixed>
next: verify (regress / gates / acceptance) | submit code
```

Bad: “Refactored the arithmetic operator dispatch path and aligned the unit fixture expectations.”
Good: “`Add` was adding the two numbers. It should subtract. I changed it to subtract and updated the test to expect that.”

---

## Verify · after fix

```text
## Simple Factory · verify (after fix)
proof: local demo | tests (repro skipped)
regress: fixed | still_failing | inconclusive | skipped (no repro — used tests)
demo (features): verified (before: <evidence or n/a: why>, after: <evidence>) | blocked (<why>)
record: asciinema→gif+mp4 | playwright→webm | skipped (…)
gates: pass | fail | skipped
  unit/check: <command> → pass|fail
  integration: <command or not present> → pass|fail|skipped
  smoke: <command or not present> → pass|fail|skipped
acceptance: pass | fail | partial | skipped
artifacts: verify-repro-after.md | verify-demo.md, verify-gates.md, verify-acceptance.md (as written)
next: submit code → code gate
```

Then `submit code` and the code gate.

---

## Code gate

```text
## Simple Factory · code (gate)
summary: <same plain-language idea as implement “what I did” — 1–3 short sentences>
diff: <optional short file list>
verified: <paste the "verify:" lines `simple-factory submit code` printed — gates, acceptance, demo or repro>
waived: <only if the user waived verify: say so here, with their reason>
next: your Approve / Revise / Stop → then review

Approve / Revise / Stop?
```

---

## Review gate (after `submit review`)

```text
## Simple Factory · review (gate)
verdict: approve | request_changes
must-fix: <bullets or “none”>
nits: <bullets or “none”>
next: your Approve / Revise / Stop → then draft PR

Approve / Revise / Stop?
```

---

## Draft PR (final)

```text
## Simple Factory · draft PR
pr: <url>
branch: <user>/simple-factory/<slug>
summary: <2–5 sentences of what changed and why — keep it simple>
slug: <slug>
next: your review on GitHub (do not merge unless you ask)
```

Do not merge. Do not mark ready-for-review unless the user asks.
