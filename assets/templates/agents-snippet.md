## Simple Factory

**MANDATORY — default for ship work in this repo (any coding agent).**
This block is the **source of truth** for Cursor, Claude Code, Codex, and other harnesses
(see `.simple-factory/references/harness-hooks.md`). Harness-specific files only point here.

Classify asks per `work-kinds.md` and `[lanes].learn`:

| Type | When | Track |
|---|---|---|
| `bug` | Something is broken vs expected | Ship — full gates + repro/regress demos |
| `feature` | Add/extend behavior to ship | Ship — full gates (no bug repro) |
| `learn` | Explain / explore / Q&A / “what if …” | **Only if `lanes.learn = true`** |

When **`lanes.learn = false`** (default): the learn track is **ignored completely**. Adhoc
questions and exploration are answered by the coding agent **directly** — do **not** start the
pipeline, do **not** set Type=`learn`.

1. Run `simple-factory doctor` (or tell the user to `simple-factory load` if not loaded).
2. For bug/feature: follow `[skills].orchestrator` and the CLI gates. Do **not** freestyle a
   one-shot fix.
3. Only skip the pipeline when the user explicitly says so this turn, or the ask is non-ship
   Q&A while learn is disabled.

**Lane skills are configurable** via `[skills]` (see `pipeline-skills.md`) — that is the only
plug-in path (e.g. `review = "my-code-reviewer"`).

**Problem gate first** (ship track) — no repo exploration until the problem is approved.

**Plain language everywhere:** `.simple-factory/references/plain-language.md`.

**Approvals:** `approve … --user-said-yes` only after an explicit user yes; autonomous uses
`--agent-judgment`.

### Engineering standards (ship track)

Resolve from `[standards]`: principles / testing / quality_gates. Read principles + testing
**before** product edits; write `standards-check.md` before `submit code`.

### Optional lanes

- `lanes.context` — context.md before plan (default off)
- `lanes.verify` — repro/regress (bugs), demo (features), gates, acceptance. Demos = local product run, not unit tests. Nothing ships unverified: `submit code` refuses until these pass, and only the user can waive
- `lanes.worktree` — ship implement/verify/PR in a dedicated git worktree (default **on**)
- `lanes.learn` — learn track (default **off** — Q&A stays outside the pipeline)
