# Harness hooks (agent-agnostic)

The pipeline is **coding-agent agnostic**. Enforcement lives in portable files; harness-specific
hooks only point back to them.

| File | Audience | Role |
|---|---|---|
| **`AGENTS.md`** (marked block) | **All agents** (Cursor, Claude Code, Codex, Copilot, …) | **Source of truth** — mandatory pipeline for bug/feature work |
| `CLAUDE.md` (marked block) | Claude Code | Short pointer → follow `AGENTS.md` |
| `.cursor/rules/simple-factory.mdc` | Cursor | `alwaysApply` pointer → follow `AGENTS.md` |
| `.cursor/skills` + `.claude/skills` | Cursor + Claude | Lane skill bodies (same content) |

`simple-factory load` uses the layout above on first install. If `CLAUDE.md` and `AGENTS.md`
are links to the same file, the loader writes the full `AGENTS.md` block once. It leaves a
preexisting Cursor rule alone; make sure your rule points to `AGENTS.md`.

For a generic-only install, run `simple-factory load --harness agents`. It installs skills in
`.agents/skills` and uses only `AGENTS.md`; it does not install Cursor or Claude hooks or skills.
Both layouts use `.simple-factory/config.toml` and `.simple-factory/references/`. The manifest
(`.simple-factory/loaded.json`) remembers the layout for `load`, `doctor` and `unload`. To
switch, run `simple-factory unload` and then install with the desired command.

## Refresh and removal

- When an earlier installation is detected, follow the unload instructions printed by
  `simple-factory load` before installing. Old runs, settings and watcher state are not imported.
- `simple-factory load` refreshes the marked blocks and generated references. Keep your own
  instructions outside the markers. Fix unmatched, reversed or duplicate markers before loading
  or unloading.
- `load --upgrade` refreshes managed pipeline skills. Only `load --upgrade-standards` overwrites
  bundled standards files, including those in preexisting directories. It does not claim those
  directories for removal. `load --force` replaces pipeline skill directories, including local
  additions; back them up first.
- `simple-factory unload` removes unchanged managed skills, marked blocks, the loader-created
  Cursor rule and the manifest. It reports modified items it leaves behind. Config, references,
  run history and `.gitignore` entries remain.
- `simple-factory doctor` checks hooks, shipped references and skills for enabled lanes.
  Missing `gh` is a warning for local work; GitHub issues, PRs and `watch` require GitHub CLI.

Custom skills via `[skills]` / `[standards]` still work under any harness — the agent resolves
names from `.simple-factory/config.toml` and reads those skill folders in the selected layout.
