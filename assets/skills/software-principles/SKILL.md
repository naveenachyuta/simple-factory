---
name: software-principles
description: >
  House rules for designing and writing code in any language: KISS, YAGNI, DRY, Separation of
  Concerns, Law of Demeter, SOLID, fail fast / fail loud (especially for anything that can
  break system logic), explicit state machines / TLA+ when protocol correctness matters, and
  modular design behind interfaces (ports and adapters) so every component is easy to replace.
  ALWAYS use when writing, generating, editing, refactoring, or reviewing code — new modules,
  functions, classes, APIs, or dependencies — so the code is simple and replaceable from the
  start instead of being fixed in review. Also use when the user asks "how should I structure
  this", "is this design OK", "refactor this", or "review this code".
---

# Software Principles

**Goal:** the simplest code that correctly solves *today's* problem, built from small modules
that talk through narrow interfaces, so any piece can be replaced without touching the rest.

Worked before/after examples for every rule: [references/examples.md](references/examples.md).

---

## Precedence when principles conflict

Principles pull against each other. Resolve conflicts in this order:

1. **Correctness and security** — never trade these for elegance, and never hide a failure.
2. **KISS / YAGNI** — don't add what isn't needed now.
3. **Clarity** — readable beats clever, short, or "reusable".
4. **SoC / SOLID / LoD** — structure that keeps change local.
5. **DRY** — deduplicate only once the above are satisfied.

DRY applied too early produces the wrong abstraction; abstraction applied too early violates
YAGNI. Duplication is far cheaper than the wrong abstraction.

---

## KISS — Keep It Simple

- Prefer plain functions and data over classes, frameworks, and design patterns.
- Straight-line code with early returns (guard clauses). Keep nesting ≤ 3 levels.
- A function does one thing. If describing it needs "and", split it.
- Reach for the standard library first, then a well-maintained dependency, then hand-rolled code.
- No metaprogramming, reflection, code generation, or clever generics unless they remove
  substantial *real* duplication.
- **Smell:** a reviewer needs you to explain how it works.

## YAGNI — You Aren't Gonna Need It

- Build only what the current requirement asks for. No speculative parameters, config flags,
  plugin systems, generic "Manager"/"Framework" layers, or "for future use" hooks.
- **Exception:** an interface at a *real* boundary (I/O, external system, clock, randomness) is
  not speculative — it is needed today for testing and replaceability.
- Delete dead code. Never comment it out; version control remembers.
- **Smell:** "we might need…", "just in case…", "to make it generic…".

## DRY — Don't Repeat Yourself

- Each piece of **knowledge** (business rule, constant, schema, validation, formula) has exactly
  one authoritative home.
- **Rule of three:** tolerate a second copy; extract on the third, once the shape is known.
- Code that *looks* the same but changes for different reasons is **not** duplication
  (incidental duplication). Don't merge it — you'd couple unrelated things.
- Generate derived artifacts (API clients, types from schemas) instead of hand-syncing copies.
- In tests prefer **DAMP** (descriptive and meaningful) over DRY: a test should read top to
  bottom without chasing helpers.

## SoC — Separation of Concerns

Organize code into layers. Dependencies point **inward** only:

```
entrypoint (main, CLI, wiring, config parsing)
   └─► adapters (HTTP handlers, DB, queues, filesystem, SDKs, clock, env)
          └─► application (use cases / orchestration; defines the ports it needs)
                 └─► domain (entities, value objects, pure business rules — no I/O)
```

- Domain code imports nothing from adapters, frameworks, or vendor SDKs.
- **Functional core, imperative shell:** pure logic in the middle, I/O at the edges.
- Don't mix parsing/validation, business rules, and persistence in one function.
- Read configuration once at startup and pass it in. No `os.getenv` / `process.env` deep
  inside business logic.

## LoD — Law of Demeter ("talk only to your friends")

A unit may call methods only on: itself, its parameters, objects it creates, and its direct
fields/dependencies.

- Avoid train wrecks through collaborators: `order.getCustomer().getAddress().getCity()`.
  Tell, don't ask: `order.shippingCity()` — or pass the city in.
- Pass the narrowest thing a function needs (`user_id`, not the whole `Request`).
- Fluent builders and data pipelines (`items.map(...).filter(...)`) are fine — LoD is about not
  reaching *through* collaborators into their internals.

## SOLID

