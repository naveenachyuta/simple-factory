# simple-factory task runner — https://github.com/casey/just
# Install: brew install just

default:
    @just --list

# The version a local build reports: the nearest tag, the commit, and whether files are changed.
version := `git describe --tags --always --dirty 2>/dev/null || echo dev`
ldflags := "-X github.com/naveenachyuta/simple-factory/internal/version.release=" + version

build: sync-fixtures
    go build -ldflags "{{ldflags}}" -o bin/simple-factory ./cmd/simple-factory

test:
    go test -race ./...

# Rewrite Go files into the standard format.
fmt:
    gofmt -w .

# Fail when a Go file is not formatted, or vet finds a problem.
lint:
    @test -z "$(gofmt -l .)" || (echo "not gofmt-formatted (run: just fmt):" && gofmt -l . && exit 1)
    go vet ./...

# Keep embedded fixtures identical to eval/fixtures (required before release/install).
sync-fixtures:
    rm -rf assets/eval/fixtures
    mkdir -p assets/eval
    cp -R eval/fixtures assets/eval/fixtures

# Check both directions, including extra files, before any recipe regenerates the mirror.
verify-fixtures:
    @diff -ru eval/fixtures assets/eval/fixtures || (echo "Embedded fixtures differ; run: just sync-fixtures" >&2; exit 1)

# Refresh bundled standards skills from an explicit external checkout.
sync-skills:
    #!/usr/bin/env bash
    set -euo pipefail
    src="${SKILLS_SRC:?set SKILLS_SRC=/path/to/skills}"
    skills=(software-principles software-testing quality-gates learn-new-repository)
    for s in "${skills[@]}"; do
      if [[ ! -d "$src/$s" || "$src/$s" -ef "assets/skills/$s" ]]; then
        echo "Expected an external $s directory under SKILLS_SRC=$src" >&2
        exit 1
      fi
    done
    for s in "${skills[@]}"; do
      rm -rf "assets/skills/$s"
      mkdir -p "assets/skills/$s"
      cp -R "$src/$s/." "assets/skills/$s/"
      echo "synced $s"
    done
    if [[ -f "$src/templates/AGENTS.md" ]]; then
      cp "$src/templates/AGENTS.md" assets/templates/AGENTS.full.md
      echo "synced templates/AGENTS.md → assets/templates/AGENTS.full.md"
    fi

smoke: build
    ./bin/simple-factory eval smoke

eval: build
    ./bin/simple-factory eval run --out eval/results/latest.json

# Full regression net before merging pipeline/skill changes.
check: sync-fixtures lint test smoke eval
    @echo "check: ok"

install: sync-fixtures
    go install -ldflags "{{ldflags}}" ./cmd/simple-factory
