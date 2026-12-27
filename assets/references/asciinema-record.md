# Asciinema recording (non-UI repro / regress)

For **CLI / API / script** drivers only. For browser/UI use `playwright-record.md`.

Requires: `asciinema` on PATH, `agg` for GIFs, and `ffmpeg` for pauseable MP4
([getting started](https://docs.asciinema.org/getting-started/),
[agg](https://docs.asciinema.org/manual/agg/installation/)).

## Goal

Record what a careful engineer would do locally to see the bug (before) and confirm the fix
(after) — not a silent one-liner that flashes and exits, and **not a unit-test run**.

The cast should make the story obvious: **how you started the system**, what you ran next,
what inputs mattered, and what went wrong or right.

**Hard rule:** do **not** record `go test` / `pytest` / `npm test` / similar as the demo.
Unit tests are covered by **gates** / CI. The recording must show a **local product run**.

## Must show: how you ran it locally

Near the **start** of the session, type the real bring-up command(s) so a PR reviewer can
copy them. Examples (use whatever this repo documents):

- `make dev-env` / `make run` / `just run`
- `docker compose up` / `docker-compose up`
- `./bin/<service> --config …`
- `npm run dev` then curl against it

Also show enough of startup (logs, “listening on …”) that it’s clear the process is up.
Put the same bring-up in `verify-repro-before.md` / `verify-repro-after.md` under **Driver**.

If bring-up is long, record a shortened but **honest** sequence (same commands a human would
use), not a hidden pre-started process with no context.

## Paths

Working copies (may be gitignored under conversations/):

```text
.simple-factory/conversations/<slug>/evidence/
  before.cast  before.gif  before.mp4
  after.cast   after.gif   after.mp4
```

These stay in the git-ignored run folder. **Do not copy them into the repository or commit
them**; `simple-factory pr` uploads them as GitHub attachments (MP4 = pauseable player, GIF =
quick glance when there is no MP4).

## What to show (general)

Treat the recording like a short local debug session:

1. **Bring-up** — the documented local command(s) (required)
2. Inspect config/flags/env when they matter
3. Hit the bug/fix path the way you would by hand (curl, CLI, logs)
4. Make the failure/success visible on screen
5. For long-running processes: show it’s up, exercise the path, then stop so the cast ends

Prefer the **same** session shape for before and after. Avoid blank / unreadable output —
glance at the GIF/MP4 before shipping.

## Playback: no endless loop + pauseable video

GitHub **GIFs loop by default** and you can’t pause mid-stream. Fix both:

1. Generate GIF with **`agg --no-loop`** so it plays once and **freezes on the last frame**
   (use a longer `--last-frame-duration` so the final output is readable).
2. Also produce **MP4** (`ffmpeg` from the GIF). `simple-factory pr` prefers MP4 and uploads
   it for GitHub’s **inline video player** (pause / scrub). GIF remains as a lightweight fallback.

## Record

Always set string env — asciinema rejects `null` in `env`:

```bash
EVIDENCE=".simple-factory/conversations/<slug>/evidence"
mkdir -p "$EVIDENCE"
export SHELL="${SHELL:-/bin/zsh}"
export TERM="${TERM:-xterm-256color}"
NAME=before   # or: after

# Driver MUST include local bring-up (make / compose / binary) then the repro/fix steps
asciinema rec "$EVIDENCE/${NAME}.cast" \
  --cols 120 --rows 35 \
  -c '<driver>' \
  --overwrite -y

python3 - "$EVIDENCE/${NAME}.cast" <<'PY'
import json, sys
from pathlib import Path
p = Path(sys.argv[1])
lines = p.read_text().splitlines()
h = json.loads(lines[0])
h["env"] = {k: ("" if v is None else str(v)) for k, v in (h.get("env") or {}).items()}
h["env"].setdefault("SHELL", "/bin/zsh")
h["env"].setdefault("TERM", "xterm-256color")
lines[0] = json.dumps(h)
p.write_text("\n".join(lines) + "\n")
PY

# Play once, freeze on last frame (readable); then MP4 for pause/scrub in the PR
agg --font-size 16 --no-loop --last-frame-duration 8 \
  "$EVIDENCE/${NAME}.cast" "$EVIDENCE/${NAME}.gif"

# even dimensions required by libx264
ffmpeg -y -i "$EVIDENCE/${NAME}.gif" \
  -vf "scale=trunc(iw/2)*2:trunc(ih/2)*2" \
  -movflags +faststart -pix_fmt yuv420p \
  "$EVIDENCE/${NAME}.mp4"
```

## For the PR

Nothing to stage or commit. `simple-factory pr` reads `evidence/` in the run folder.

PR body is built by `simple-factory pr` (prefers pauseable MP4; GIF if no MP4).