| Principle | Rule | In practice |
|---|---|---|
| **S** — Single Responsibility | A module has one reason to change (one actor/stakeholder). | Split "parse + validate + save + notify" into separate units. |
| **O** — Open/Closed | Extend behavior by adding a new implementation, not editing existing branches. | Replace growing `switch type` blocks with a port + implementations — **when the second variant actually arrives** (YAGNI). |
| **L** — Liskov Substitution | Every implementation honors the interface contract: no stronger preconditions, no weaker postconditions, no surprise errors, no "not supported" methods. | Enforced by a shared **contract test suite** run against every implementation. |
| **I** — Interface Segregation | Small, client-specific interfaces. | Define the interface where it's **consumed**, sized to what that consumer uses (typically 1–3 methods). |
| **D** — Dependency Inversion | High-level policy depends on abstractions; concrete adapters are chosen at the composition root. | Use cases receive a `UserRepository`, never construct a `PostgresClient`. |

## Fail Fast, Fail Loud

Detect a problem at the earliest possible point and make it visible to someone who can act on
it. A silent failure turns a five-minute fix into a long hunt through corrupted data.

**Anything that can break system logic must fail fast and loud.** Prefer an immediate, visible
stop over continuing on a wrong assumption. That includes broken invariants, illegal state
transitions, corrupted or inconsistent data that the next step would treat as truth, violated
contracts between components, and "impossible" states that the code nonetheless reached. Soft
recovery, defaulting, or "best effort" continuation is wrong here: the bug is that logic was
about to run on a false world. Fail the operation (or the process, if shared state may be
corrupted), with enough context that the failure cannot be ignored.

**Fail fast** means checking things as early as possible:

- Config, flags, and secrets are validated at boot, not on first use hours later.
- Untrusted input is validated at the API edge.
- Preconditions are checked at function entry with guard clauses.
- A broken invariant or illegal transition stops the operation instead of letting it continue
  on bad state.

**Fail loud** means a failure is **never silent**. Every error is either propagated or handled
on purpose, and a handled error is still visible:

- logged with context,
- counted in a metric,
- and reported to the caller, through a returned error or a response marked as degraded.

Empty `catch` blocks, `except: pass`, ignored return values and ignored `err`s are bugs. So is
returning `0`, `""`, `null` or `[]` to hide a failure.

### How hard to fail depends on *when* and *what* fails

Boot is the one place where crashing is always right. At runtime, the response depends on what
failed: quiet is never right, but crashing usually isn't either.

| When / what fails | Response |
|---|---|
| **Boot:** missing or invalid config, bad flags, unreadable secrets, a required dependency is unreachable, schema/migration mismatch, port in use | **Crash immediately**: clear message, non-zero exit. Never start half-configured. Validate *all* config and report every problem at once, not one per restart. The orchestrator restarts the process and alerts. |
| **Runtime: programming error or broken invariant** (an "impossible" state, a contract violation, corrupted data) | Fail the current operation with full context. Don't continue on bad state. Crash the process only if state shared across requests may be corrupted. |
| **Runtime: bad input from a caller** | Reject it at the boundary with a precise error (4xx / validation error). Never crash. It's the caller's problem: count it, don't log it as a server error. |
| **Runtime: required dependency fails** for this request (DB down, upstream 5xx or timeout) | Fail the request with an explicit error after bounded timeouts and retries. Emit a metric so it can alert. Don't crash: readiness checks and circuit breakers handle sustained outages. |
| **Runtime: optional dependency fails** (cache, recommendations, telemetry export) | Degrade gracefully **and loudly**: fall back, log a warning, increment a metric, and mark the result degraded if the caller can see it. Graceful never means silent. |
| **Background / batch: one item fails** | Don't let one bad item kill the batch, and don't let it disappear either. Record it (dead-letter queue, failure report) and make the batch result show the partial failure. |

### Rules

- **Errors carry context:** what was attempted and with which identifiers (never secrets). Wrap
  the cause; don't replace it.
- **Handle an error once:** either handle it (log it and decide what to do) or return it.
  Doing both creates duplicate log noise.
- **Use explicit result/error types** instead of sentinel or default values that hide failure.
- **Put a timeout on every network and lock call.** A hang is a silent failure.
- **Retries:** only for transient failures on idempotent operations, bounded, with backoff and
  jitter. Count each failure. When retries run out, fail loudly.
- **Liveness vs readiness:** liveness means the process is alive. Readiness means it can serve
  requests. Show a required dependency outage through readiness, not by crashing in a loop.
- **Loud for operators, not for users:** show full detail in logs, metrics and alerts. Callers
  get a precise but safe error, never stack traces or internal details.
