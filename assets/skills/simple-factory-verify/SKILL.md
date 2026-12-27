---
name: simple-factory-verify
description: >
  Verification product for simple-factory: prove claims with evidence. Modes — repro
  (show bug before fix), regress (same driver after fix), demo (show a feature working,
  before and after when it changes something that exists, otherwise at least after), gates
  (fmt/lint/tests via simple-factory check), acceptance (problem.md criteria), human
  recordings (asciinema for non-UI, Playwright for UI) before/after for the PR.
  Removable experiment.
---

# simple-factory-verify

**One verification product** (facade). Backends differ; the question is always: *is it
broken / is it fixed / is the change safe to ship locally?*

Safe to remove: delete this skill, orchestrator “Verify” bullets, and `[lanes]/verify` /
`[verify]` config. Intake/plan skills do not depend on this file.

## Config

```toml
[lanes]
verify = true

[verify]
record = true         # human recordings before/after (asciinema or Playwright)
```

If `lanes.verify = false`, log `lane:verify skipped (disabled)` and stop.

`lanes.verify` is the only switch for what must be proven. While it is true, every mode below
runs. A repro or demo that cannot be done locally is written as `result: blocked` with the
reason, plus `verify-fallback.md`. `verify.record` only chooses whether the before/after runs
are recorded. The only way past is the user waiving verification (`--waive-verify`, user
only). Never skip silently.

## Everything that ships is verified

When `lanes.verify = true`, **nothing reaches the code gate unverified**, whatever the Type.
`simple-factory submit code` reads the run folder and **refuses** until:

| Type | The CLI requires |
|---|---|
| `bug` | gates pass · acceptance items all `pass` · `verify-repro-after.md` says `result: fixed` (or `verify-repro-before.md` says `result: blocked` with a reason **and** `verify-fallback.md`, so tests are the proof) |
| `feature` | gates pass · acceptance items all `pass` · `verify-demo.md` with an **after** and a **before** (or `n/a: <why there is no before>`), or `result: blocked` with a `reason:` **and** `verify-fallback.md` (unit, integration, smoke, none failing) |

`simple-factory pr` checks the same again, so a PR cannot be opened over a skipped verify.
Only the user can waive it: `simple-factory submit code --waive-verify "<reason>"`. Use it
only after they said so in this chat; say so in the code gate update. A waiver is shown in the
update and is never silent.

## Modes

| Mode | When | Artifact | Skip when |
|---|---|---|---|
| `repro` | After problem approved, before plan | `verify-repro-before.md` | not a bug. No local run: write `result: blocked`, the reason, and `verify-fallback.md` |
| `regress` | After implement, before code gate | `verify-repro-after.md` | not a bug, or repro was blocked (the fallback tests are the proof) |
| `demo` | Features: **before** implement, after plan approval (when it changes something that exists), **after** implement | `verify-demo.md` | bug (use repro/regress). Never skipped silently: write `result: blocked`, the reason, and `verify-fallback.md` |
| `gates` | After implement (with or after regress) | `verify-gates.md` — **written by `simple-factory check`**, not by hand | never |
| `acceptance` | After implement | `verify-acceptance.md` | never |
| `record` | With repro / regress / demo | `evidence/before|after.*` | `verify.record = false`, or repro/demo blocked |

**Not in this product (separate lane):** zero-context **code review** —
`simple-factory-review`.

## Recording backend (when `verify.record`)

| Driver kind | Tool | Reference |
|---|---|---|
| CLI / API / script / logs | **asciinema** → GIF (`agg --no-loop`) + **MP4** (pauseable) | `references/asciinema-record.md` |
| Browser / UI | **Playwright** `.webm` → PR converts/attaches MP4 for inline play | `references/playwright-record.md` |

Classify from the driver (URL in a browser, clicks, DOM) vs terminal/HTTP/CLI. Do **not** use
asciinema for UI or Playwright for a pure CLI poke.

**CLI recordings** (see `asciinema-record.md`):

