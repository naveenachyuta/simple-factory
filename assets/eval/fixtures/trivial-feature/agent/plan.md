## Approach
Change `Greet` in `greet.go` from `hi` to `hello` and update the unit test.

## Diagram
_(skipped — one-file feature)_

## Steps
1. `greet.go` — return `"hello " + name`.
2. `greet_test.go` — expect `hello Ada`.
3. Run `go test ./...`.

## Tests
- Cover new greeting string.

## Risks
- Callers that matched on `hi ` — out of scope for this change.

## Out of scope
- i18n, templates, extra greetings.
