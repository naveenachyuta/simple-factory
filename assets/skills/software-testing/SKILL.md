---
name: software-testing
description: >
  Testing strategy and rules for any language: which tests to write for a change (smoke, unit,
  contract, integration, component, end-to-end, regression, property-based, fuzz, benchmarks,
  load/stress/soak, mutation, snapshot, security, chaos, migration), how to structure them, test
  doubles, coverage, flakiness policy, and what not to test. ALWAYS use when writing or changing
  code that needs tests, adding or reviewing tests, deciding coverage for new code, debugging a
  flaky test, or setting up test stages in CI.
---

# Software Testing

**Goal:** prove the system works as intended, catch regressions before users do, and keep the
suite fast and trustworthy enough that people run it on every change.

- Per-language tools and commands: [references/tooling.md](references/tooling.md)
- Copy-ready examples of every test type: [references/examples.md](references/examples.md)

---

## Core rules (every test, every language)

1. **Test behavior through the public API**, not private methods or internal state. Tests that
   break on a harmless refactor are testing the wrong thing.
2. **One behavior per test.** Asserting several properties of the *same* outcome is fine; packing
   several independent scenarios into one test is not — the first failure hides the rest. For a
   list of cases use the framework's parametrization or subtests so each case is reported
   separately, never a bare loop of asserts.
3. **Arrange / Act / Assert**, visually separated. One Act per test.
4. **Name tests after the behavior:** `rejects_expired_token`, `TestTransfer_InsufficientFunds`.
   The name plus the failure message should explain the bug without opening the file.
5. **Deterministic.** No real clock, randomness, network, or ordering assumptions. Inject a clock
   and seeded RNG through ports. Never `sleep` to wait — poll a condition with a timeout or use
   a synchronization primitive.
6. **Isolated.** Tests don't share mutable state, don't depend on execution order, and can run in
   parallel. Each test creates what it needs and cleans up.
7. **Fast.** Unit tests: milliseconds each; the whole unit suite: seconds.
8. **Keep relevant data inline.** A reader should see the inputs that explain the result without
   chasing fixture helpers. Helpers are for irrelevant mechanics (starting a container, building
   a client), not for hiding domain values. Prefer DAMP over DRY in tests.
9. **Fakes over mocks.** Use the in-memory fake for each port. Use mocks/spies only when the
   interaction itself *is* the behavior (e.g. "an email was sent exactly once").
10. **Don't mock what you don't own.** Wrap third-party APIs in an adapter; mock/fake your port,
    and cover the adapter with an integration test against the real thing.
11. **Every bug fix starts with a failing regression test** that reproduces the bug.
12. **Never weaken a test to make it pass.** Don't delete assertions, loosen tolerances, add
    retries, or mark skip without a linked issue and an explicit note to the user.

---

## The test portfolio

| Type | Proves | Required when | Runs |
|---|---|---|---|
| **Static checks** (format, lint, type check) | Code is well-formed and type-safe | Always | Pre-commit, every CI run |
| **Unit** | A function/class/module behaves correctly in isolation | Any logic (branches, calculations, state transitions, parsing) | Every change; seconds |
| **Contract (port)** | Every implementation of an interface — real adapter *and* fake — honors the same contract (LSP) | Every port with ≥ 2 implementations (real + fake counts) | Every change (fake); integration stage (real) |
| **Integration** | An adapter works against the real dependency (DB, queue, cache, HTTP API) | Every adapter / outbound boundary | CI, using containers (Testcontainers / docker compose) |
| **Component / API** | One service works end-to-end through its own API with external deps faked | Every service entrypoint (HTTP/gRPC/CLI/consumer) | Every change |
| **Consumer-driven contract** | Service A's expectations of service B's API still hold | Services owned by different teams/repos | Both sides' CI |
| **End-to-end** | Critical user journeys work across the deployed system | A handful of revenue/safety-critical journeys only | Pre-release / staging |
| **Smoke** | The build starts and its most critical path responds | Every build artifact and every deployment | Post-build, post-deploy; < 2 min |
| **Regression** | A fixed bug stays fixed | Every bug fix | Lives in the matching unit/integration suite |
| **Property-based** | An invariant holds for *all* generated inputs | Pure logic with invariants: round-trips (encode/decode), idempotence, ordering, conservation (money in = money out), state machines vs. a reference model | Every change (bounded case count) |
| **Fuzz** | No crash, hang, panic, or memory error on arbitrary input | Code that parses/decodes **untrusted** input: parsers, deserializers, protocol handlers, file formats, query languages | Short run in CI; long runs nightly; corpus committed |
| **Benchmark (micro)** | A hot path's latency/allocations don't regress | Performance-sensitive code, or any change claiming a speedup | On demand + nightly; compare against baseline statistically |
| **Load / stress / soak / spike** | Throughput, latency SLOs, breaking point, leaks over time | Services before launch, capacity changes, major dependency changes | Pre-release, scheduled |
| **Mutation** | The tests actually detect bugs (test-suite quality) | Core domain modules; periodically, not per commit | Nightly / weekly on changed modules |
| **Snapshot / golden** | Large stable outputs (rendered text, generated code, serialized payloads) don't change unintentionally | Output too large to assert by hand | Every change; diffs reviewed, never blindly updated |
| **Security** | No known-vulnerable deps, secrets, injection, or authz gaps | Always (SAST, dependency + secret scanning); DAST for web services | Every CI run; DAST scheduled |
| **Concurrency / race** | No data races or deadlocks | Any shared-state concurrent code | Every CI run (race detector) |
| **Migration** | Schema migrations apply cleanly forward (and back, if supported) on realistic data | Every schema change | CI integration stage |
| **Chaos / fault injection** | System degrades gracefully when dependencies fail or slow down | Distributed systems with resilience requirements (timeouts, retries, circuit breakers) | Staging, scheduled |
| **Accessibility / visual** | UI is usable and visually stable | User-facing UI | CI for UI packages |