1. **Show local bring-up on camera** — `make dev-env`, `docker compose up`, binary, etc. — so
   PR reviewers know how you validated.
2. Then hit the bug/fix path; same shape before and after.
3. Export **`--no-loop` GIF** (plays once, freezes) **and MP4** (PR prefers MP4 so people can
   pause/scrub). Do not ship an endlessly looping GIF as the only artifact.

### Demo ≠ unit tests (hard rule)

Before/after **repro · record · regress** must exercise the system **the way a human would
locally** (run the service / binary / UI, hit the real path, watch logs or the UI).

**Do not** use unit/integration test commands (`go test`, `pytest`, `npm test`, etc.) as the
demo driver or in the recording. Those already run under **gates** / CI — a green test is not
the before/after story for the PR.

| Lane | What proves it |
|---|---|
| **repro / regress / record** | Local run of the product (compose, `make run`, binary, browser, curl against a live process, …) |
| **gates** | fmt / lint / **unit tests** via `simple-factory check` |

If the only easy command is a unit test, say so and either find a real local driver or **skip**
repro/regress/record (document in `verify-repro-before.md`) — still run gates.

## Local run discovery (resilient ladder)

Goal: a **local product run** that shows the bug (backend: bring up the service / binary and
hit the failing path; UI: open the app and click through). Never invent a stack. Never use
unit tests as the demo driver.

Walk this ladder **in order**. Stop at the first step that yields a concrete driver.

| Step | Where to look | If found |
|---|---|---|
| **1. Source / chat** | Issue, Slack, `source.json`, user messages — any “run it like this” steps | Use those steps |
| **2. Repo local-dev docs** | README / DEVELOPER.md / CONTRIBUTING / Makefile / `just` / `make run` / compose / package scripts that say how to run locally | Use that documented bring-up + the bug path |
| **3. Ask the user** | No clear driver yet | **Stop and ask** (see below). Do **not** skip yet; do **not** guess |
| **4. User answers** | Commands, env, config, curl/API call, “skip repro” | Use their driver, or honor skip |
| **5. Still no driver** | User said skip / can’t help / no reply in autonomous with nothing in source | **Blocked** — skip repro, regress, and record; continue to plan/implement. **Fallback to tests** (see below) |
| **6. Driver will not run** | Steps 1–2 gave a bring-up, but it fails after two real attempts | **Blocked** — same as 5, with the failure written in the reason. **Fallback to tests** (see below) |

### Step 3 — ask (required when 1–2 fail)

In **human** mode, emit **`## Simple Factory · verify (need driver)`** from `user-updates.md` and wait.
Ask in plain words, for example:

- How do you usually run this locally (backend service, binary, compose, …)?
- What command or request shows the bug (curl, URL, CLI flags, log line)?
- Any env/config that must be set?
- Or say **skip repro** if you will verify yourself later.

In **autonomous** mode: if steps 1–2 failed, treat as **blocked** (no one to wait on) unless the
start source already contained run steps. Still write `verify-repro-before.md` with why.

When the user supplies a driver, write it into `verify-repro-before.md` **Driver / command**
so regress can repeat it after the fix.

Blocked skip notes: `local run undocumented — asked user — skipped repro/regress/record; verify via tests`.

### When repro is skipped, or the local run cannot be done — fallback to tests

Use this when the local run cannot be done, for either of two reasons:

- **No driver** — the user said skip, or nothing in the source or repo says how to run it.
- **Driver will not run** — the repo does document a local bring-up, but after **two real
  attempts** (fixing the obvious setup problems each time: env, port, missing service) the
  product still does not start or the path cannot be driven. Stop trying. Do not keep going
  until the run passes; the time is better spent on tests.

Do not ask first in the second case. Go straight to the fallback, and say it in the verify
update so the user sees it at the code gate. The change is still proven, by tests, not by
assertion.

