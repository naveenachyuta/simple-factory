---
name: learn-new-repository
description: >
  Probe an unfamiliar repository and produce a complete onboarding brief: what it does,
  architecture, project structure, entry-point-rooted flow diagrams, how to run it locally,
  and the caveats/footguns that bite newcomers. Use this whenever the user wants to learn a
  codebase — "explain this repo", "onboard me to X", "what does this project do", "walk me
  through the architecture", "I'm new to this repo", "give me the full picture of this
  codebase", or when they point at a directory and ask what it is. Works for any language,
  framework, or monorepo. Read-only by default: it never builds, installs, or mutates the
  repo without asking.
---

# Repo Onboard

Turn an unfamiliar repository into a brief someone can act on within the hour. The output is
a **map with citations**, not a summary — every claim points at a file the reader can open.

**Arguments** (all optional, free-form): a path or repo name to target; directories to skip
(`ignore rust/, vendor/`); a focus (`focus on the auth flow`); an output location.

---

## Ground rules

These are what separate a useful brief from a plausible-sounding one. Do not skip them.

1. **Read before you write.** Every structural claim must come from a file you actually
   opened or a command you actually ran. If you did not verify it, either verify it or label
   it: `(unverified)`.
2. **Cite everything.** Anchor claims to `path/to/file.ext:line`. A section with no
   citations is a section you guessed.
3. **Separate what the docs *say* from what the code *does*.** When they disagree, the code
   wins and the disagreement is itself a finding — report it under Caveats. Check doc
   freshness (`git log -1 --format=%ar -- <doc>`) against the code it describes.
4. **Never invent run commands.** Every command in the "Run it locally" section must be
   traceable to a manifest script, Makefile/Taskfile/justfile target, CI workflow, Dockerfile,
   or the README. Cite which. If nothing documents how to run it, say exactly that.
5. **Read-only.** Do not run installs, builds, migrations, codegen, or anything that writes
   outside the onboarding output directory. Inspecting is fine (`git log`, `ls`, `rg`, reading
   files, `--dry-run`, `--help`). If verifying a command would help, *offer* to run it.
6. **Say what you don't know.** An explicit "I could not determine how the scheduler is
   triggered — no cron, no queue consumer found" is worth more than a confident wrong guess.
7. **Respect scope.** Honor requested skips. Always skip by default: `vendor/`,
   `node_modules/`, `target/`, `dist/`, `build/`, `.venv/`, generated protobuf/OpenAPI output,
   lockfiles, and anything in `.gitignore`.

---

## Phase 0 — Establish the ground truth

Do not assume the working directory is the repo root.

```bash
git rev-parse --show-toplevel        # real root
git branch --show-current            # NOTE: may not be the default branch
git remote -v
git log --oneline -20
git status --short | head -40        # uncommitted work changes what "the code" means
```

Flag immediately if: the checkout is on a feature branch (the user may think they're reading
`main`), the tree is heavily dirty, or the repo is a shallow/partial clone.

## Phase 1 — Cheap reconnaissance (breadth first)

Batch these into parallel tool calls. You are buying a map of where to spend real reading
budget, so optimize for signal per token: manifests, docs, CI, and directory shape before any
source file.

See **[references/recon-commands.md](references/recon-commands.md)** for the per-ecosystem
command cookbook (manifest names, entry-point conventions, test/run/build discovery, and
language-specific gotchas). Work through it rather than improvising.

The minimum set:

| Target | Why it matters |
| --- | --- |
| `README*`, `docs/`, `AGENTS.md`, `CLAUDE.md`, `CONTRIBUTING*`, `ARCHITECTURE*`, ADRs/RFCs | Some repos document themselves well. Find out before reverse-engineering. |
| Dependency manifests | Names the language, framework, and every external system it talks to. Dependencies *are* the architecture's outer edge. |
| `Makefile` / `Taskfile` / `justfile` / `package.json` scripts | The authoritative "how to run it". |
| CI config (`.github/workflows/`, `.gitlab-ci.yml`, `Jenkinsfile`, …) | The only place guaranteed to contain commands that actually work. |
| Deploy artifacts (`Dockerfile`, `compose`, `charts/`, `k8s/`, `terraform/`, `*.nomad`) | Runtime topology, ports, required env, replica counts. |
| `.env.example`, `config/`, settings modules | Required configuration and secrets surface. |
| `CODEOWNERS`, `.github/repo.yml` | Who owns it — where to ask questions. |
| Directory shape + LOC by dir + file count by extension | Tells you which 10% of the tree holds 90% of the logic. |

Then size the job:

```bash
# rough LOC by top-level dir, for the languages that matter
tokei --sort code 2>/dev/null || \
  for d in */; do printf '%s ' "$d"; git ls-files "$d" | xargs wc -l 2>/dev/null | tail -1; done
```

**Decide the strategy from the size:**

