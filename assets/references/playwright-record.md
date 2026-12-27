# Playwright recording (UI / browser repro / regress)

Use when the driver is a **browser or UI** flow. For CLI/API/script drivers use
`asciinema-record.md` (GIF) instead.

Drive a **real local UI** (app running as docs say). Do **not** use unit/component test
commands as the before/after demo — those belong in **gates** / CI.

Requires: Node + Playwright. See [Playwright videos](https://playwright.dev/docs/videos).
`simple-factory pr` converts WebM → H.264 MP4 (`ffmpeg`) and **uploads** the MP4 to GitHub
user-attachments when the host supports it, so the PR description gets an **inline video player**.
On hosts where the upload fails (some GitHub Enterprise servers), the PR body names the file and
says it could not be attached. Nothing is committed to the repository either way.

## Paths

Working copies:

```text
.simple-factory/conversations/<slug>/evidence/
  before.webm
  after.webm
```

These stay in the git-ignored run folder. **Do not copy them into the repository or commit
them**; `simple-factory pr` converts WebM to MP4 there and uploads it as a GitHub attachment.

## Record

Same Playwright script for before (repro) and after (regress):

```ts
import { test } from "@playwright/test";

test.use({
  video: { mode: "on", size: { width: 1280, height: 720 } },
});

test("repro", async ({ page }) => {
  // … navigate / click / assert bug (before) or fixed behavior (after)
});
```

```bash
EVIDENCE=".simple-factory/conversations/<slug>/evidence"
mkdir -p "$EVIDENCE"
NAME=before   # or: after

npx playwright test path/to/evidence-driver.spec.ts --output "$EVIDENCE/pw-$NAME"
find "$EVIDENCE/pw-$NAME" -name '*.webm' -exec cp {} "$EVIDENCE/${NAME}.webm" \;
```

## For the PR

Nothing to stage. `simple-factory pr` reads `evidence/` in the run folder, converts, uploads,
and embeds player URLs in the body.

Needs: `ffmpeg` on PATH, `gh` auth with push access to the repo.
