# AGENTS.md

`simple-factory` is a public, MIT-licensed Go CLI and embedded skill pack that enforces a gated coding workflow for AI coding agents on any Git repository.

## Repo map

| Path | What belongs there |
|---|---|
| `cmd/simple-factory/` | CLI entrypoint (`main` only) |
| `internal/cli/` | Cobra commands (`start`, `status`, `resume`, `submit`, `approve`, `reject`, `worktree`, `check`, `pr`, `run`, `watch`, `agent`, `load`, `unload`, `doctor`, `eval`). Thin wiring only |
| `internal/state/` | State machine, run metadata (`meta.json`), gate transitions, verify rules (`verify-*.md`), and `VerifyReport` |
| `internal/load/` | `load`, `unload`, `doctor`, TOML config parsing (`config.toml`), and harness hook upserts |
| `internal/fetch/` | Turns GitHub issue URLs, Slack permalinks, or raw text into `source.json` |
| `internal/worktree/` | Creates, links, resolves, and removes sibling git worktrees (`<repo>-simple-factory-<slug>`) |
| `internal/repoutil/` | Git helpers: repo root, `WorkTreeHash` (tree snapshot for stale-gate checks), `DirtyPaths` |
| `internal/watch/`, `internal/agent/` | Unattended issue watcher (`watch`), GitHub trust/relabel checks, and headless agent runners (`claude`, `cursor`, `custom`) |
| `internal/eval/` | Scripted fixture harness, markdown structure scorers, regression comparator, and skill wording contract tests |
| `assets/` | Embedded skills (`assets/skills/`), references (`assets/references/`), templates (`assets/templates/`), and synced eval fixtures (`assets/eval/fixtures/`) |
| `eval/fixtures/` | Source of truth for scripted eval fixtures (mirrored into `assets/eval/fixtures/` via `just sync-fixtures`) |

See `README.md` for user-facing behavior and `CONTRIBUTING.md` for release and PR conventions.

## Dev loop

`just check` is the pre-merge gate every change must pass.

```bash
just check                      # lint + go test -race + build + smoke + full eval suite
just lint                       # gofmt check + go vet ./...
just fmt                        # gofmt -w .
just test                       # go test -race ./...
just smoke                      # single fast e2e fixture (trivial-bug)
just eval                       # sync-fixtures + build + run all eval fixtures
just sync-fixtures              # mirror eval/fixtures -> assets/eval/fixtures
staticcheck ./...               # CI also runs staticcheck
```

Targeted package tests:

```bash
go test -race -v ./internal/state/...
go test -race -v ./internal/cli -run TestWatchOnceEndToEndFromIssueToMergedPRCleanup
```

## How the pipeline works (in target repos)

- **Adhoc Q&A / exploration:** When `lanes.learn = false` (default), ignore the pipeline and answer directly in chat.
- **Ship track (`bug` | `feature`):** `start` → intake (`problem.md`, no code recon) → problem gate → (`bug`: `verify·repro`) → optional `context` → `plan` → plan gate → (`feature` changing existing behavior: `verify·demo` before) → `worktree` + `implement` (`standards-check.md`) → `verify` (`regress`/`demo` after, `simple-factory check` → `verify-gates.md`, `verify-acceptance.md`) → code gate → zero-context `review` → review gate → `pr` (draft PR).
- **Fast lane (human mode only):** `approve problem --user-said-yes --fast` skips repro/demo, context, plan, and review; still requires worktree, `standards-check.md`, `verify-gates.md`, `verify-acceptance.md`, code gate, and draft PR.
- **Autonomous mode:** `start --autonomous` or `lanes.autonomous = true` self-approves gates with `--agent-judgment`. Refuses `--fast` and `--waive-verify` (uses `result: blocked` + `verify-fallback.md` instead).
- **Unattended (`watch` / `run`):** `simple-factory watch` polls open issues with `[watch] label` (default `"agent"`), verifies the labeller has write access, drives an autonomous run to a draft PR, comments results, retries up to `[watch] attempts`, and removes the worktree and local branch after merge.

## Rules & invariants

1. **Keep rules in packages, not commands.** Decision logic belongs in `internal/state`, `internal/load`, `internal/watch`, `internal/worktree`, or `internal/repoutil` with unit tests. `internal/cli` only parses flags, calls package functions, and formats output.
2. **Never weaken a gate to make something pass.** The CLI refusing an unverified or out-of-order transition is the product. If a rule legitimately changes, update the rule, skills/references, and tests together.
3. **Skills and CLI must stay in sync.** Any change to a command, flag, artifact filename, or gate rule must update `assets/skills/` and `assets/references/`. `internal/eval/skills_test.go` enforces the wording contracts.
4. **Keep `assets/` and the repo 100% public and vendor-neutral.** Never put private repository, internal tool, or company names anywhere in the repo (`TestPublicAssetsStayVendorNeutral` enforces this on `assets/`).
5. **Always run `just sync-fixtures` after editing `eval/fixtures/`.** CI fails if `assets/eval/fixtures/` differs (including untracked files).
6. **Tests for every behavior change.** Test names are sentences describing what must be true. Run with `-race`.
7. **Errors tell the reader what to do next.** Name the file, config key, or command to fix the problem.
8. **Minimal dependencies.** The module only uses `github.com/spf13/cobra` and `github.com/BurntSushi/toml`. Justify any new dependency in the PR.

## Repo-local skills

Canonical skills live in `.agents/skills/` and are symlinked into `.claude/skills/` and `.cursor/skills/` (using names that do not collide with `simple-factory load`).

| Skill | When to use |
|---|---|
| `edit-pipeline-skill` | Changing any skill under `assets/skills/` or reference under `assets/references/` |
| `add-eval-fixture` | Adding or updating a scripted eval fixture under `eval/fixtures/` or scorer in `internal/eval/` |
