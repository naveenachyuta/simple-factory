---
name: simple-factory-pr
description: >
  After simple-factory review approval, push the branch and open a draft PR. Screenshots and
  recordings are uploaded from the run's evidence folder as GitHub attachments, never
  committed. Use as the final lane.
---

# simple-factory-pr

## Steps

1. Confirm `review_approved`. If a worktree was used (`simple-factory status` shows
   `worktree:`), stage/commit from that path; `simple-factory pr` pushes from it.
2. Leave verify evidence where it is: `.simple-factory/conversations/<slug>/evidence/`.
   **Never copy it into the repository or commit it.** Only config and the install manifest
   belong in Git under `.simple-factory/`. `simple-factory pr` uploads evidence as GitHub attachments,
   and rejects run files or `pipeline-evidence/` anywhere in outgoing history. Prefer **MP4** for CLI
   demos (pauseable); GIF should be `agg --no-loop`.

3. Ensure other commits follow Conventional Commits / user git rules.
4. Run:

```bash
simple-factory pr <slug>
```

The target is the starting branch on `origin`, not an inferred default. Check the `base:` shown by
`simple-factory status <slug>`. The CLI pushes the submitted commit without checking out a
different branch. If creation was interrupted, retry the same command to recover a matching PR.
Only a canonical issue link is copied from source metadata. Keep private text and internal links
out of public summaries, plans, verification notes and evidence.

**PR title:** the CLI sets it to `feat: <slug>` when the problem's Type is `feature` and
`fix: <slug>` otherwise. If the slug does not read well as a title, change it afterwards with
`gh pr edit --title "<plain title>"`.

PR title/body/`summary:` in the user update must follow `plain-language.md` (junior-clear).

**PR description:** `simple-factory pr` looks for a GitHub PR template
(`.github/pull_request_template.md`, `PULL_REQUEST_TEMPLATE.md`,
`.github/PULL_REQUEST_TEMPLATE/*.md`, etc.). If one exists, that body is used (plus a short
pipeline metadata footer and any repro recordings). If none exists, it uses the pipeline
default Summary / Test plan body.

**The CLI fills the template for you.** Sections that hold only a comment (for example
`## Change Description`, `## Test Plan`) are filled from `problem.md` Summary, `plan.md`
Approach and the verify results (gates, acceptance, demo or repro). If a section it should
fill has nothing to say, `simple-factory pr` stops **before pushing** and names the section:
fix the artifact, do not paste filler. Empty sections it does not recognise are listed as
warnings; fill those by hand with `gh pr edit`. After the PR opens, read the body once
(`gh pr view --json body`) and confirm no section is empty.

When verify fell back to tests, the **Test plan** says so in plain words: that full local
verification could not be done, and which unit, integration and smoke tests ran instead. The
CLI writes that from the record, appending a test plan if the template did not consume the
verification report (including waivers), so do not edit it out of the body.

What the CLI puts in the PR body, from `evidence/` in the run folder:

| Artifact | PR body |
|---|---|
| `before.png` / `after.png` | upload → image under **Screenshots** |
| `before.mp4` / `after.mp4` (CLI or UI) | upload → **bare URL** under **Repro recordings** (inline player — pause/scrub) |
| `before.webm` / `after.webm` (UI) | `ffmpeg` → MP4 → same as above |
| `before.gif` / `after.gif` only | upload → inline GIF (should be `--no-loop`) |

A file that cannot be uploaded is named in the body instead of linked. Needs `gh` auth with
push access, and `ffmpeg` for WebM.

5. Finish with:

```text
## Simple Factory · draft PR
pr: <url>
branch: <user>/simple-factory/<slug>
summary: <2–5 sentences of what changed and why>
slug: <slug>
```

Do not merge. Do not mark ready-for-review unless asked.
