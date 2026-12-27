# Summary

**Type:** bug

`Add` is supposed to subtract two numbers, but it adds them instead. Callers that expect
subtraction get the wrong answer. Done when `Add(a, b)` returns `a - b` and the unit tests pass.

# Details

- **Now vs wanted** — `Add(3, 1)` returns `4` today; it should return `2`.
- **Constraints / out of scope** — keep the name `Add`; do not change other calc APIs or rename the package; update the unit test.
- **Done when**
  - [ ] `Add` subtracts
  - [ ] test expects `Add(3, 1) == 2`
  - [ ] `go test ./...` passes
- **Open questions** — none