- **Small** (< ~15k LOC, one deployable): read it directly, single pass.
- **Medium**: read directly, but prioritize by the hotspot list (below).
- **Large / monorepo** (> ~50k LOC or many services): fan out. Dispatch parallel `Explore`
  subagents — one per service/subsystem — each with a narrow brief ("map
  `services/billing/`: entry points, the flows it owns, its external dependencies, and its
  config; report file:line anchors"). Then read the critical files yourself before writing.
  Never write the brief purely from subagent reports — verify the load-bearing claims
  first-hand, and treat any report that sounds too clean as unverified.

Find the hotspots — the code that changes is the code that matters:

```bash
git log --format=format: --name-only --since=6.months | sort | uniq -c | sort -rn | head -30
```

## Phase 2 — Find the entry points

This is the crux; the flow diagrams are rooted here. Enumerate **every** way execution
starts, not just the obvious one. Categories to sweep:

- **Process entry**: `main()`, `cmd/*/`, `src/index.*`, `if __name__ == "__main__"`,
  console-script/bin declarations in the manifest, container `ENTRYPOINT`/`CMD`.
- **Network in**: HTTP route registrations, gRPC service impls, GraphQL resolvers, WebSocket
  handlers, webhooks.
- **Scheduled**: cron entries, timers, tickers, reconcile loops, `@scheduled`.
- **Event-driven**: queue/topic consumers (Kafka, SQS, Rabbit, Pub/Sub), Kubernetes
  controllers/watchers, filesystem watchers, DB triggers/CDC.
- **Human-driven**: CLI subcommands, admin endpoints, migrations, one-off scripts, Makefile
  targets that do real work.
- **Library entry**: the exported public API, if the repo is consumed as a dependency.

Record for each: the trigger, the file:line, and one line on what it ultimately causes.

## Phase 3 — Trace each flow

For each entry point, follow the call chain **to its seams** — the points where it crosses a
boundary (DB write, outbound HTTP/RPC, message publish, file write, cache, response to
caller). Stop at seams; do not descend into every leaf helper. The question a reader has is
*"what happens, in what order, touching what"* — not *"what does this string formatter do"*.

While tracing, capture:

- The layer boundaries the flow crosses (handler → service → repository → driver) and where
  they're enforced or leak.
- Where state lives and who is allowed to write it.
- Error/retry/timeout behavior and what happens on partial failure.
- Concurrency: what runs in parallel, what's serialized, what's protected by a lock or lease.
- Anything genuinely surprising — that's a Caveat.

Also identify the **central abstraction**. Nearly every codebase has one or two types or
interfaces that everything routes through. Naming it is the single highest-value sentence in
the whole brief; a reader who understands it can navigate the rest alone. Find it by looking
at what the hotspot files all import.

## Phase 4 — Write the brief

Use the structure and diagram conventions in
**[references/output-template.md](references/output-template.md)**. It specifies the required
sections, the mermaid diagram rules (entry-rooted, branching, edge-labeled with the
mechanism, ≤ ~25 nodes per diagram, decomposed into one system map + one diagram per flow),
and how to phrase the Caveats section.

### Where the output goes

| Situation | Where |
| --- | --- |
| Small repo, brief fits comfortably in a chat reply | Inline. Skip file writing. |
| Diagrams involved, or the brief is long | Write files — mermaid does not render in a terminal. |

With permission, use the current run's **`.simple-factory/conversations/<slug>/onboarding/`**:

```
.simple-factory/conversations/<slug>/onboarding/
├── OVERVIEW.md        # the brief: what/architecture/structure/run/caveats + system map
├── FLOWS.md           # one entry-rooted diagram + walkthrough per flow
└── <subsystem>.md     # only for large repos: one per service/subsystem
```

Keep the brief local. Outside a pipeline run, ask for an output directory or answer in chat.

Always end your chat reply with the **executive summary**: what the repo is in 2-3 sentences,
the central abstraction, the entry points, the run command, the top 3 caveats, and links to
the files you wrote. The user should not have to open a file to get oriented.

## Phase 5 — Close the loop

1. **State your confidence honestly.** Call out which parts you verified by reading versus
   inferred from naming/docs, and list the specific questions you could not answer from the
   repo alone (these are the ones to ask a maintainer).
2. **Offer, don't do**: to verify the run instructions by actually executing them; to go
   deeper on any one flow; to write the brief into the repo's real `docs/` as a PR.
3. **Offer to save memory** — a `project` memory noting what this repo is, its central
   abstraction, and any non-obvious constraint that isn't recoverable from the code or git
   history. Only save what the repo doesn't already record.

---

## Anti-patterns

- ❌ Restating the directory listing as if it were architecture. Structure is *where* things
  are; architecture is *how they relate and why*.
- ❌ A flow diagram whose nodes are abstract layer names. Every node names a real file,
  function, or external system.
- ❌ Copying the README's claims without checking them against the code.
- ❌ "Caveats" that are generic advice ("write tests", "watch out for race conditions").
  A caveat must be specific to this repo and falsifiable.
- ❌ Running `npm install` / `make build` / `terraform plan` to "understand" the repo.
- ❌ Burning the entire budget on one deep flow and leaving the rest of the map blank. Cover
  the whole surface at medium depth first, then deepen.
- ❌ Presenting subagent output as verified fact.

## Checklist

- [ ] Repo root, branch, and dirty state established and reported
- [ ] Docs read; staleness checked against code
- [ ] Every dependency manifest and CI config inspected
- [ ] All entry-point categories swept (process, network, scheduled, event, human, library)
- [ ] Central abstraction named
- [ ] One diagram per flow, plus a system map; every node a real thing
- [ ] Run instructions traced to a manifest/CI/doc, each one cited
- [ ] Caveats are specific, falsifiable, and repo-specific
- [ ] Unknowns stated explicitly
- [ ] Executive summary in the chat reply, not only in the file
