# Pipeline skills (configurable components)

Every **lane role** is fixed (intake → … → PR). The **skill directory name** for each role is
configurable so you can swap in a custom planner, implementer, reviewer, etc.

**This is the only plug-in path.** There is no separate adapters system. To bring your own
reviewer (or any other lane), set that role’s skill name under `[skills]`.

Read `.simple-factory/config.toml` `[skills]`:

| Role | Config key | Default skill | Must still |
|---|---|---|---|
| Orchestrator | `orchestrator` | `simple-factory` | Drive tracks/gates; follow other roles via `[skills]` |
| Intake | `intake` | `simple-factory-intake` | Write `problem.md` (Type bug\|feature\|learn); `submit problem` |
| Learn | `learn` | `learn-new-repository` | Type=`learn` only — explore/Q&A; no implement/PR |
| Context | `context` | `simple-factory-context` | Write `context.md` when `lanes.context` (else unused) |
| Plan | `plan` | `simple-factory-plan` | Write `plan.md`; `submit plan` |
| Implement | `implement` | `simple-factory-implement` | Change code in scope; write `standards-check.md` |
| Verify | `verify` | `simple-factory-verify` | Repro/regress/gates/acceptance when `lanes.verify` |
| Review | `review` | `simple-factory-review` | Write `review.md`; `submit review` |
| PR | `pr` | `simple-factory-pr` | Evidence + `simple-factory pr` |

Enable/disable still lives under `[lanes]` (`context`, `verify`, `autonomous`). `[skills]` only
names **which** skill implements an enabled role.

## Agent rule

1. Resolve names from `[skills]` (missing key → default in the table).
2. At each lane, **read and follow** that skill — do not inline a summary of the default skill
   when a custom one is configured.
3. Custom skills must honor the same **artifacts + CLI commands** for that role (table above).
   Judgment/content can differ (e.g. a different reviewer); illegal transitions still fail in the CLI.
4. `simple-factory load` still installs the **default** bundled skills. Pointing `[skills]` at
   your own folders does not remove the defaults.
5. Extra tools (second-pass bots, impact graphs, scanners) belong **inside** your custom skill —
   compose them there; do not expect a parallel plug-in layer.

## Example: custom reviewer

```toml
[skills]
review = "my-code-reviewer"
```

Put `my-code-reviewer/SKILL.md` under `.agents/skills` for `load --harness agents`,
or `.cursor/skills` / `.claude/skills` for the default installation. That skill
should still produce `review.md` and end with `simple-factory submit review`.

## Example: swap several steps

```toml
[skills]
plan = "my-team-planner"
implement = "my-team-implementer"
review = "my-code-reviewer"
```

Standards roles stay under `[standards]` (principles / testing / quality_gates / onboarding).
