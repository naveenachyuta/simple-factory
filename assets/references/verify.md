# Verification artifact template

Use for `verify-repro-before.md`, `verify-repro-after.md`, `verify-demo.md`, `verify-gates.md`, or `verify-acceptance.md`.

## Lines the CLI reads

`simple-factory submit code` and `simple-factory pr` read these as `key: value` lines (case
of the key does not matter; bullets and backticks are ignored). Put them near the top.

| File | Lines | Accepted |
|---|---|---|
| `verify-gates.md` | `result:` `tree:` | `pass`, and `tree:` matches the working copy now (no edits since). Written by `simple-factory check`; do not edit |
| `verify-acceptance.md` | one `- [pass\|fail\|untested] item: evidence` per done-when item | at least one item, all `pass` |
| `verify-repro-before.md` | `result:` | `reproduced`, `not_reproduced`, or `blocked` (then also say why) |
| `verify-repro-after.md` | `result:` | `fixed` |
| `verify-demo.md` | `result:` `before:` `after:` `reason:` | `verified` needs `after:` and `before:` (evidence, or `n/a: <why>`); `blocked` needs `reason:` and `verify-fallback.md` |
| `verify-repro-before.md` | `result: blocked` also needs `reason:` and `verify-fallback.md` | |
| `verify-fallback.md` | `- [pass\|fail\|not present] unit\|integration\|smoke: <command or reason>` | unit `pass`; integration and smoke `pass` or `not present` with a reason; none `fail` |
| `verify-waiver.md` | `reason:` | written by `submit code --waive-verify "<reason>"` only |

## Mode
`repro` | `regress` | `demo` | `gates` | `acceptance`

## Driver / command
What was run (for repro/regress/gates). For acceptance, list criteria instead.

For repro/regress: include the **local bring-up** command(s) (`make dev-env`,
`docker compose up`, binary flags, …) plus the steps that hit the bug/fix. Do not list only
a unit-test command.

## Result
- repro: `reproduced` | `not_reproduced` | `blocked`
- regress: `fixed` | `still_failing` | `inconclusive`
- demo (features): `verified` | `blocked`, with `before:` and `after:` evidence (a path, a command and its output, or a one-line description of what was seen)
- gates: `pass` | `fail`
- acceptance: overall `pass` | `fail` | `partial`

## Evidence
Commands, exit codes, short output, or per-criterion notes.

## Recording
When `verify.record` is on:
- **Non-UI (asciinema):** `evidence/before|after.cast` + `.gif`
- **UI (Playwright):** `evidence/before|after.webm` only
- or `record: skipped (disabled)` / `record: blocked (<reason>)`

## Notes
Waivers, flakiness, driver changes, blockers, missing `asciinema`/`agg`.
If repro was blocked: what you searched, whether you asked the user, and their answer (or skip).
