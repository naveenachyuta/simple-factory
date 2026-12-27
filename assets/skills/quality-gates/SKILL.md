---
name: quality-gates
description: >
  Definition of done and the automated gates that keep a codebase on best practices: standard
  make targets, formatting, linting, type checks, architecture/dependency rules, complexity
  limits, tests and coverage, security and dependency scanning, commit and PR hygiene, ADRs, and
  the CI pipeline / pre-commit setup that enforces them. ALWAYS use before declaring any coding
  task done, before committing, pushing, or opening a PR, when setting up or changing CI or
  pre-commit hooks, or when the user asks "is this ready", "set up CI", "add linting", or
  "enforce the architecture".
---

# Quality Gates

Principles only stick when a machine enforces them. This skill defines **done**, the gates that
check it, and how an agent reports the result.

Templates (Makefile, pre-commit, GitHub Actions): [references/ci-templates.md](references/ci-templates.md).

---

## Definition of Done

A change is done only when **all** of these hold:

- [ ] Meets the stated requirement — and nothing beyond it (see `software-principles`).
- [ ] Self-review checklist in `software-principles` passes.
- [ ] Tests added/updated per `software-testing`; regression test for every bug fix.
- [ ] `make check` (or the repo's equivalent) passes locally: format, lint, types, architecture
      rules, unit + contract tests.
- [ ] Integration / smoke tests pass for touched adapters and entrypoints (or the reason they
      couldn't run is stated).
- [ ] No new warnings, no new lint suppressions without a justification comment.
- [ ] No secrets, credentials, or PII in code, logs, tests, or fixtures.
- [ ] Public API / config / behavior changes are reflected in docs, changelog, and
      `AGENTS.md` if agent-relevant.
- [ ] Significant design decisions recorded as an ADR.
- [ ] Diff is small, focused on one concern, and free of unrelated formatting churn.

---

## Standard command contract

Every repository should expose the same verbs so humans, agents, and CI run identical checks.
Use `make`, `just`, `task`, or package scripts — the names matter more than the tool.

| Target | Runs | Speed |
|---|---|---|
| `fmt` | Auto-format all code | seconds |
| `lint` | Formatter check, linters, type checker, architecture rules | seconds |
| `test` | Unit + contract (fakes) + bounded property tests + race detector | < ~2 min |
| `test-integration` | Integration + contract (real adapters) + migration tests | minutes |
| `smoke` | Build artifact, start it, hit health + one critical path | < 2 min |
| `bench` | Benchmarks, compared to a baseline | on demand |
| `fuzz` | Fuzz targets for a fixed time budget | on demand / nightly |
| `security` | Dependency vulnerabilities, secret scan, SAST | minutes |
| `check` | `lint` + `test` — the pre-push gate | < ~3 min |
| `ci` | Everything CI runs, reproducible locally | — |

---

## Automated enforcement

Turn each principle into a check wherever a tool exists. Configure, don't just install — the
defaults are usually too lenient.

| Concern | Go | Python | TypeScript / JS | Rust | Java / Kotlin |
|---|---|---|---|---|---|
| Format | `gofmt`, `goimports` | `ruff format` | `prettier` | `rustfmt` | `spotless` / `ktlint` |
| Lint | `golangci-lint` | `ruff` | `eslint` | `clippy -D warnings` | Error Prone, `detekt` |
| Types | compiler, `go vet` | `mypy --strict` / `pyright` | `tsc --noEmit` (strict) | compiler | compiler |
| Layering / SoC / no cycles | `depguard`, `go-arch-lint` | `import-linter` | `dependency-cruiser`, `eslint-plugin-boundaries` | crate boundaries, `cargo-deny` bans | ArchUnit |
| Complexity (KISS) | `gocyclo`, `gocognit` | `ruff` C901 / `PLR` rules | `eslint` `complexity`, `max-depth` | `clippy::cognitive_complexity` | PMD, detekt |
| Dead code (YAGNI) | `unused`, `deadcode` | `vulture` | `knip`, `ts-prune` | `dead_code` lint (deny) | IntelliJ / PMD |
| Duplication (DRY) | `dupl` | `pylint` duplicate-code | `jscpd` | `jscpd` | PMD CPD |
| Swallowed errors (fail loud) | `errcheck`, `nilerr` | `ruff` `E722`, `BLE001`, `S110` | `eslint` `no-empty`, `@typescript-eslint/no-floating-promises` | `unused_must_use` (deny), `clippy::let_underscore_must_use` | Error Prone, PMD `EmptyCatchBlock` |
| Dependency vulns | `govulncheck` | `pip-audit` | `npm audit` / `osv-scanner` | `cargo audit` | OWASP Dependency-Check |
| Licenses / bans | `go-licenses` | `pip-licenses` | `license-checker` | `cargo-deny` | license-maven-plugin |
| SAST | `gosec`, Semgrep | `bandit`, Semgrep | Semgrep, CodeQL | Semgrep | SpotBugs, CodeQL |
| Secrets | `gitleaks` | `gitleaks` | `gitleaks` | `gitleaks` | `gitleaks` |

### Suggested thresholds

| Metric | Limit |
|---|---|
| Cyclomatic complexity per function | ≤ 10 |
| Cognitive complexity per function | ≤ 15 |
| Function length | ≤ ~50 lines (soft) |
| Nesting depth | ≤ 3 |
| Parameters per function | ≤ 4 |
| File length | ≤ ~400 lines (soft) |
| Line / branch coverage, domain + app code | ≥ 80 % |
| Diff coverage on changed lines | ≥ 90 % |
| Dependency vulnerabilities (high/critical) | 0 |
| Import cycles between modules | 0 |

Soft limits are review triggers, not hard failures. Raise a limit for a specific file only with
a comment explaining why.

### Architecture rules to encode

At minimum, make the build fail when:

- `domain` imports anything from `adapters`, frameworks, or vendor SDKs.
- `app` imports concrete adapters (it should only see ports).
- Any module imports another module's internal/private package.
- An import cycle appears between modules.
- A banned dependency is added (duplicate libraries for the same job, unmaintained or
  incompatible-license packages).

---

## Commit and PR hygiene

- **Small PRs, one concern.** Aim for < ~400 changed lines excluding generated code and
  lockfiles. Split refactors from behavior changes.
- **Conventional commits:** `feat:`, `fix:`, `refactor:`, `test:`, `docs:`, `chore:`, `perf:`,
  `build:`, `ci:`. Imperative subject ≤ 72 chars; body explains *why*.
- **PR description:** what changed, why, how it was tested (commands + results), risks,
  rollback plan for anything deployed.
- **Generated code and formatting-only changes** go in their own commits.
- **Dependencies:** each new dependency is called out in the PR with its justification.

## Architecture Decision Records

Write a short ADR (`docs/adr/NNNN-title.md`) when a decision is hard to reverse or will surprise
the next reader: new external dependency or datastore, new module boundary or port, protocol or
schema choices, deliberate deviations from these skills.

```markdown
# NNNN. <Decision title>
- Status: proposed | accepted | superseded by NNNN
- Context: the forces and constraints.
- Decision: what we chose.
- Alternatives: what we rejected and why.
- Consequences: what becomes easier, what becomes harder.
```

---

## Agent rules

**Never:**

- Claim a gate passed without running it.
- Bypass gates: `--no-verify`, `git commit -n`, `skip ci`, deleting or disabling tests, adding
  blanket `# noqa` / `//nolint` / `@ts-ignore` / `#[allow(...)]`, lowering thresholds.
- Commit secrets, `.env` files, credentials, or large binaries.
- Force-push shared branches or rewrite published history.
- Push, open PRs, or merge without the user's approval.

**Ask first before:**

- Adding a new dependency, datastore, or external service.
- Changing a public API, wire format, database schema, or CI configuration.
- Deleting files that aren't obviously part of the current change.

**Finish report** — end every coding task with:

```text
Summary:   <one or two sentences on what changed and why>
Gates:     make lint PASS | make test PASS (212 passed) | make test-integration NOT RUN (no Docker)
Tests:     added <n> (unit: x, contract: y, property: z); regression for <bug>
Risks:     <anything reviewers should look at closely, or "none known">
Follow-ups: <out-of-scope improvements noticed, not implemented>
```
