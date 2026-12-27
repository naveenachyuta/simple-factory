# negative-gate-guards

Verifies that negative gate refusals and stricter structure scorers reject broken states:
- Missing `standards-check.md`
- Missing `verify-gates.md` / verify artifacts
- `verify-repro-after.md` with `result: still_failing`
- Code modified after `simple-factory check` (stale `tree:`)
- Empty plan headings and invalid review verdict