- **Assertions** guard internal invariants. They are never used to validate input. A tripped
  assertion is a logic failure: fail fast and loud — do not catch and continue.
- **Scripts** run with `set -euo pipefail` (or the equivalent). Never add `|| true` without a
  comment explaining why.
- **Smell:** `catch {}`, `except Exception: pass`, `if err != nil { return nil }`,
  `.unwrap_or_default()` on a failure that matters, errors logged at `debug`, config read lazily
  deep inside the code, "healing" an illegal state so the happy path can proceed.

---

## Explicit state machines (and TLA+ when it earns its keep)

When a component has a **lifecycle, protocol, or multi-step workflow** — ordered phases,
retries with distinct meanings, concurrent actors, or invariants that must hold across steps —
model it as an **explicit state machine**, not as a pile of booleans and ad-hoc `if`s.

- Name the states and the allowed transitions. Illegal transitions **fail fast and loud**;
  never silently no-op or invent a recovery path that invents a legal history.
- Encode the machine in code (enum/state type + transition function, or a small library) so
  the compiler and tests police the graph. Derived flags (`isReady && !isDraining`) are a smell
  when they stand in for a real state.
- Persist the state (or the event log that implies it) as the source of truth; don't reconstruct
  "where we are" from side effects alone.
- **Use TLA+ (or a similar formal model)** when the machine is concurrent, distributed, or
  subtle enough that informal reasoning is unreliable: consensus-ish protocols, failover,
  lease/lock handoff, multi-party workflows, or any design where a wrong transition corrupts
  durable state. Spec the states, transitions, and invariants; model-check the interesting
  properties (safety first; liveness when it matters); then implement the checked transition
  rules. Skip TLA+ for a three-state local UI toggle — YAGNI — but do not skip it for a
  protocol whose bugs only show up under interleaving.
- Tests should cover every legal transition and assert that illegal ones are rejected loudly.

**Smell:** boolean soup (`started`, `stopping`, `drained`, `fenced`); transitions buried in
side-effecting handlers with no single transition table; "reconcile until it looks right"
  instead of enforcing the allowed step.

---

## Modularity: replaceable components (ports and adapters)

1. **Every external dependency sits behind a port** (interface) owned by the consumer: databases,
   network services, filesystem, clock, randomness, environment, message bus, third-party SDKs.
2. **Adapters implement ports** and contain translation code only — no business rules.
3. **One composition root** (`main`, app factory) constructs concrete adapters and injects them.
   No service locators, global singletons, or `new ConcreteDb()` inside business logic.
4. **Small public surface per module.** Expose its interfaces and types; keep everything else
   private. Never import another module's internals.
5. **No cyclic dependencies** between modules.
6. **Each port ships with:** a production adapter, an in-memory fake, and one contract test suite
   that both must pass. This is what makes "replaceable" provable rather than aspirational.
7. **Don't leak vendor types across a port** (ORM entities, SDK responses, driver row types).
   Map to domain types inside the adapter.
8. **Interfaces only at real seams.** No interface for every class. One implementation, no I/O,
   no test need → no interface.

