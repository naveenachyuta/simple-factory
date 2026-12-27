# AGENTS.md

<!--
Template. Replace every <placeholder>, delete sections that don't apply, and keep this file
short: it is loaded into every agent session. Put depth in skills, link to them from here.
-->

Instructions for AI coding agents working in this repository. Humans: see `README.md`.

## Project

- **What it is:** <one sentence: what the system does and for whom>
- **Stack:** <language + version>, <framework>, <datastore>, <messaging>, <deploy target>
- **Entry points:** <`cmd/server/main.go`, `src/myapp/__main__.py`, ...>

## Commands

Always use these targets — CI runs exactly the same ones.

| Task | Command |
|---|---|
| Install dev tools | `make tools` |
| Format | `make fmt` |
| Lint + types + architecture rules | `make lint` |
| Unit + contract tests | `make test` |
| Single test | `<go test ./pkg -run TestName>` / `<pytest tests/x.py::test_name>` |
| Integration tests (needs Docker) | `make test-integration` |
| Smoke test | `make smoke` |
| Benchmarks / fuzz | `make bench` / `make fuzz` |
| Security scans | `make security` |
| **Pre-push gate** | `make check` |
| Run locally | `<make run / docker compose up>` |

## Architecture

```
<src>/
  domain/      pure business rules — no I/O, no framework or vendor imports
  app/         use cases; declares the ports (interfaces) it needs
  adapters/    implementations of ports: http/, <db>/, <queue>/, memory/ (fakes)
  main         composition root — the only place concrete adapters are constructed
tests/
  contract/    one suite per port, run against every implementation
  integration/ adapters against real dependencies (Testcontainers)
```

- Dependencies point inward: `main → adapters → app → domain`. Enforced by `<tool>` in `make lint`.
- Every external dependency (DB, HTTP APIs, queues, filesystem, clock, randomness, env) is
  behind a port owned by its consumer, with a real adapter, an in-memory fake, and a contract
  test suite both pass.
- Key decisions live in `docs/adr/`. Read the relevant ADR before changing a boundary.

## Engineering principles

Full rules: the `software-principles` skill. Non-negotiable summary:

- **KISS** — simplest code that works; plain functions and data before patterns and frameworks.
- **YAGNI** — build only what's asked; no speculative options, hooks, or abstractions.
- **DRY** — one home per piece of *knowledge*; extract on the third repetition, not the second.
- **SoC** — parsing, business rules, persistence, and transport live in separate layers.
- **LoD** — talk to direct collaborators only; no `a.b().c().d()`; pass the narrowest input.
- **SOLID** — one reason to change per module; extend via new implementations; implementations
  are substitutable; small consumer-owned interfaces; depend on abstractions, wire concretes in
  `main`.
- **Fail fast, fail loud.** Validate config at boot and crash on any problem. Never swallow an
  error. At runtime, scale the response to what failed: fail the request, or degrade with a log
  and a metric. One bad request never crashes the process.
- **Modularity** — small public surface per module, no cross-module internals, no cycles,
  no vendor types across ports, no globals or service locators.
- **Interfaces only at real seams** — not one per class.
- Match existing conventions in the file you're editing; consistency beats preference.

## Testing

Full rules: the `software-testing` skill.

- Every behavior change ships with tests; every bug fix starts with a failing regression test.
- Unit tests for logic; contract tests for every port; integration tests for every adapter;
  component tests for every entrypoint; smoke test for every artifact and deploy.
- Property tests for invariants; fuzz targets for anything parsing untrusted input; benchmarks
  for hot paths and any performance claim.
- Test behavior via public APIs. One behavior per test. Deterministic: inject clock and RNG,
  never `sleep`. Fakes over mocks. Keep relevant data inline.
- Never weaken, skip, or delete a test to get green.

## Boundaries

**Always**
- Read the surrounding code and tests before editing.
- Make the smallest change that fully meets the request.
- Run `make check` before declaring done and report results.

**Ask first**
- Adding a dependency, datastore, or external service.
- Changing a public API, wire format, DB schema, migration, or CI config.
- Deleting files or large refactors outside the requested scope.

**Never**
- Commit secrets, `.env` files, credentials, or PII.
- Bypass gates (`--no-verify`, blanket lint suppressions, lowering thresholds, skipping tests).
- Swallow errors (empty catch, ignored `err`, default values hiding failure).
- Edit generated code by hand (`<path/to/generated>`); regenerate with `<command>`.
- Force-push, rewrite shared history, push, or merge without approval.
- <project-specific landmines, e.g. "never call the payments sandbox from tests">

## Definition of done

Full checklist: the `quality-gates` skill.

1. Requirement met — nothing more.
2. Self-review checklist passes (principles above).
3. Tests added/updated; `make check` passes; integration/smoke run for touched boundaries.
4. No new warnings or unjustified suppressions.
5. Docs / changelog / ADR / this file updated if behavior, config, or architecture changed.
6. Finish with a report: summary, gates run with results, tests added, risks, follow-ups.

## Git and PRs

- Branch: `<type>/<short-description>`; commits: Conventional Commits (`feat:`, `fix:`, ...).
- One concern per PR, ideally < ~400 changed lines; refactors separate from behavior changes.
- PR description: what, why, how tested (commands + results), risks, rollback.

## Project-specific notes

<!-- Things an agent can't infer from the code. Keep each to one line. -->
- <e.g. "Money is always integer cents (`domain/money.py`); never use floats.">
- <e.g. "Timestamps are UTC everywhere; convert only at the HTTP boundary.">
- <e.g. "`make test-integration` needs Docker running; on CI it uses the runner's Docker.">
