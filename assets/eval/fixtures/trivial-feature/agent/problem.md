# Summary

**Type:** feature

`Greet` should say `hello` instead of `hi`. Callers want a clearer greeting. Done when
`Greet(name)` returns `hello ` + name and the unit tests pass.

# Details

- **Now vs wanted** — `Greet("Ada")` returns `hi Ada` today; it should return `hello Ada`.
- **Constraints / out of scope** — keep the name `Greet`; do not add locales or templates.
- **Done when**
  - [ ] `Greet` uses the `hello` prefix
  - [ ] test expects `Greet("Ada") == "hello Ada"`
  - [ ] `go test ./...` passes
- **Open questions** — none
