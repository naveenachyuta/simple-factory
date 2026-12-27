# Output template and diagram conventions

The required shape of the brief. Adapt section order to the repo — drop sections that don't
apply (say so rather than padding), add ones the repo demands. Never drop **Caveats**.

---

## Part A — `OVERVIEW.md`

### 1. What it is

Two or three sentences a newcomer could repeat in a standup. Name the problem it solves, its
position in the wider system (library? service? CLI? control plane?), and who consumes it.
Then a small fact table:

| | |
| --- | --- |
| Language / runtime | Go 1.25 (version from `go.mod:3`) |
| Kind | Multi-binary service + published client library |
| Deployed as | 6 containers via Helm (`charts/`) |
| Owners | `@team-foo` (`CODEOWNERS:5`) |
| Size | ~40k LOC, hotspots in `internal/services/` |
| Read next | `docs/architecture.md`, then `cmd/server/main.go` |

### 2. The mental model

The single most important section. Give the reader the one frame that makes everything else
legible: the two-tier split, the plugin lifecycle, the reducer loop, the request pipeline —
whatever this repo's organizing idea actually is. Then **name the central abstraction**
explicitly, with a file:line, and state the invariant it enforces.

> **Central abstraction:** `Source[T]` (`internal/source/source.go:24`) — every producer
> exposes one; `MergeSource` fans N into one. **Invariant:** consumers only ever read through
> a subscription, never a shared cache.

### 3. System map (diagram)

One diagram: external actors → entry points → major internal components → external
dependencies. This is the "you are here" picture. Rules in Part C.

### 4. Components

A table, one row per meaningful unit (binary, service, package, module) — not one row per
directory. Columns: name, path, what it does, what it talks to.

For each non-trivial component add two or three sentences on its internal shape and its
single most important file.

### 5. Project structure

An annotated tree of only the directories that matter. Annotations must say *what lives there
and why*, not restate the name.

```
cmd/                 # one dir per binary; each main.go is pure wiring — no logic
internal/services/   # ← 90% of the logic lives here
  foo/watchers/      # producers: turn external state into internal events
  foo/handlers/      # consumers: serve internal state over the wire
api/                 # SEPARATE published module — breaking changes are public
protos/              # source of truth; api/ is generated from these (`make proto`)
```

Explicitly call out: where the logic actually is, what's generated (and by what), what's
vendored/third-party, and what's dead or legacy.

### 6. Data & state

Where state lives (DB, cache, queue, k8s objects, files, in-memory), who may write it, the
schema/migration story, and the consistency model. Skip with a note if the repo is stateless.

### 7. Configuration

The required-versus-optional config surface, where it's loaded and validated (file:line),
and which values need real secrets. Flag anything that blocks a local run.

### 8. Run it locally

Split into the **fast inner loop** and the **full stack**. Every command cited.

```markdown
**Prerequisites** — Go 1.25+, Docker, `make` (from `README.md:81`)

**Inner loop**
    make test           # unit tests, no external deps (Makefile:112)
    make lint           # golangci-lint v2.11 (Makefile:12)

**Full local stack**
    docker compose up -d   # Postgres + Redis (README.md:91)
    make run               # API on :8080 (Makefile:118)

**Verified?** Not executed — commands read from Makefile and CI, not run.
**Blockers** — needs a writable `DATA_DIR` (see `cmd/api/main.go` flag defaults)
```

State plainly whether you ran anything or only read it.

### 9. Testing & CI

Test layers and where each lives, how to run one test, what CI gates on (including
non-obvious gates like formatting, generated-code drift, spec/model checks), and which tests
need real infrastructure.

### 10. Caveats & footguns

The section that earns the brief its keep. Rules in Part D.

### 11. Open questions

What you could not determine from the repo alone — the list to take to a maintainer. Be
specific: "nothing in the repo shows how `FOO_TOKEN` is provisioned in production."

---

## Part B — `FLOWS.md`

For each flow, in order of importance:

````markdown
## Flow 1 — Create order (HTTP)

**Trigger:** `POST /v1/orders` with a JSON body
**Outcome:** order row persisted; async job enqueued to email the receipt
**Latency budget:** p99 < 200ms for the HTTP response (docs/slo.md:40)

```mermaid
flowchart TD
    REQ["POST /v1/orders"] -->|HTTP| API["CreateOrder<br/>internal/api/orders.go:88"]
    API -->|validate| VAL["ValidateOrder<br/>internal/app/orders.go:42"]
    VAL -->|SQL INSERT| DB[("orders table")]
    VAL -->|enqueue| Q[["jobs queue"]]
    Q -->|worker| MAIL["SendReceipt<br/>internal/worker/mail.go:31"]
```

