---
name: simple-factory-intake
description: >
  Turn simple-factory source.json into problem.md only — no repo exploration. Classify Type
  as bug or feature (or learn only if lanes.learn is true). Use right after start.
---

# simple-factory-intake

**Source-only.** Do **not** open the codebase, search symbols, or invent a fix.

## Steps

1. Read **only** `source.json`, `problem-statement.md`, `work-kinds.md`, and
   `.simple-factory/config.toml` `[lanes].learn`.
   Do **not** browse the repo.
   - A Slack permalink records identifiers, **not the thread text**. Use an authorized Slack
     integration to read the thread with `channel` and `thread_ts` (parent); `ts` identifies
     the linked message. For older records without `thread_ts`, use `ts`.
   - A `raw_url` is also just a pointer. Use an authorized integration for that source.
     If the content is unavailable, **stop and ask the user to paste it** before classifying
     or submitting. Do not infer the request from a URL.
   - The Summary can appear in a PR. Paraphrase the request; keep pasted text, private links,
     credentials and other sensitive details out of publishable artifacts.
2. Classify Type from the source wording alone:
   - **`bug`** — broken / wrong vs expected
   - **`feature`** — add or extend behavior to ship
   - **`learn`** — **only if** `lanes.learn = true` — explain / explore / Q&A without shipping
3. If the ask is explain/explore/Q&A and **`lanes.learn = false`**: do **not** write
   `problem.md` or submit. Tell the orchestrator this is out of pipeline — answer directly in
   chat. Stop this lane.
4. Otherwise write `.simple-factory/conversations/<slug>/problem.md`:
   - **`# Summary`** — Type + plain-language ask + done-when. Junior-clear.
   - **`# Details`** — only if needed.
5. Show **`## Simple Factory · problem (gate)`** from `user-updates.md`. State track (ship vs learn).
6. `simple-factory submit problem`
7. **Human:** approve / revise / stop. If the change is simple, also ask about the fast lane (see
   `simple-factory` skill, "Fast lane"), naming the skipped steps. **Autonomous:** `approve problem --agent-judgment`.
