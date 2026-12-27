# Testing tooling by language

Prefer whatever the repository already uses. Use these defaults only when starting fresh.
Always run commands through the repo's own entry points (`make test`, `npm test`, `just test`)
when they exist.

## Tools

| Test type | Go | Python | TypeScript / JS | Rust | Java / Kotlin |
|---|---|---|---|---|---|
| Unit | `testing` | `pytest` | `vitest` / `jest` | built-in `#[test]` | JUnit 5 |
| Property-based | `pgregory.net/rapid` | `hypothesis` | `fast-check` | `proptest` | `jqwik` |
| Fuzz | native `go test -fuzz` | `atheris`, `hypothesis` | `@jazzer.js/core` | `cargo-fuzz` (libFuzzer) | Jazzer |
| Benchmark | `testing.B` + `benchstat` | `pytest-benchmark` | `vitest bench`, `tinybench` | `criterion`, `divan` | JMH |
| Integration (real deps) | `testcontainers-go` | `testcontainers-python` | `testcontainers` (node) | `testcontainers` (rs) | Testcontainers |
| Consumer-driven contract | `pact-go` | `pact-python` | `@pact-foundation/pact` | `pact_consumer` | Pact JVM |
| Snapshot / golden | `goldie`, `cupaloy` | `syrupy` | built-in `toMatchSnapshot` | `insta` | ApprovalTests |
| Coverage | `go test -coverprofile` | `pytest-cov` | `vitest --coverage` (v8) | `cargo-llvm-cov` | JaCoCo |
| Mutation | `gremlins` | `mutmut` | Stryker | `cargo-mutants` | PIT |
| Race / concurrency | `go test -race` | `pytest-xdist` (isolation), thread sanitizers in C exts | — | `loom`, `cargo miri test` | jcstress |
| HTTP mocking at the boundary | `httptest` | `respx`, `responses` | `msw` | `wiremock` | WireMock |
| E2E (web) | Playwright | Playwright | Playwright | Playwright | Playwright |
| Load / stress / soak | k6, Vegeta, Locust, Gatling (language independent) |||||
| Chaos | Toxiproxy (per test), Chaos Mesh / Litmus (Kubernetes) |||||
| DAST | OWASP ZAP |||||

## Common commands

### Go

```bash
go test ./...                                   # unit
go test -race -count=1 ./...                    # race detector, no cache
go test -tags=integration ./...                 # integration (build-tagged)
go test -run=^$ -fuzz=FuzzParse -fuzztime=30s ./parser
go test -run=^$ -bench=. -benchmem -count=10 ./... > new.txt && benchstat old.txt new.txt
go test -coverprofile=cover.out ./... && go tool cover -func=cover.out
go test -run TestFlaky -count=200 ./pkg         # reproduce flakiness
```

### Python

```bash
pytest -q                                       # unit
pytest -m integration                           # integration (marker)
pytest --cov=src --cov-branch --cov-report=term-missing
pytest --benchmark-only --benchmark-compare     # benchmarks vs. saved baseline
pytest -p no:randomly --count=100 tests/test_x.py   # reproduce flakiness (pytest-repeat)
mutmut run --paths-to-mutate src/domain
```

### TypeScript / JavaScript

```bash
npx vitest run                                  # unit
npx vitest run --coverage
npx vitest bench
npx playwright test                             # e2e
npx stryker run                                 # mutation
npx tsc --noEmit                                # type check
```

### Rust

```bash
cargo test --workspace
cargo test -- --ignored                         # slow / integration tests marked #[ignore]
cargo +nightly fuzz run parse -- -max_total_time=30
cargo bench                                     # criterion
cargo llvm-cov --workspace --branch
cargo mutants -p my_crate
```

### Java / Kotlin

```bash
./gradlew test
./gradlew integrationTest
./gradlew jacocoTestReport
./gradlew pitest
./gradlew jmh
```

### Load testing (k6)

```bash
k6 run --vus 50 --duration 5m load/checkout.js
```

Set pass/fail **thresholds in the script** (e.g. `p(95)<300ms`, error rate `<1%`) so load tests
gate releases instead of just producing graphs.