**Walkthrough**
1. … (one numbered step per hop, each with a file:line and what it decides)

**Failure modes** — what happens on validation error, DB down, or queue full.
**Where it can silently do nothing** — e.g. duplicate idempotency keys return 200 with no
new row and no log at info (`internal/api/orders.go:120`).
````

Repeat per flow. Cross-link flows that feed each other.

---

## Part C — Diagram rules

The user asked specifically for **an entry-point-rooted flow chart that branches into the
system's distinct flows**. Deliver that as a *set*: one system map plus one diagram per flow.
A single 80-node graph is unreadable and is the most common failure here.

1. **Root at the trigger.** The top (or left) node is the thing that starts execution — an
   HTTP request, a timer, a k8s event, a CLI invocation — never an abstract "Start".
2. **Every node names a real thing** and, where it's code you traced, carries its
   `file.ext:line` on a second line via `<br/>`. No nodes named "Business Logic".
3. **Every edge is labeled with the mechanism**, not just direction: `|gRPC|`,
   `|informer event|`, `|SQL INSERT|`, `|publishes to topic|`, `|in-process call|`. The
   mechanism is what a reader needs; the arrow already conveys direction.
4. **≤ ~25 nodes per diagram.** Past that, split by flow or collapse a region into one node
   that links to its own diagram.
5. **Mark process and trust boundaries** with `subgraph` — what's in this repo versus another
   service versus a third party. Newcomers most often get this wrong.
6. **Distinguish the diagram's purpose.** `flowchart` for structure/branching (default);
   `sequenceDiagram` when the *ordering* of messages between parties is the point; `stateDiagram-v2`
   for lifecycles/state machines. Don't force everything into one.
7. **Mermaid syntax safety** — quote any label containing `()`, `[]`, `:`, `/`, or `-`; use
   `<br/>` not `\n`; keep IDs short and alphanumeric. A diagram that fails to render is worth
   nothing, so keep labels boring.
8. If mermaid is a bad fit (very wide topologies, tables of relationships), use an ASCII
   diagram or a table instead. Don't force it.

System map skeleton:

````markdown
```mermaid
flowchart LR
    subgraph ext ["External"]
        USER["Client apps"]
        DB[("Postgres")]
    end
    subgraph repo ["This repo"]
        API["HTTP API<br/>cmd/api/main.go:40"]
        WORKER["Async worker<br/>cmd/worker/main.go:31"]
        Q[["Redis queue"]]
    end
    USER -->|"HTTPS /v1/*"| API
    API -->|"enqueue job"| Q
    Q -->|"BRPOP"| WORKER
    API -->|"SQL"| DB
    WORKER -->|"SQL"| DB
```
````

---

## Part D — Writing good caveats

A caveat is something that will **cost the reader time or cause an outage** and that they
could not have guessed. Each one: what it is, why it exists (if known), and what to do.

Mine these sources:
- Marker comment clusters (`TODO`/`HACK`/`DO NOT`) — especially several in one file.
- Reverts and hotfixes in git history; commit messages explaining a non-obvious fix.
- Skipped or quarantined tests — a map of the known-broken.
- Load-bearing magic values: timeouts whose relative ordering matters, retry counts, buffer
  sizes, poll intervals.
- Invariants asserted in code or docs (the "must always" statements) — and what breaks if
  violated.
- Ordering/deployment constraints (migrate before deploy, feature flag before calling a new API).
- Cross-repo coupling — types, protos, or schemas defined elsewhere.
- Generated code that must be regenerated, and the CI check that enforces it.
- Stale documentation, with the specific line that's now wrong.
- Environment traps: required VPN/cloud auth, platform-specific behavior, tool-version pinning.

Good:
> **The worker's `lease_timeout` must exceed the API's request deadline.** If both fire
> together, the client retries while the worker still holds the lease, and you get duplicate
> side effects. Documented at `docs/architecture.md:120`; defaults 30s vs 10s in
> `config/config.go:88`. If you tune one, tune both.

> **`OrderStatus` enum values are owned by the `billing` OpenAPI package, not redefined here**
> (`internal/app/orders.go:12`). Adding a status needs a dependency bump and a migration.

Bad:
> ⚠️ This is a complex codebase, so be careful when making changes and make sure to run the
> tests.

Rank caveats by expected cost to the reader and cap the list at ~10. A 30-item list is a
second codebase to learn.
