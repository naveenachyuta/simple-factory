# CI templates

Starting points that implement the standard command contract from `SKILL.md`. Adapt tool
choices to the repository's language; keep the target names. Pin every tool and action version
(for GitHub Actions prefer full commit SHAs) and refresh them with Dependabot/Renovate or
`pre-commit autoupdate`.

---

## Makefile (Go service example)

```make
APP ?= app
SMOKE_PORT ?= 8080

.PHONY: tools fmt lint test test-integration smoke bench fuzz security check ci

tools: ## Install pinned dev tools
	go install golang.org/x/tools/cmd/goimports@v0.28.0
	go install golang.org/x/vuln/cmd/govulncheck@v1.1.3

fmt:
	gofmt -w .
	goimports -w .

lint:
	test -z "$$(gofmt -l .)"
	go vet ./...
	golangci-lint run ./...

test:
	go test -race -count=1 ./...

test-integration:
	go test -race -count=1 -tags=integration ./...

smoke:
	docker build -t $(APP):smoke .
	docker run -d --rm --name $(APP)-smoke -p $(SMOKE_PORT):8080 $(APP):smoke
	scripts/smoke.sh http://localhost:$(SMOKE_PORT); rc=$$?; docker stop $(APP)-smoke >/dev/null; exit $$rc

bench:
	go test -run='^$$' -bench=. -benchmem -count=10 ./... | tee bench.txt

fuzz: ## One target per invocation; list each fuzz target here
	go test -run='^$$' -fuzz=FuzzParse -fuzztime=60s ./internal/parser

security:
	govulncheck ./...
	gitleaks detect --no-banner

check: lint test

ci: check test-integration smoke security
```

## Makefile (Python service example)

```make
.PHONY: fmt lint test test-integration smoke bench security check ci

fmt:
	ruff format .
	ruff check --fix .

lint:
	ruff format --check .
	ruff check .
	mypy --strict src
	lint-imports                       # import-linter: layering + no cycles

test:
	pytest -q -m "not integration" --cov=src --cov-branch --cov-fail-under=80

test-integration:
	pytest -q -m integration

smoke:
	scripts/smoke.sh "$${SMOKE_URL:-http://localhost:8000}"

bench:
	pytest --benchmark-only --benchmark-autosave --benchmark-compare

security:
	pip-audit
	bandit -q -r src
	gitleaks detect --no-banner

check: lint test

ci: check test-integration smoke security
```

### import-linter contract (layering for Python)

```ini
# .importlinter
[importlinter]
root_package = myapp

[importlinter:contract:layers]
name = Layered architecture
type = layers
layers =
    myapp.entrypoints
    myapp.adapters
    myapp.app
    myapp.domain

[importlinter:contract:domain-is-pure]
name = Domain has no I/O or framework imports
type = forbidden
source_modules = myapp.domain
forbidden_modules =
    sqlalchemy
    requests
    httpx
    fastapi
    boto3
```

---

## pre-commit

Fast checks only — the full suite belongs in `make check` and CI.

```yaml
# .pre-commit-config.yaml
repos:
  - repo: https://github.com/pre-commit/pre-commit-hooks
    rev: v5.0.0
    hooks:
      - id: trailing-whitespace
      - id: end-of-file-fixer
      - id: check-merge-conflict
      - id: check-added-large-files
      - id: check-yaml
      - id: detect-private-key
  - repo: https://github.com/gitleaks/gitleaks
    rev: v8.21.2
    hooks:
      - id: gitleaks
  # Language-specific formatters/linters, e.g. for Python:
  - repo: https://github.com/astral-sh/ruff-pre-commit
    rev: v0.8.0
    hooks:
      - id: ruff
        args: [--fix]
      - id: ruff-format
```

---

## GitHub Actions

```yaml
# .github/workflows/ci.yml
name: ci

on:
  pull_request:
  push:
    branches: [main]

permissions:
  contents: read

concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: true

jobs:
  check:                       # format, lint, types, arch rules, unit + contract tests
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - uses: golangci/golangci-lint-action@v6
        with:
          version: v1.62.2
      - run: make check

  integration:
    needs: check
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - run: make test-integration   # Testcontainers uses the runner's Docker

  smoke:
    needs: check
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: make smoke

  security:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0             # gitleaks scans history
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - run: make tools
      - run: make security
```

```yaml
# .github/workflows/nightly.yml — slow suites that shouldn't block every PR
name: nightly

on:
  schedule:
    - cron: "0 3 * * *"
  workflow_dispatch:

permissions:
  contents: read

jobs:
  deep:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - run: make fuzz
      - run: make bench
      # Add: mutation testing on core modules, load/soak against staging, DAST.
```
