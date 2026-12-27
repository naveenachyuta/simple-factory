# Contributing

Thanks for helping. This page says how to build, test and change simple-factory.

## Set up

You need Go (the version in `go.mod`), `git` and [just](https://github.com/casey/just). The GitHub CLI `gh` is only needed for live GitHub operations. macOS and Linux are supported.

```bash
git clone https://github.com/naveenachyuta/simple-factory
cd simple-factory
just check
```

`just check` is the gate every change must pass. It runs, in order:

| Step | Command | What it checks |
|---|---|---|
| Lint | `just lint` | Go files are formatted with `gofmt`, and `go vet` finds nothing |
| Tests | `just test` | Unit and command tests, with the race detector on |
| Smoke | `just smoke` | One fixture, start to finish |
| Eval | `just eval` | Every fixture, start to finish |

CI runs the same steps, plus `staticcheck` and a check that the embedded fixtures match `eval/fixtures`.

## Where things are

| Path | What belongs there |
|---|---|
| `cmd/simple-factory/` | The `main` function, and nothing else |
| `internal/cli/` | The commands. They read arguments, call the packages below, and print |
| `internal/state/` | The state machine: statuses, gates, and the verify rules for the code gate |
| `internal/load/` | `load`, `unload`, `doctor`, and reading `config.toml` |
| `internal/fetch/` | Turning an issue URL, a Slack link or text into `source.json` |
| `internal/worktree/` | Making and removing a run's git worktree |
| `internal/watch/`, `internal/agent/` | Running issues unattended with a headless agent |
| `internal/eval/` | The fixture suite and its scoring |
| `assets/` | Skills, references and templates that `load` copies into a repository |
| `eval/fixtures/` | The fixtures. `assets/eval/fixtures/` is a copy made by `just sync-fixtures` |

## Rules for a change

- **Rules live in the packages, not in the commands.** Anything that decides something (may this gate be passed, is this config valid) goes in `state`, `load` or another package with tests. A command only wires things together.
- **A change to behaviour comes with a test** that fails without it. Test names are sentences that say what must be true.
- **Do not weaken a gate to make something pass.** The CLI refusing a step is the product. If a refusal is wrong, change the rule and its test together.
- **Errors say what to do next.** Name the file, the key or the command the reader should look at.
- **Keep the entire repository public and general.** Use fictitious examples and describe public integrations by name only where needed. `TestPublicAssetsStayVendorNeutral` checks embedded assets for machine-specific paths, private domains and unreviewed URL hosts. To check additional terms, set `SIMPLE_FACTORY_PRIVATE_TERMS` to an absolute path **outside the repo** with one case-insensitive substring per line (`#` comments allowed) and run `go test -count=1 ./internal/eval -run TestPublicAssetsStayVendorNeutral`. Never commit the private list. Check your Git author and committer email before publishing.
- **Skills and the CLI must agree.** If you change a command, a flag or an artifact name, change the skills and references that mention it. The tests in `internal/eval/skills_test.go` pin the wording the CLI relies on.
- **After changing a fixture**, run `just sync-fixtures` and commit both copies.
- **New dependencies need a reason** in the pull request. The CLI has two: `cobra` for commands and `BurntSushi/toml` for `config.toml`.
- **Format with `just fmt`.** Comments say why, in full sentences.

## Changing a skill

Skills are instructions for a coding agent, so a small wording change can change behaviour. Before and after a change to anything under `assets/skills` or `assets/references`:

```bash
just build && ./bin/simple-factory eval run --out eval/results/before.json
# make the change
just build && ./bin/simple-factory eval run --out eval/results/after.json
./bin/simple-factory eval compare eval/results/before.json eval/results/after.json
```

The fixtures are scripted and do not call a model. They prove the CLI and the artifact shapes still fit together, not that an agent follows the new wording. Say in the pull request how you tried the change with a real agent.

## Pull requests

- One topic per pull request, with a title in [Conventional Commits](https://www.conventionalcommits.org) form (`fix: …`, `feat: …`, `docs: …`).
- Add a line to `CHANGELOG.md` under **Unreleased** for anything a user would notice.
- Say what you verified and what you could not.

## Releasing

Versions follow [Semantic Versioning](https://semver.org). The version is the git tag; nothing in the code needs editing.

1. Move the **Unreleased** entries in `CHANGELOG.md` under a new heading for the version and date, and merge that.
2. Tag the merge commit and push the tag:

   ```bash
   git tag v0.2.0
   git push origin v0.2.0
   ```

3. The `Release` workflow runs `just check`, builds binaries for macOS and Linux, and publishes a GitHub release with them and a `checksums.txt`.

`go install github.com/naveenachyuta/simple-factory/cmd/simple-factory@v0.2.0` picks up the same tag.

## Reporting a security problem

See [SECURITY.md](SECURITY.md). Please do not open a public issue for it.
