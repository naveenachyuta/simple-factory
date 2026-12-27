---
name: simple-factory
description: >
  DEFAULT workflow in a repo where simple-factory load has been run. For bug/feature ship
  work: gated plan → implement → review → PR. Learn track (explore/Q&A) only if lanes.learn
  is true; when false, answer those questions directly outside the pipeline. Use for fixes,
  features, GitHub/Slack links, or file pointers. Skip only if the user explicitly opts out.
  Supports autonomous mode. Lane skills configurable via [skills].
---

# simple-factory — orchestrator

Thin sequencer. Resolve each lane’s skill from `.simple-factory/config.toml` `[skills]`
(see `references/pipeline-skills.md` and `references/work-kinds.md`); read and follow that
skill — never inline a summary of what it would do. Drive ship-track gates only through the
`simple-factory` CLI.

**Plain language (everywhere):** follow `.simple-factory/references/plain-language.md`.

**User updates:** at each lane boundary / gate, format messages per
`.simple-factory/references/user-updates.md`. **Every finished step ends with `next:`.**

**Standards (ship track — plan/implement/review):** resolve from `[standards]` per
`references/standards.md`. Read and apply principles + testing + quality_gates.

## Work kinds (pick one track)

Read `lanes.learn` and `work-kinds.md`. After intake, read **Type** from `problem.md`:

| Type | Track | What runs |
|---|---|---|
| `bug` | **Ship** | Full gates + verify·repro/regress demos |
| `feature` | **Ship** | Full gates + verify·demo (before and after when it changes something that exists, else at least after); skip bug repro/regress |
| `learn` | **Learn** | Only if `lanes.learn = true` — explore skill; no implement/PR |

If `lanes.learn = false` (default): **ignore the learn track completely**. Explain / explore /
“what if” / onboard questions are **not** pipeline work — answer in chat with the coding agent
directly (do not `start`, do not set Type=`learn`). Only bug/feature enter the pipeline.

## Resolve lane skills

| Role | Config key | Default |
|---|---|---|
| Intake | `intake` | `simple-factory-intake` |
| Learn | `learn` | `[standards].onboarding` or `learn-new-repository` |
| Context | `context` | `simple-factory-context` |
| Plan | `plan` | `simple-factory-plan` |
| Implement | `implement` | `simple-factory-implement` |
| Verify | `verify` | `simple-factory-verify` |
| Review | `review` | `simple-factory-review` |
| PR | `pr` | `simple-factory-pr` |

## Preconditions

```bash
simple-factory doctor
```

If not loaded, tell the user to run `simple-factory load` (or `simple-factory load --harness agents`
for `.agents/skills` and `AGENTS.md` only) and stop. GitHub CLI is optional for local gates.

Keep the slug printed by `start`. **Pass the same slug to every run command**, including those
shown in shorthand in other skills: `simple-factory submit problem <slug>`,
`simple-factory check <slug>`, `simple-factory approve code <slug> --user-said-yes`.
Never infer approval from a different conversation. See `references/worktree.md`.

## Mode: human vs autonomous

| Mode | How enabled | At each gate |
|---|---|---|
| **Human** (default) | `lanes.autonomous = false` | Approve / Revise / Stop → then `approve … --user-said-yes` |
| **Autonomous** | `lanes.autonomous = true` **or** `start --autonomous` | Self-check → `approve … --agent-judgment` |

## Lanes

Below, “follow **`<role>`**” means: open the skill named in `[skills].<role>` and follow it.

### Shared: start + intake

1. **Start** — only for ship work (bug/feature), or learn when `lanes.learn = true`.
   `simple-factory start [--autonomous] <url|text>` then follow **intake** only
   (source → `problem.md`; **no code exploration**). Human: stop at problem gate.
   Autonomous: self-approve and continue.

### Learn track (Type = `learn`, only if `lanes.learn = true`)

If `lanes.learn = false`: do not enter this section. Log `lane:learn skipped (disabled)` if a
run somehow has Type=`learn`, and stop.

2. Resolve **learn** skill (`[skills].learn`, else `[standards].onboarding`, else
   `learn-new-repository`). Follow it (repo exploration **allowed** now). Answer in chat;
   optional brief under `.simple-factory/conversations/<slug>/`.
3. Present **`## Simple Factory · learn (done)`** from `user-updates.md`. **Stop.**
4. To ship something later: start a `bug`/`feature` run.

### Ship track (Type = `bug` | `feature`)

2. **Verify · repro** — if Type is `bug` and `lanes.verify` is true, follow
   **verify** mode `repro` (local-run ladder: source → docs → **ask user** → then run or
   block). Otherwise skip.
3. **Context** — if `lanes.context = true`, follow **context**. Else skip.
4. **Plan** — follow **plan** (brief for bug/feature). Human: plan gate. Autonomous: continue.
5. **Verify · demo before (features)** — if Type is `feature`, `lanes.verify` is true, and the
   change alters something that exists today (a screen, endpoint, output), capture the **before**
   now with **verify** mode `demo`, before any product edit.
6. **Implement** — follow **implement**: `simple-factory worktree` when `lanes.worktree`
   (default on); read principles + testing; edit in the worktree; `standards-check.md`.
7. **Verify · after** — if `lanes.verify`: `regress` (bugs) or `demo` after (features), `gates`
   (`simple-factory check` writes the record), `acceptance` **in the same worktree**. If the
   local run cannot be made to work (no driver, or it fails after two real attempts), use the
   verify **fallback**: blocked plus `verify-fallback.md` with unit, integration and smoke. Then
   `submit code`: the CLI refuses until these artifacts exist and pass, so a skipped verify
   cannot reach the gate. Only the user can waive (`--waive-verify "<reason>"`). Human: code
   gate. Autonomous: continue.
8. **Review** — follow **review**. Human: review gate. Autonomous: continue if approve.
9. **PR** — follow **pr**. For a local-only workflow stop at `review_approved` and report the
   reviewed branch and checkout. Do not publish without a configured GitHub destination.

Resume: `simple-factory resume <slug>` and continue from the printed next action.

## Fast lane (human mode only)

At the problem gate, for a simple change, also ask whether to use the fast lane (see
`user-updates.md`), naming the skipped steps: repro, context, plan + plan gate, review (subagent +
gate). Only if the user approves the problem **and** picks the fast lane:

```bash
simple-factory approve problem <slug> --user-said-yes --fast
```

Then go straight to implement (worktree, standards, `standards-check.md`), verify **gates** and
**acceptance** (repro/demo not required), `submit code`, the code gate (`approve code
--user-said-yes` jumps to `review_approved`), then **pr**. Do not write `plan.md` or `review.md`.
**Autonomous: never offer it** — the CLI refuses `--fast`; run the full process.

## Gates (ship track, human mode)

For code or review corrections, run `simple-factory revise code <slug>` or
`simple-factory revise review <slug>` before editing. Repeat implementation, verification
and downstream approvals. See `references/state-machine.md`.

Ask Approve / Revise / Stop. Only on explicit yes this turn:

```bash
simple-factory approve <gate> <slug> --user-said-yes
```

Autonomous:

```bash
simple-factory approve <gate> <slug> --agent-judgment
```

Never use `--user-said-yes` without a real user yes. Never use `--agent-judgment` unless
`status` shows `autonomous: true`. Never edit `meta.json` by hand.
