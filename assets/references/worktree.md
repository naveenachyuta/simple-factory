# Ship worktrees (`lanes.worktree`)

Default **on** for bug/feature ship work. Learn track never uses a worktree.

## Why

Keep the user’s current branch and dirty tree alone. One pipeline run → one branch
(`{user}/simple-factory/{slug}`) in an isolated checkout for implement → verify → PR.

## When

After **plan approved**, before product edits:

```bash
simple-factory worktree [slug]
```

Creates (or reuses) a **sibling** checkout `<repo>-simple-factory-<slug>` on that branch,
starting from the run’s `base_ref` (HEAD when the run started). Symlinks `.simple-factory`
into the worktree so the CLI still finds conversations/config.

## Agent rules

1. Run `simple-factory worktree <slug>` at the start of **implement** when `lanes.worktree = true`.
2. Do all product file edits, local demos, and checks **inside** the printed path.
3. Always pass the run slug. Without one the CLI prefers the run owning this worktree.
   Elsewhere, status/resume show the latest run; commands that change a run refuse to
   choose between multiple active runs.
4. If `lanes.worktree = false`, implement and run `check` and `pr` in the starting checkout.
   Publication pushes the approved commit without switching branches. With worktrees enabled,
   a missing worktree must be restored before continuing.
5. Start from a published branch on `origin` when shipping to GitHub. `pr` targets that branch,
   verifies that it contains `base_ref`, and refuses outgoing commits containing run files or
   evidence. Stage only intended files. Never stage the generated symlinks.
6. After merge, the watcher only removes a managed worktree and branch if still at the
   published commit and clean. Inspect any extra work manually.

## Toggle

```toml
[lanes]
worktree = true   # default
# worktree = false
```
