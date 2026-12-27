# Changelog

What changed for people who use simple-factory. The format follows [Keep a Changelog](https://keepachangelog.com), and versions follow [Semantic Versioning](https://semver.org).

## Unreleased

No version has been tagged yet. The first tag will collect everything below.

### Added

- `load --harness agents` installs generic skills and `AGENTS.md` without editor-specific hooks. Local gates work without `gh`.
- `revise code` and `revise review` archive superseded evidence and reopen implementation for fresh approvals.
- Draft publication records the exact commit and base branch. Interrupted attempts can recover a matching existing PR.
- `simple-factory doctor` prints the `check_command` it will run and warns about keys in `config.toml` it does not know, such as a misspelled lane.
- Release builds: pushing a `v*` tag publishes macOS and Linux binaries with checksums. `simple-factory --version` reports the tag.
- `CONTRIBUTING.md`, `SECURITY.md` and this changelog.
- An opt-in fast lane for simple changes (`approve problem --user-said-yes --fast`).
- `watch` logs each phase of a run, follows the PR after it opens, and starts an issue over when its label is added again.
- Eval fixtures for a feature, a verified bug, a rejected-then-revised plan and a bad problem statement, with checks on the shape of each artifact.

### Changed

- Renamed the CLI, Go module, skills, and releases to `simple-factory`. New runs live in `.simple-factory/`. See the [migration steps](README.md#moving-from-coding-pipeline) before switching an existing repo.
- Pasted requests and non-issue URLs no longer supply public source lines or branch names. PR templates retain verification disclosures.
- Ambiguous commands require a run slug. Watchers checkpoint before launch and preserve unpublished commits during merge cleanup.
- Loader preflight protects shared instructions and existing files; `--upgrade` no longer refreshes standards. `doctor` checks generated references.
- Positive evals require implementation changes and independent acceptance tests. `just sync-skills` now requires explicit `SKILLS_SRC`.
- `config.toml` is read with a real TOML parser. A file that is not valid TOML, or a `[watch]` value that cannot be used (for example `attempts = 0` or `interval = "soon"`), now stops the command with an error naming the file and the key. Before, such values were silently replaced by defaults.
- Booleans in `[lanes]` must be `true` or `false`. `"true"` in quotes and `1` are no longer accepted.
- `check_command` is read only as a top-level key, where the template puts it. A trailing comment on that line is no longer taken as part of the command.
- The draft PR is titled `feat: …` when the problem's Type is feature. It was always `fix: …`.
- `reject` accepts only `problem`, `plan`, `code` or `review` as the gate.
- Lane skills are set only through `[skills]` in `config.toml`. The separate adapters folder is gone.
- PR evidence is attached from the run folder instead of being committed to the branch.
- A passing `simple-factory check` counts only for the code it ran on. `check` records a git tree id of the working copy in `verify-gates.md`, and `submit code` and `pr` refuse the record once any file has changed since. Run `check` after the last edit.
- `[verify]` keeps only `record`. `repro`, `regress`, `gates`, `acceptance` and `security` are gone: they never changed what the CLI required, and `lanes.verify` alone decides what must be proven. `doctor` warns when a config still sets them.

### Fixed

- A run name that would leave the conversations folder, such as `../x`, is refused.
- `meta.json` and `metrics.json` are replaced in one step, so a crash or a watcher reading at the same moment cannot see half a file.
- `load` adds a `.gitignore` entry even when the same text appears inside another line, and reports a write error instead of ignoring it.
- `start -` no longer suggests reading from standard input, which was never supported.
- Uploading PR evidence gives up after two minutes instead of hanging.
- When git refuses to remove a worktree that holds uncommitted work, the worktree keeps its link to the run folder.
- `load` detects the repository's own task runner for `check_command`.
