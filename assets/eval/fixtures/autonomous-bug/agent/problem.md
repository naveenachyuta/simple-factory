# Summary

**Type:** bug

`Add` adds instead of subtracting. Done when `Add(a, b)` returns `a - b` and the unit tests pass.

# Details

- **Now vs wanted** — `Add(3, 1)` returns `4` today; it should return `2`.
- **Done when**
  - [ ] `Add` subtracts
  - [ ] `go test ./...` passes
