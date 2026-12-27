# Reconnaissance cookbook

Ecosystem-specific commands and conventions for Phase 1 and Phase 2. Batch independent
commands into parallel tool calls. Prefer `rg` (ripgrep) over `grep`; prefer the dedicated
Read/Glob/Grep tools over shelling out when either fits.

---

## 1. Universal first sweep

```bash
# What kind of repo is this? One command, high signal.
ls -A

# Docs and agent instructions anywhere in the tree
rg --files -g '{README,readme}*' -g 'AGENTS.md' -g 'CLAUDE.md' -g 'CONTRIBUTING*' \
   -g 'ARCHITECTURE*' -g 'DESIGN*' -g '*.adr.md' -g 'docs/**' -g 'rfc*/**' | head -50

# Every dependency manifest / build file in one shot
rg --files -g 'package.json' -g 'go.mod' -g 'Cargo.toml' -g 'pyproject.toml' \
   -g 'requirements*.txt' -g 'setup.py' -g 'Pipfile' -g 'pom.xml' -g 'build.gradle*' \
   -g 'Gemfile' -g '*.csproj' -g '*.sln' -g 'mix.exs' -g 'composer.json' -g 'pubspec.yaml' \
   -g 'Package.swift' -g 'CMakeLists.txt' -g 'BUILD.bazel' -g 'deno.json' \
   | grep -v -E 'node_modules|vendor|target/|\.venv' | head -50

# Task runners — the authoritative "how to run it"
rg --files -g 'Makefile' -g 'Taskfile*' -g 'justfile' -g 'Justfile' -g 'Rakefile' \
   -g 'noxfile.py' -g 'tox.ini' -g 'Earthfile' | head -20

# CI = commands that provably work
ls -R .github/workflows .gitlab-ci.yml .circleci Jenkinsfile .buildkite azure-pipelines.yml 2>/dev/null

# Runtime topology
rg --files -g 'Dockerfile*' -g 'docker-compose*' -g '*.nomad' -g 'Chart.yaml' \
   -g 'kustomization.yaml' -g '*.tf' -g 'serverless.yml' -g 'fly.toml' -g 'Procfile' | head -30

# Config + secrets surface
rg --files -g '.env*' -g 'config/**' -g '*.example' -g 'settings*.py' -g 'application*.y*ml' | head -30

# Ownership
cat CODEOWNERS .github/CODEOWNERS .github/repo.yml 2>/dev/null
```

Shape and size:

```bash
tokei --sort code                      # best, if installed
# fallback: LOC by top-level dir (tracked files only)
for d in */; do printf '%-28s' "$d"; git ls-files "$d" | xargs wc -l 2>/dev/null | tail -1; done
# fallback: file count by extension
git ls-files | sed 's/.*\.//' | sort | uniq -c | sort -rn | head -25
```

Churn hotspots — read these files first:

```bash
git log --format=format: --name-only --since=6.months \
  | sed '/^$/d' | sort | uniq -c | sort -rn | head -30
```

Tribal knowledge lives in commit messages and marker comments:

```bash
git log --oneline --since=1.year | rg -i 'revert|hotfix|rollback|do not|careful|workaround'
rg -n --stats 'TODO|FIXME|HACK|XXX|WARNING:|NOTE:|DO NOT|gotcha' -g '!node_modules' -g '!vendor' | tail -20
rg -n 'skip|xit\(|@Ignore|t\.Skip|@pytest.mark.skip|it\.skip|describe\.skip'  # disabled tests = known-broken areas
```

---

## 2. Entry points by ecosystem