1. **Write the block.** For a feature, `verify-demo.md` with `result: blocked` and `reason:`.
   For a bug, `verify-repro-before.md` with `result: blocked` and `reason:`. The reason names
   what was tried and the exact failure (“`make dev` exits at the database migration: `relation
   "x" does not exist`”), not just “could not run”.
2. **Write `verify-fallback.md`** with one line per test kind. The CLI reads these:

```text
- [pass] unit: make check
- [pass] integration: make test-integration
- [not present] smoke: the Makefile has no smoke target
```

   - **unit** — the gates run (`simple-factory check`). Must be `pass`.
   - **integration** — the repo’s integration target (`make test-integration`, `just integration`,
     or a CI integration job). Run it. `pass` with the command, or `not present` with why.
   - **smoke** — the repo’s smoke target (`make smoke`, a smoke script, a CI smoke job). Run it.
     `pass` with the command, or `not present` with why. Do not invent a target.
   - `fail` on any line blocks the code gate. Fix it and run it again.
3. **Acceptance** still applies: walk `problem.md` done-when against the test results.
4. Say it in the verify-after update, in these words: `Could not do full local verification
   (<reason>). Ran only unit, integration and smoke tests.` Then `proof: tests (local run
   blocked)`. The PR test plan repeats the same sentence from the record, so do not soften it.

For repro skipped on a bug, the same fallback applies, and `proof: tests (repro skipped)` is
the label.

## Mode: repro (bugs, before plan)

1. Read `problem.md` (Type must be `bug`), `context.md` if present, `source.json`.
2. Resolve a **driver** via the **Local run discovery** ladder above. Must be a **local product
   run**, not a unit-test command.
3. If step 3 (ask): stop at the need-driver update until the user answers (human) or mark
   blocked (autonomous with no steps).
4. If blocked/skip → write `verify-repro-before.md` (`blocked`), report that **after fix we
   will rely on unit/integration/smoke + acceptance**, continue without before/after demos.
5. If you have a driver: run it **before** any product fix. Do not change product code here.
6. If `verify.record`: record a short local-style session (see `asciinema-record.md`),
   then sanity-check the GIF/MP4.
7. Write `verify-repro-before.md` per `.simple-factory/references/verify.md` (`mode: repro`).
8. Results: `reproduced` | `not_reproduced` | `blocked`.

## Mode: regress (bugs, after fix)

1. If repro was skipped (no before artifact / user said skip) → **skip** product-demo regress and
   record after; log `regress skipped (no repro) — proof via tests`. Continue to **gates**
   (unit + integration/smoke if present) and **acceptance**. Do not claim “fixed” from a demo.
2. Otherwise read `verify-repro-before.md`. Prefer the **same** driver / session shape and
   **same** record backend. If `lanes.worktree` created a worktree, run the driver **there**
   (fixed tree).
3. Re-run against the fixed tree.
4. If `verify.record`: record **after** the same way. Sanity-check the GIF.
5. Write `verify-repro-after.md` (`mode: regress`) with evidence paths.
6. Results: `fixed` | `still_failing` | `inconclusive`. `still_failing` → implement is not done.

## Mode: demo (features)

A feature is proven by **using it**, not by a green test. Same hard rule as above: a local
product run (browser, binary, curl against a live process), never a unit-test command.

1. **Before (when it makes sense).** If the change alters or removes something that exists
   today (a screen, an endpoint, a flag, an output), show the current behavior **before you
   change code**: take the screenshot / run the command and keep the evidence. If nothing
   existed before (a new endpoint, a new command), write `before: n/a: <why>`.
2. **After (always).** Run the **same** driver on the changed code and keep the evidence. A
   feature with no after is not verified.
3. **Pick the driver** with the Local run discovery ladder. For a UI, drive the real app with
   Playwright (`references/playwright-record.md`) and take `before.png` / `after.png`; stubbing
   the backend API is fine when the real backend cannot run locally, but say so in the file.
   For a CLI or API, run it and keep the output or a recording.
