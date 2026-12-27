# Security

## Reporting a problem

Please report a security problem privately, not in a public issue. Use **Report a vulnerability** on the repository's [Security tab](https://github.com/naveenachyuta/simple-factory/security/advisories/new). Say what you did, what happened, and which version (`simple-factory --version`) you used.

Fixes are made on the latest release only.

## What to know before you run it

simple-factory runs commands on your machine and can drive a coding agent with nobody watching. Treat it like any tool that executes code from a repository.

- **`simple-factory check` runs `check_command` from `.simple-factory/config.toml` through `sh`.** Anyone who can change that file in a repository can run commands as you when you run the check. Read the file in repositories you do not own.
- **`run` and `watch` hand the repository to a headless agent that approves its own gates.** The agent can run the tools you allow in `[watch] allowed_tools`, and it reads issue text written by other people. An issue can contain instructions aimed at the agent. The watcher only takes an issue whose label was added by someone with write access to the repository, so that label is the gate: add it only to issues you have read. By default `[watch] add_dirs` grants access to the parent directory of the checkout (so git worktrees created beside it are reachable); keep the checkout in its own dedicated directory (not beside unrelated repositories or secrets) or set `add_dirs` explicitly. Keep `allowed_tools` short, set `budget_usd` and `timeout`, and run the watcher as a user with little access, as the README describes under "Running it unattended".
- **Publishing opens a draft pull request.** Local users can stop after review. The pipeline never merges. A person reviews before anything reaches the main branch; keep branch protection on.
- **Credentials come from `gh`.** The CLI stores no token. It asks `gh` for one when it attaches evidence files to a pull request, and sends it only to the uploads host of the repository's own GitHub server.
- **Separate local history from public output.** `load` ignores conversations, generated references and watcher state. New runs keep pasted requests and non-issue URLs out of generated slugs and PR source lines. Older slugs may contain request text; start a fresh run if necessary. PRs still include the summary, approach, verification report, uploaded evidence and recognized issue references. Watcher comments can include failure messages and tool refusals. Review these outputs before using private input with a public repository.