| Ecosystem | Process entry | Routes / handlers | Scheduled / event |
| --- | --- | --- | --- |
| **Go** | `rg -l 'func main\('`, `cmd/*/main.go`, `GO_BINARIES` in Makefile | `rg 'r\.(Get\|Post\|Handle)\|http.HandleFunc\|mux.Handle\|Register.*Server\|gin\.\|echo\.'` | `rg 'time.Ticker\|cron\.\|ctrl.NewControllerManagedBy\|Reconcile\('` |
| **Node / TS** | `package.json` `main`/`bin`/`exports`/`scripts.start`, `src/index.*`, `server.*` | `rg 'app\.(get\|post\|use)\|router\.\|@Controller\|createServer\|fastify\|NextApiHandler'`, `app/**/route.ts`, `pages/api/**` | `rg 'setInterval\|node-cron\|BullMQ\|Queue(\|consumer\|@Cron'` |
| **Python** | `if __name__ == "__main__"`, `[project.scripts]`, `console_scripts`, `wsgi.py`/`asgi.py`, `manage.py` | `rg '@app\.(route\|get\|post)\|APIRouter\|urlpatterns\|path\('` | `rg 'celery\|@shared_task\|APScheduler\|@periodic'` |
| **Rust** | `src/main.rs`, `[[bin]]` in `Cargo.toml`, `src/lib.rs` for libs | `rg 'Router::new\|#\[get\(\|actix_web::\|axum::'` | `rg 'tokio::spawn\|interval\('` |
| **Java / Kotlin** | `public static void main`, `@SpringBootApplication` | `rg '@(Rest)?Controller\|@RequestMapping\|@GetMapping'` | `rg '@Scheduled\|@KafkaListener\|@RabbitListener'` |
| **Ruby** | `bin/*`, `config.ru`, `Rakefile` | `config/routes.rb` | `rg 'sidekiq\|ActiveJob\|whenever'` |
| **C# / .NET** | `Program.cs`, `Main(` | `rg '\[Http(Get\|Post)\]\|MapGet\|MapControllers'` | `rg 'IHostedService\|BackgroundService\|Hangfire'` |
| **Any container** | `Dockerfile` `ENTRYPOINT`/`CMD`, compose `command:`, Helm `args:` | — | k8s `CronJob`, `*.nomad` `periodic` |

Cross-cutting sweeps worth running regardless of language:

```bash
# outbound dependencies = the system's real boundary
rg -o 'https?://[a-zA-Z0-9._/-]+' --no-filename | sort -u | head -40
rg -i 'DATABASE_URL|postgres://|mysql://|mongodb|redis|kafka|s3://|sqs|pubsub|vault|consul|etcd' -l

# every env var the code reads = the required config surface
rg -o 'os\.Getenv\("[A-Z_]+"\)|process\.env\.[A-Z_]+|os\.environ\[.[A-Z_]+|getenv\("[A-Z_]+"' \
  --no-filename | sort -u

# feature flags / kill switches — a huge source of "why doesn't this do anything"
rg -i 'featureflag|feature_flag|fastflag|launchdarkly|unleash|isEnabled\(' -l

# ports actually listened on
rg -n 'Listen\(|listen\(|\.bind\(|EXPOSE |containerPort|port:' -g '!node_modules' | head -30
```

---

## 3. How to run it — where the truth lives, in priority order

1. **Task runner targets** — `make help`, `rg '^[a-zA-Z0-9_.-]+:' Makefile`, `task --list`,
   `just --list`, `jq .scripts package.json`.
2. **CI workflow steps** — the only commands proven to work on a clean machine. Read the
   setup steps too: they reveal required tool *versions*.
3. **Container definitions** — `docker-compose up` is often the real local story. Note which
   services are stubs versus real.
4. **README quickstart** — check its git age; quickstarts rot first.
5. **`.env.example` / config schema** — enumerate required versus optional values and which
   need real secrets (a hard blocker for local runs; flag it loudly).
6. **Test bootstrap** — `conftest.py`, `TestMain`, `jest.setup`, testcontainers usage. Shows
   what dependencies must exist.

Record for each command: what it does, what it requires first (toolchain version, running
services, secrets, VPN, cloud auth), and where you found it.

Also determine the **fast inner loop** (unit tests, hot reload) separately from the **full
local stack** (compose/kind/minikube bootstrap, often slow and dependency-heavy). Readers care
much more about the former.

---

## 4. Monorepo handling

```bash
cat pnpm-workspace.yaml lerna.json nx.json turbo.json go.work 2>/dev/null
rg -o '"workspaces".*' package.json
rg -o '^\s*members\s*=.*' Cargo.toml
```

Map each package/service to: its entry point, its deployable artifact, who owns it
(CODEOWNERS), and its edges to sibling packages. The internal dependency graph between
workspace members is usually the most valuable single artifact in a monorepo brief — build it
from the manifests, not from guesses.

Then ask whether the user wants the whole monorepo at medium depth or one service in depth.
Don't silently pick.

---

## 5. Generated code — identify and exclude

Generated files inflate LOC counts and waste reading budget. Detect via:

```bash
cat .gitattributes                              # linguist-generated markers
rg -l 'Code generated by|DO NOT EDIT|@generated|autogenerated' | head -20
```

Note *what generates them and from what source* (protobuf, OpenAPI, GraphQL codegen, ORM
models, CRD deepcopy). That generator relationship belongs in the brief — a newcomer editing
generated output instead of its source is a classic first-day mistake, and a common CI failure
is a "generated tree is out of sync" check.