4. **If no driver exists** after the ladder (user said skip, nothing to run), write
   `result: blocked` with the `reason:`, and then tests are the proof: behavior tests for the
   feature are required on implement, plus gates and acceptance.
5. Write `verify-demo.md` with these lines (the CLI reads them):

```text
mode: demo
result: verified            # or: blocked
before: evidence/before.png # or: n/a: <why there is no before>
after: evidence/after.png
driver: <the bring-up and steps you ran>
reason: <only when blocked: why, and what the user answered>
```

Leave `before.png` / `after.png` in the run's `evidence/` folder; `simple-factory pr` uploads
them under **Screenshots**. Do not copy evidence into the repository or commit it.

## Mode: gates

Always run after implement — **especially** when repro was blocked.

1. Run the default check:

```bash
simple-factory check
```

2. **If present in the repo**, also run integration and/or smoke the way the repo documents
   them (examples: `make test-integration`, `make smoke`, `just integration`, npm/CI scripts).
   Do not invent targets — only run what exists. Note “not present” when absent.
3. `simple-factory check` writes `verify-gates.md` itself (command, exit, `result: pass|fail`,
   output tail). Do not write or edit that file; a hand-written pass is not what the CLI sees.
   Add integration/smoke results to `verify-acceptance.md` evidence or the verify update.
4. Failures must be fixed or explicitly waived by the user before the code gate. Rerun
   `simple-factory check` after the fix so the record shows `pass`.
5. The record names the code it checked (`tree:`, a git tree id of the working copy, without
   `.simple-factory/`). Any change to the code after that makes `submit code` and `pr`
   refuse it, so run `simple-factory check` last, after the final edit.

## Mode: acceptance

1. Read `problem.md` **Summary** (what “done” looks like) and **Details → Done when** if present.
   If there is no checklist, derive a short one from Summary alone.
2. For each item write one line, in this form (the CLI counts them):

```text
- [pass] A person using the admin UI does not see the queued devices table: after.png shows three tables
- [untested] Cancelling a queued device still works through the API: not run
```

3. Write `verify-acceptance.md`. `fail` and `untested` both block the code gate: test the item,
   fix the change, or ask the user to waive. Do not mark an item `pass` without evidence.

## Orchestrator entry points

- **After problem approve (bugs):** `repro` (+ record before), or **need driver** / blocked →
  tests become the proof path; report the matching user-update.
- **Before implement (features that change something existing):** `demo` before — capture the
  current behavior first.
- **After implement:** `regress` (+ record after) when repro ran, or `demo` after for features;
  always `gates` (unit + integration/smoke if present) and `acceptance`; report
  **`## Simple Factory · verify (after fix)`**; then `submit code` (requires `standards-check.md` from
  the implement lane **and** the verify artifacts above; the CLI refuses otherwise and prints
  what is missing).

Evidence stays in `.simple-factory/conversations/<slug>/evidence/` (git-ignored). The PR lane
uploads it as attachments; never copy it into the repository or commit it.

## Anti-patterns

- Using **unit/integration tests** as the before/after demo (those belong in **gates** only)
- Hiding bring-up (no `make` / compose / binary on screen — reviewers can’t see how you ran it)
- Shipping **looping** GIFs with no MP4 (viewers can’t pause to read output)
- Inventing how to run the service when local-dev isn’t documented
- Claiming fixed without regress when repro ran successfully before
- Skipping gates and saying “tests probably pass”
- Shipping a feature with no demo, or a demo with only a before, because “it is just a small change”
- Writing `verify-gates.md` by hand, or marking acceptance `pass` without evidence
- Using `--waive-verify` without the user saying so in this chat
- Mixing code-review opinions into gates/repro artifacts
- Using asciinema for UI or Playwright for pure CLI
- Uploading asciinema casts with `env: null` values
- Recording a bare flash-exit one-liner that leaves a blank / opaque GIF
- Shipping before/after media without checking they are readable
- Editing intake/problem skills to hard-require verify (keep removable)