Typical layout (adapt names to the language's conventions):

```
src/
  domain/          # entities, value objects, pure rules — no I/O imports
  app/             # use cases; declares the ports it needs
  adapters/
    http/          # inbound: request -> use case -> response
    postgres/      # outbound: implements app ports
    memory/        # in-memory fakes for tests and local dev
  main             # composition root: config -> adapters -> use cases -> server
tests/
  contract/        # one suite per port, run against every implementation
```

---

## Code-level rules

- **Follow existing conventions first.** Consistency with the surrounding code beats personal
  preference.
- **Naming:** intention-revealing, no cryptic abbreviations; booleans read as `is_`/`has_`/
  `should_`. Avoid junk-drawer modules: `utils`, `helpers`, `common`, `misc`, `manager`.
- **Functions:** short (aim for < ~40 lines), ≤ 3–4 parameters (else a parameter object), no
  boolean flag parameters that switch behavior — write two functions.
- **Errors:** follow [Fail Fast, Fail Loud](#fail-fast-fail-loud). Validate untrusted input at
  system boundaries and trust it inside. Don't use exceptions for normal control flow.
- **State:** immutable by default; no hidden globals; minimize shared mutable state. Multi-step
  or protocol state is an explicit state machine (see above); use TLA+ when concurrency or
  durability makes informal reasoning unsafe.
- **Side effects are explicit:** names and signatures show when something does I/O or mutates.
- **Magic values** become named constants in one place.
- **Comments explain *why*,** not *what*. If code needs a *what* comment, simplify the code.
- **Dependencies** must justify themselves: actively maintained, compatible license, reasonable
  size. Pin versions and commit the lockfile.
- **Security:** no secrets in code or logs; parameterized queries; escape/validate untrusted
  input; least privilege; deny by default.
- **Observability:** structured logs at boundaries; metrics with bounded label cardinality; never
  log secrets or PII.

---

## Agent workflow

**Before writing code**

1. Read the surrounding code and its tests. Note conventions to match.
2. Restate the requirement in one sentence. Anything outside it is out of scope.
3. Find the seam: which module owns this change? Does a port already exist for the dependency?

**While writing**

4. Make the smallest change that fully meets the requirement. No drive-by refactors — propose
   them separately.
5. Write or update tests per the `software-testing` skill.

**After writing**

6. Walk the self-review checklist below and fix every "no".
7. Run the gates in the `quality-gates` skill and report what ran and the results.

## Self-review checklist

- [ ] Can anything be deleted and the requirement still met? (YAGNI)
- [ ] Would a new teammate understand each function in one read? (KISS)
- [ ] Is each business rule / constant defined in exactly one place? (DRY)
- [ ] Does domain code import any I/O, framework, or vendor package? (SoC, DIP)
- [ ] Any `a.b().c().d()` chains reaching through collaborators? (LoD)
- [ ] Does each module/class have one reason to change? (SRP)
- [ ] Are interfaces small and defined by their consumer? (ISP)
- [ ] Could each external dependency be swapped by writing one new adapter plus a wiring change? (DIP)
- [ ] Do all implementations of a port pass the same contract tests? (LSP)
- [ ] Does the process refuse to start on invalid config? (Fail fast)
- [ ] Would a broken invariant / illegal transition / corrupted logic input fail immediately and visibly — never continue on a false world? (Fail fast / fail loud)
- [ ] Is every error either propagated or handled visibly with context, a log and a metric? (Fail loud)
- [ ] Is each failure handled in proportion to what failed: crash at boot, fail the request, or degrade with a warning? (Fail fast)
- [ ] If this has a lifecycle/protocol: are states and transitions explicit, and illegal ones rejected? Was TLA+ (or equivalent) warranted and used? (State machines)
- [ ] No new globals, singletons, hidden env reads, or cyclic imports?
- [ ] No dead code, commented-out code, or TODOs without an issue link?

## Anti-patterns to reject

| Anti-pattern | Violates | Fix |
|---|---|---|
| God object / 1,000-line module | SRP, SoC | Split by reason to change. |
| Speculative generality (unused params, hooks, plugin systems) | YAGNI | Delete until needed. |
| Interface for every class | YAGNI, KISS | Interfaces only at real seams. |
| Copy-pasted business rule | DRY | One authoritative function/constant. |
| Merging look-alike code with different reasons to change | SRP | Keep separate. |
| Train wreck `a.b().c().d()` | LoD | Tell, don't ask; pass what's needed. |
| `switch` on type repeated across files (shotgun surgery) | OCP | Port + implementations. |
| Implementation that throws "not supported" | LSP, ISP | Split the interface. |
| Business logic constructing its own DB/HTTP client | DIP | Inject via composition root. |
| Vendor/ORM types in domain signatures | SoC | Map in the adapter. |
| Global mutable state, service locator | DIP, testability | Pass dependencies explicitly. |
| Boolean flag parameter | SRP, KISS | Two functions. |
| Premature optimization | KISS | Measure first (benchmarks), then optimize. |
| Swallowed error (empty catch, ignored `err`, default value on failure) | Fail loud | Propagate it, or handle it explicitly with a log, a metric and a caller-visible outcome. |
| Continuing after a broken invariant / illegal state / corrupted logic input | Fail fast | Stop the operation (or process) loudly; never "heal" into a fake legal history. |
| Config validated lazily (fails hours after deploy) | Fail fast | Validate all config at boot, then crash with every problem listed. |
| Crashing the process because a request or optional dependency failed | Fail fast (misapplied) | Fail that request, or degrade loudly. Keep serving everything else. |
| Network call without a timeout; unbounded retries | Fail fast | Set timeouts, bound retries, and fail loudly when retries run out. |
| Boolean soup / ad-hoc flags standing in for a lifecycle | State machine | Explicit states + allowed transitions; illegal ones fail loud. |
| Concurrent/distributed protocol designed only in prose or code | State machine / TLA+ | Spec and model-check invariants before (or while) implementing. |
