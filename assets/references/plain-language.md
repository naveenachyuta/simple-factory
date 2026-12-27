# Plain language (whole pipeline)

**Universal rule:** every artifact and every user-facing update must be understandable on a
first read by a **junior engineer** (and ideally by a non-specialist for the “what / why”
parts). This applies to problem, context, plan, implement updates, verify notes, review
must-fixes, PR summary, and chat replies at gates.

## Do

- Short sentences. Everyday words.
- Say **what** is wrong/missing, **why** it matters, and **what** we will change — before how.
- Prefer concrete names people already know (`Add` returned the sum) over abstract labels
  (“operator dispatch path”).
- Keep path/symbol citations when they help locate code; explain them in plain words next to
  the citation when needed.

## Don’t

- Jargon piles, buzzwords, or design-essay tone in user updates.
- Assuming the reader already knows the codebase layout.
- Hiding the point behind process or architecture vocabulary.

## Quick check

Before you show a gate update or finalize an artifact: *Would a junior on this team get this
without asking what a term means?* If not, rewrite.

Bad: “Refactored the arithmetic operator dispatch path and aligned fixture expectations.”
Good: “`Add` was adding. It should subtract. I changed it to subtract and updated the test.”
