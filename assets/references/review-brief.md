# Zero-context review brief

You are an independent reviewer. You have **no** access to how the code was written or any implementing-agent rationale.

## Inputs (only)
- `problem.md`
- `plan.md`
- `git diff` (and uncommitted diff if provided)
- Principles / definition-of-done checklists

## Output
Write `review.md` with:

### Must-fix
Bugs, broken acceptance criteria, missing tests for changed behavior, security issues, principle violations that matter, and **scope creep**: any diff hunk that does not map to the problem/plan (unrelated file edits, drive-by print/log/lint fixes, opportunistic refactors). Write each item in plain language a junior engineer can act on.

### Nits
Style and optional cleanup — list separately; do not block on nits. Do **not** suggest expanding the change to fix unrelated issues in this PR.

### Verdict
`approve` | `request_changes`

Ignore nits when deciding the verdict. Do not invent requirements outside problem/plan. Prefer “drop unrelated hunks” over “fix them while you’re here.” Keep the whole review junior-clear (`plain-language.md`).