### Shape of the suite

Many unit + contract tests, a solid layer of integration/component tests, a few end-to-end
tests, and smoke tests at every deployment boundary. If an end-to-end test catches a bug, add a
lower-level test that would have caught it faster.

---

## Deciding what to write for a change

| You changed… | Write / update |
|---|---|
| Pure domain logic | Unit tests; property tests if there is an invariant |
| A use case / orchestration | Unit tests with fakes for every port |
| A new port (interface) | Contract suite + in-memory fake that passes it |
| An adapter (DB, HTTP client, queue) | Run the contract suite against it in an integration test with the real dependency |
| An API endpoint / handler | Component test through the real router with fakes behind it; update consumer contracts |
| A parser / decoder / anything reading untrusted bytes | Unit tests for known cases + fuzz target + property round-trip |
| A hot path, or a claim of "faster" | Benchmark before and after; include the comparison in the PR |
| A bug | Failing regression test first, then the fix |
| Error handling / failure paths | Test that each failure surfaces: error returned or raised, correct status code, metric incremented, degraded flag set. Test that a bad batch item is recorded, not dropped. |
| Config loading / startup | Test that invalid or missing config fails at boot with every problem listed; smoke test that the process exits non-zero |
| Concurrency | Unit tests under the race detector; stress test with many goroutines/threads |
| Schema / migration | Migration test against a real database |
| Deployment / config / startup | Smoke test |
| UI | Component tests + accessibility checks; visual snapshot if layout matters |

---

## Test doubles

| Double | What it is | Use for |
|---|---|---|
| **Dummy** | Placeholder, never used | Filling unused parameters |
| **Stub** | Returns canned answers | Driving a code path (e.g. "repository returns not-found") |
| **Fake** | Working lightweight implementation (in-memory repo) | Default choice for ports |
| **Spy** | Records calls for later assertions | Verifying an interaction that *is* the behavior |
| **Mock** | Pre-programmed expectations that fail on mismatch | Sparingly; over-mocking couples tests to implementation |

Fakes live next to the real adapters (e.g. `adapters/memory/`) and must pass the same contract
suite, so tests that use them stay honest.

---

## Contract tests: making "replaceable" provable

For every port, write **one** test suite parameterized over implementations. The in-memory fake
runs it in the fast unit stage; each real adapter runs it in the integration stage against a real
dependency. A new implementation is done when it passes the suite unchanged. See
[references/examples.md](references/examples.md#contract-test-suite).

---

## Coverage

- Coverage is a **floor and a flashlight, not a goal.** Use it to find untested logic, never as
  a reason to write assertion-free tests.
- Suggested floors: **≥ 80 % line and branch coverage on domain and application code**,
  **≥ 90 % on changed lines** (diff coverage). Adapters are covered by integration tests;
  generated code and `main` wiring are excluded.
- Use mutation testing on core modules to check that covered code is actually *asserted*.

## What not to test

- Trivial data holders with no logic, getters/setters, generated code, framework internals,
  and third-party libraries themselves.
- Private helpers directly — test them through the public API that uses them.
- Branches that are unreachable given the caller's guarantees. If something looks like it needs
  a test but can't reasonably have one, say so explicitly instead of writing a contrived test.

## Flaky tests

- A flaky test is a bug — in the test or in the code. Find the root cause (shared state, timing,
  ordering, real clock/network, resource contention).
- Reproduce with repetition (`-count=100`, `--repeat`, `pytest-repeat`) and with parallelism
  toggled.
- If it can't be fixed immediately: quarantine it with a linked issue and an owner. Never "fix"
  by adding sleeps, retries, or longer timeouts without understanding why.
- Before blaming your change, re-run the failing test in isolation and on the base branch.

## Layout and naming

- Follow the language's convention for unit test placement (same file/module in Rust, `_test.go`
  next to the code in Go, `tests/` mirror tree in Python, colocated `*.test.ts` in TS).
- Separate slow suites so they can be selected: `tests/integration/`, `tests/e2e/`,
  `tests/contract/`, `fuzz/`, `bench/`, or build tags / markers (`//go:build integration`,
  `@pytest.mark.integration`, `#[ignore]`).
- Commit fuzz corpora and golden files. Every fuzz crash becomes a regression test.

## CI stage order

Fail fast — cheapest checks first:

1. Format, lint, type check, architecture rules
2. Unit + contract (fakes) + property tests (bounded) + race detector
3. Build artifact → **smoke test the artifact**
4. Integration + contract (real adapters) + migration + component tests
5. Security scans (dependencies, secrets, SAST)
6. Deploy to staging → **smoke test** → end-to-end
7. Scheduled: long fuzz runs, benchmarks vs. baseline, load/soak, mutation, chaos, DAST

## Agent finish protocol for tests

- Run the tests you wrote **and** the existing suite for the touched modules. Report the exact
  commands and the pass/fail counts.
- Never claim tests pass without running them. If you couldn't run a stage (no Docker, no
  network), say so explicitly.
- If a pre-existing test fails, confirm it also fails on the base branch before reporting it as
  unrelated.
