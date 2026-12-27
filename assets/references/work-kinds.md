# Work kinds (bug · feature · learn)

Every **ship** run has Type `bug` or `feature` in `problem.md`. Type `learn` exists only when
`lanes.learn = true`. Intake classifies; the orchestrator picks the track.

| Type | What the user is doing | Track |
|---|---|---|
| **`bug`** | Something is wrong vs expected behavior | **Ship track** — full gates; include repro/regress demos |
| **`feature`** | Add or extend behavior that does not exist yet | **Ship track** — full gates; demo (before and after when it changes something that exists, otherwise at least after); no bug repro/regress |
| **`learn`** | Understand the repo, adhoc Q&A, “what if …”, explore — **no ship yet** | **Learn track** — only if `lanes.learn = true` |

## `lanes.learn` (on/off)

```toml
[lanes]
learn = false   # default: learn track off
```

| `lanes.learn` | Behavior |
|---|---|
| **`false`** | Learn track **ignored completely**. Explain / explore / “what if” / onboard questions are **not** pipeline work — answer with the coding agent directly (no `start`, no Type=`learn`). Only `bug` / `feature` enter the pipeline. |
| **`true`** | Classify those asks as Type=`learn` and run the learn track below. |

## How to classify (intake)

Use source wording only. If `lanes.learn = false`, **never** pick `learn` — if the ask is not
clearly a bug or feature to ship, **do not start the pipeline**; answer in chat instead.

| Signals | Type (when learn enabled) | When learn disabled |
|---|---|---|
| broken, fails, regression, incorrect, error | `bug` | `bug` |
| add, support, enable, new endpoint/flag/UI | `feature` | `feature` |
| explain, how does, where is, onboard, “what if …”, explore without shipping | `learn` | **out of pipeline** — answer directly |

If they ask to **ship** a change that came from exploration, start a `bug` / `feature` run.

## Ship track (`bug` | `feature`)

```text
intake → problem gate
  → [bug only] verify·repro (+ record)
  → [optional] context
  → plan → plan gate
  → [feature that changes something existing] verify·demo before
  → implement
  → verify·after (regress if bug, demo if feature; gates; acceptance) → code gate
  → review → review gate
  → pr
```

## Learn track (`learn`) — only if `lanes.learn = true`

```text
intake → problem gate
  → follow [skills].learn
  → answer in chat + optional brief
  → stop (no plan/implement/review/PR)
```

If `lanes.learn = false` and a run somehow has Type=`learn`, log
`lane:learn skipped (disabled)` and stop — do not run the onboarding skill.

## Config

```toml
[lanes]
learn = false

[skills]
learn = "learn-new-repository"   # used only when lanes.learn = true
```
