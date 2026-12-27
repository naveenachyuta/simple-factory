# Problem statement template

Write `.simple-factory/conversations/<slug>/problem.md` with the shape below.
This file is what the **user** approves and what later lanes read — so it must be clear in
plain language and must not drop important facts from the source.

**Intake rule:** use only the Slack / GitHub issue / inline question (and user chat
clarifications). Do **not** inspect the repository or propose a code-level fix here.

**Writing rules** (also see `plain-language.md` — same bar for the whole pipeline)
- Short sentences. Everyday words. A junior engineer should get it on the first read.
- Prefer concrete facts from the source over abstract labels.
- Do not invent causes, file paths, or a fix.
- Do not drop important data the source gave (examples, numbers, who is affected,
  constraints, deadlines, “don’t do X”). If it won’t fit cleanly in Summary, put it in Details.

---

## Shape

```markdown
# Summary

**Type:** bug | feature | learn

<2–5 short sentences in plain words covering:>
- What is wrong, missing, or what we need to understand
- Why it matters, if the source says so
- What “done” looks like (for learn: what question is answered)

# Details

<Omit this entire heading if Summary already has everything important.>

Only add what is needed so nothing important is lost. Use short bullets, not essays:

- **Now vs wanted** — bugs: today vs should; features: missing vs wanted; learn: what we know vs what we need to find out
- **Who / where** — who is affected, which area, if named
- **Constraints / out of scope** — must keep / must not do
- **Done when** — testable outcomes (learn: questions answered / brief delivered)
- **Open questions** — anything unclear; or “none”
- **From the source** — 1–3 short quotes/paraphrases only when they clarify wording
```

---

## Type

Exactly one of (see `work-kinds.md`):

- `bug` — something is wrong or broken vs expected behavior → **ship track**
- `feature` — something new or extended that does not exist yet → **ship track**
- `learn` — understand / explore / adhoc Q&A / “what if …” with **no ship yet** → **learn track**

If unsure, pick the best fit, say so under Open questions in Details, and do not leave Type blank.

---

## Summary vs Details

| Put in **Summary** | Put in **Details** (only if needed) |
|---|---|
| Type | Extra examples, numbers, edge cases from the source |
| The problem or question in plain words | Full now-vs-wanted if Summary would get long |
| Why it matters (brief) | Who/where, constraints, out of scope |
| What done looks like (brief) | Done-when checklist, open questions, key quotes |

The user gate should make sense from **Summary** alone. Details must not contradict Summary;
they only add missing important data.
