# simple-factory

`simple-factory` is a software factory for AI coding agents. Give your agent a bug report or
feature request in a Git repository. It works through a plan, implements the change in a separate
Git worktree, verifies the result, and gets a fresh review before opening an optional draft PR.

**Reviewers can see what changed, even when there's no UI.** A PR can include before-and-after
terminal screenshots or recordings of a running service, API request, CLI command, or background
job, alongside the usual test results.

[Install](#install) · [Use in your repo](#activate-in-a-repo) · [Run unattended](#running-it-unattended) · [Develop locally](#local-development)

## What a backend fix looks like

Suppose an API returns a server error when a client sends an invalid page size. The agent starts
the service locally, reproduces the bug, then repeats the same request against the fix. Here's
what a reviewer might see in the two terminal captures:

```console
# Before
$ curl -i 'http://localhost:8080/items?limit=-1'
HTTP/1.1 500 Internal Server Error

{"error":"internal server error"}

# After
$ curl -i 'http://localhost:8080/items?limit=-1'
HTTP/1.1 400 Bad Request

{"error":"limit must be positive"}
```

The recording shows how the service was started and what the client actually received.
`simple-factory check` runs the repository's checks separately. If the service can't run
locally, the agent documents what blocked it and which tests ran instead.

### Capture evidence for a PR

- **Terminal screenshots:** Save the terminal window as `before.png` and `after.png` in
  `.simple-factory/conversations/<slug>/evidence/`. Use the run ID printed by `simple-factory start`.
- **Terminal recordings:** The verification skill uses [asciinema](assets/references/asciinema-record.md)
  to record commands and output, `agg` to render a GIF, and `ffmpeg` to make an MP4 reviewers can pause.
- **Browser changes:** The agent uses [Playwright](assets/references/playwright-record.md) for
  screenshots and video. The PR command converts WebM to MP4 with `ffmpeg`.

Recording is on by default. To keep verification but skip recording, set `record = false` under
`[verify]` in `.simple-factory/config.toml`. Review captures for credentials and private data
before publishing. `simple-factory pr` uploads available screenshots and recordings as GitHub
attachments from the ignored `evidence/` folder. Never commit them.

## How it works

The **Go CLI** tracks each run and enforces the order of the steps. **Skills** are instructions
installed in your repository that tell the agent how to carry out each step. By default, you
approve four decisions in chat:

1. **Problem:** Agree on the expected behavior and how to tell when the work is done.
2. **Plan:** Review the proposed changes and how the agent will verify them.
3. **Code:** Inspect the implementation, local evidence, and check results.
4. **Review:** Consider a fresh review from an agent that hasn't seen the implementation chat.

You can stop after review or open a draft PR. For [unattended runs](#running-it-unattended),
the agent makes the approval decisions. Merging stays with a human.

## Install

```bash
go install github.com/naveenachyuta/simple-factory/cmd/simple-factory@latest
```

Or from this checkout:

```bash
go install ./cmd/simple-factory
```

Or download a binary for macOS or Linux from the [releases page](https://github.com/naveenachyuta/simple-factory/releases).

Local gates need `git` and the repository's own check tools. Building from source also needs Go
(the version in `go.mod`). GitHub issue fetching, `watch` and draft PR creation require a signed-in
GitHub CLI (`gh`). `doctor` warns if it is missing; local work can continue through `review_approved`.
macOS and Linux are supported. Windows is not: `simple-factory check` runs the check command
through `sh`, and `watch` relies on Unix file locks and process groups. Use WSL there.

### Moving from `coding-pipeline`

Finish any active runs with the old CLI and stop the old watcher. In each repo, run
`coding-pipeline unload` with the old binary, review any modified hooks it kept, then run
`simple-factory load` and `simple-factory doctor`. Use `--harness agents` again if needed.

The new CLI uses `.simple-factory/`. It leaves `.coding-pipeline/` intact after unload and
doesn't import prior runs or watcher history. Reapply custom settings to the new `config.toml`,
keeping the new default skill names. Check outstanding issue labels before restarting `watch`
so it doesn't pick up previously handled issues.

### Shell completion

```bash
# zsh (oh-my-zsh: put under ~/.oh-my-zsh/completions/_simple-factory)
simple-factory completion zsh > "${fpath[1]}/_simple-factory"

# bash
simple-factory completion bash > /usr/local/etc/bash_completion.d/simple-factory

# fish
simple-factory completion fish > ~/.config/fish/completions/simple-factory.fish
```

Then restart the shell (or `source` the file). Tab-completes commands, gates (`problem|plan|code|review`), and run slugs.

### Help

```bash
simple-factory --help
simple-factory load --help
simple-factory eval --help
```

## Activate in a repo

```bash
cd /path/to/your/repo
simple-factory load
simple-factory doctor
```

Open the repo in your coding agent and describe the change. Include the local startup command
and a way to reproduce the issue if they're missing from your project's docs. For example:

> Fix the invalid page size error. Start the API with `make run`, then request
> `GET /items?limit=-1` on port 8080. It should return 400 instead of 500.
> Record the same request before and after the fix for the PR.

For an agent that reads `AGENTS.md` and `.agents/skills`, use `simple-factory load --harness agents`
on first installation. This layout does not create vendor-specific hooks or skill folders.
`load` remembers the selected layout. To switch layouts, unload and install again. Run `load` in
each fresh clone to restore ignored references.

The default `load` installation:

- Writes **pipeline** skills (`simple-factory*`) under `.cursor/skills` and `.claude/skills`
- Writes **default standards** skills if missing: `software-principles`, `software-testing`, `quality-gates`, `learn-new-repository` (override names via `[standards]` in config)
- Upserts **`AGENTS.md`** (source of truth for all coding agents — mandates the pipeline)
- Adds a **`CLAUDE.md`** pointer unless it shares the same file as `AGENTS.md`. Installs a **`.cursor/rules/simple-factory.mdc`** pointer if missing and preserves preexisting rules.
- Adds `.simple-factory/config.toml` and references. `check_command` is detected from the repo: a `justfile` with a `check` recipe gives `just check`, a `Makefile` with a `check` target gives `make check`, a `package.json` `check` script gives `npm run check`. If none is found it keeps `make check` and warns you to set it. An existing config is never changed. The file is TOML. A file that cannot be read stops every command with the line that is wrong, and `simple-factory doctor` lists keys it does not know.

See `assets/references/harness-hooks.md` for the agent-agnostic layout.

```bash
simple-factory load --upgrade              # refresh managed pipeline skills
simple-factory load --upgrade-standards    # overwrite standards pack
simple-factory load --force                # replace conflicting managed skill dirs
simple-factory unload                      # remove unchanged managed skills and hooks; keep run data and config
```

All skills live flat under `assets/skills/` (vendored into this repo):

| Kind | Skills |
|---|---|
| Pipeline roles (names configurable via `[skills]`) | orchestrator / intake / context / plan / implement / verify / review / pr — defaults `simple-factory*` |
| Context (optional lane) | `[skills].context` when `lanes.context` (default off) |
| Verification (optional product) | `[skills].verify` when `lanes.verify` — repro / regress / gates / acceptance / record |
| [PR evidence](#capture-evidence-for-a-pr) | Terminal and browser screenshots (PNG) and recordings (MP4 preferred, GIF fallback) |
| Standards (required roles; names configurable) | `[standards].principles` / `testing` / `quality_gates` — defaults `software-principles`, `software-testing`, `quality-gates` |
| Onboarding (optional; name configurable) | `[standards].onboarding` — default `learn-new-repository` |

Swap any step (e.g. custom reviewer): set `[skills].review = "my-code-reviewer"` and add that skill folder. See `assets/references/pipeline-skills.md`.

```bash
# Optional: refresh standards from an explicit external skills checkout
SKILLS_SRC=/path/to/skills just sync-skills
```


## Day-to-day

Open the loaded repo in your coding agent. Paste text or a GitHub issue. Slack permalinks
record message and thread IDs only; the agent needs its own integration or pasted content.
Other URLs are recorded for intake, not fetched automatically. For GitHub Enterprise, set
`GH_HOST` or use the host of `origin`.

Use the slug printed by `start` for every step. A managed worktree defaults to its own run.
Elsewhere, status and resume show the latest run, while commands that modify a run refuse to
guess between multiple active runs.

```text
simple-factory start <url>
# … problem.md from issue/Slack/pasted text only (no code) …
simple-factory submit problem <slug>
# you: looks good
simple-factory approve problem <slug> --user-said-yes
# … verify repro (bugs) → optional context → plan → worktree → implement (+ standards-check.md) → verify → review …
simple-factory pr <slug>
```

**Corrections.** From a code or review draft, use `simple-factory revise code <slug>` or
`simple-factory revise review <slug>` before editing. This archives superseded artifacts under
`revisions/` and returns to implementation. Repeat verification, code approval and any required
review. Re-running a check alone cannot transfer approval to different code.

**Publishing.** Start on the published branch you want the PR to target. The CLI records that
branch and starting commit and checks the base on `origin` before pushing. It pushes the exact
approved commit without switching checkouts. Runs started detached or before base-branch
recording was added need a new run to publish. After an interrupted creation, retry `pr <slug>`
to recover a matching PR. Pasted text and non-issue links stay out of generated branch names
and source metadata. The summary, approach, test report and attachments are public PR content:
review them before publishing.

**Fast lane (human mode only).** For a simple change, the agent asks at the problem gate whether to skip most steps, and names them: repro, context, the plan and plan gate, and the review (subagent and gate). If you approve the problem and choose it, the agent runs `simple-factory approve problem --user-said-yes --fast`. The run then goes to implement, runs the tests and gates (`verify-gates.md`, `verify-acceptance.md` still required), shows the code gate, and opens the draft PR, which says it was a fast-lane run. Autonomous runs never get the fast lane: the CLI refuses `--fast` and the full process runs.

Never edit `.simple-factory/conversations/*/meta.json` by hand. Never `approve --user-said-yes` without an explicit user yes. Autonomous runs use `approve --agent-judgment` instead.

```bash
# one-shot autonomous run
simple-factory start --autonomous <url>

# or always-on in .simple-factory/config.toml
# [lanes]
# autonomous = true
```

## Running it unattended

`simple-factory watch` runs forever in the repo's checkout. It lists open issues with the label `agent`
(`[watch] label`), and for each one starts an autonomous run and hands it to a headless coding agent. The agent
drives the same CLI gates a person would (`status`, `submit`, `approve --agent-judgment`, `check`, `pr`). The
pipeline is the loop and the agent is only the worker, so there is one codebase and one binary.

```bash
simple-factory agent smoke --agent claude      # first: does the agent answer headlessly here?
simple-factory run <issue-url>                 # one issue now, no watcher (add --resume to continue)
simple-factory watch --once                    # one pass over the labelled issues, then exit
simple-factory watch                           # forever
touch .simple-factory/watch-paused             # stop picking up work; remove the file to continue
```

How it behaves:

- **Who may start a run.** The person who added the label must have write access to the repo. Issues labelled by
  anyone else are ignored and logged. This is the only thing between the internet and a shell on your machine.
- **Outcome comes from the run folder, not the exit code.** A run is done when `meta.json` says `pr_opened`.
  Otherwise the issue gets a comment saying where it stopped and why, and is retried (the run continues, it does
  not start over) up to `[watch] attempts` times. After that it is left alone until the label is re-added.
- **No one to approve.** Autonomous runs refuse `--waive-verify`. When full local verification fails, the agent
  must fall back to unit, integration and smoke tests, and the PR test plan says so. The `claude` agent runs in
  print mode with `--permission-mode dontAsk`, so it never waits for a permission prompt: tools outside
  `[watch] allowed_tools` are refused on the spot. Each refusal is logged (`agent was refused WebFetch: …`)
  and, with every earlier attempt's stop reason, listed under "Problems along the way" in the issue comment,
  including the one that links the PR.
- **State.** `.simple-factory/watch-state.json` (per issue), `watch.lock` (one watcher per checkout) and
  `conversations/<run>/agent.log` (everything the agent printed).
- **Every check is logged.** Each check starts with `found N open issues with label "agent": #1, #3`, then one line
  per issue: either it starts, or `nothing to do:` and why (draft PR waiting for review, PR merged or closed, gave
  up after N attempts, labelled by someone without write access). A check that starts no runs ends with
  `no new runs started this check`.
- **Progress in the log.** While the agent works, the watcher reads the run folder every few seconds and logs
  each phase the issue moves into (`#1 gh-1-…: now in planning phase: writing the plan`), plus a `still in …`
  line every 10 minutes without a change. Each attempt ends with `done … draft PR <url>` or
  `stopped at <status> … will (not) try again: <why>`.
- **PRs stay drafts.** Nothing merges. The comment on the issue links the draft PR for a person to review, and
  the PR body says `Closes owner/repo#N`, so merging it closes the issue.
- **How many issues per check.** Each check asks GitHub for at most `[watch] issue_limit` (default 50) open issues
  with the label. Issues the watcher has finished with still count while they stay open and labelled, so raise
  the limit (or remove the label from finished issues) on a busy repository.
- **After the PR.** At each check the watcher checks the PR of each issue in `pr_opened`. When it is merged, the
  managed worktree and branch are removed only if clean and still at the published commit. Extra work is
  preserved and reported for manual cleanup. The issue is marked `pr_merged`. When it is closed without merging, the issue is marked
  `pr_closed` and not tried again on its own; the run folder and worktree are kept. Either way the issue gets a comment.
- **Trying again.** Remove the label and add it back. If that happens after the watcher finished with the issue
  (PR closed or merged, out of attempts, or ignored because the labeller lacked write access), the next check verifies
  the new labeller's access and starts a fresh run beside the old one (`gh-1-…-2`), with its own worktree and
  branch. An issue whose PR is still open is never started over: close the PR first, then re-add the label. The
  watcher reads when the label was added only for finished issues that changed since its last check.

Agents (`[watch] agent`):

| Agent | Command | Status |
| --- | --- | --- |
| `claude` | `claude -p --output-format json --permission-mode dontAsk`, prompt on standard input, `--max-budget-usd`, `--allowedTools`, `--add-dir` | Smoke-tested |
| `cursor` | `cursor-agent -p <prompt> --force --output-format text` | **Not verified.** Flags are a best guess. Run `agent smoke --agent cursor`; if it fails, set `agent_args` |
| `custom` | `agent_bin` with optional `agent_args` (`{prompt}` is replaced, else the prompt goes to stdin) | Any CLI that takes a prompt and exits |

On a Linux box:

1. Install the real agent CLI and make sure it can run headless without a login prompt: set its credential in the
   service's environment (for Claude, `ANTHROPIC_API_KEY`), not in your shell profile.
2. `gh` must be logged in for the issue host (`GH_HOST` for GitHub Enterprise, `GH_TOKEN` for a token). It needs
   to read issues, push branches and open PRs.
3. Install what the repo's own checks and UI demos need (the `check_command`, Playwright browsers and their system
   libraries).
4. Run it under systemd with `Restart=always`, a dedicated unprivileged user and `WorkingDirectory` set to a
   checkout inside its own dedicated parent directory (not alongside sibling repositories such as `~/src`). The
   default `[watch] add_dirs` grants the agent access to the checkout's parent directory so sibling worktrees are
   reachable, and the default allowed tools give it a shell there, so keep the directory and the user's reach small
   (or set `add_dirs` explicitly).
5. Run `simple-factory agent smoke` as that user before enabling the service.

## Local development

To work on `simple-factory` itself, install Git, Go (see [go.mod](go.mod)), and
[just](https://github.com/casey/just) (`brew install just` on macOS). The race-enabled tests
also need a C compiler. The scripted fixtures run without a live AI agent or GitHub login.

```bash
git clone https://github.com/naveenachyuta/simple-factory.git
cd simple-factory
just build
./bin/simple-factory --help
just smoke
```

`just smoke` runs one sample bug through the workflow. To try your build with an agent, put
the local binary first on your shell's `PATH` and load it in a **separate Git repository**.
`load` writes skills, instructions, and configuration into the current repo.

```bash
# From the simple-factory checkout
export PATH="$PWD/bin:$PATH"
cd /path/to/your/test-repo
simple-factory load
simple-factory doctor
```

After editing Go code or embedded skills, run `just build` again in the `simple-factory`
checkout. If you changed pipeline skills, run `simple-factory load --upgrade` in the test
repo to refresh its installed copies.

Run these checks from the `simple-factory` checkout:

```bash
just test       # Go tests with the race detector
just eval       # Rebuild and run all scripted fixtures
just check      # Before submitting: formatting, vet, tests, build, smoke, and full eval
```

### Compare skill or CLI changes

```bash
just build && ./bin/simple-factory eval run --out eval/results/before.json
# Make your changes, then rebuild and compare.
just build && ./bin/simple-factory eval run --out eval/results/after.json
./bin/simple-factory eval compare eval/results/before.json eval/results/after.json
```

`compare` exits non-zero on a regression. See the [eval guide](eval/README.md) for fixture
coverage and [CONTRIBUTING.md](CONTRIBUTING.md) for the development and release workflow.

## Plug-ins (skills only)

Swap any lane by pointing `[skills]` at your skill folder name — for example a custom
reviewer:

```toml
[skills]
review = "my-code-reviewer"
```

Put that skill under `.agents/skills/` for the generic layout, or `.cursor/skills/` or `.claude/skills/` for the default. It must still write the same
artifacts and drive the same CLI gates (`review.md` + `submit review`). Extra tools belong
inside that skill. See `assets/references/pipeline-skills.md`.

## Layout

```text
cmd/simple-factory/   CLI entrypoint
internal/              cli, state, load, fetch, worktree, watch, agent, eval
assets/                embedded skills, templates, references
```

How to build, test and release is in [CONTRIBUTING.md](CONTRIBUTING.md). What changed between versions is in
[CHANGELOG.md](CHANGELOG.md). What to know before letting it run unattended, and how to report a security
problem, is in [SECURITY.md](SECURITY.md).

In a loaded target repo:

```text
.simple-factory/
  config.toml
  loaded.json
  references/          # templates
  conversations/       # one folder per run (local history)
    run-…/
    gh-…
```
