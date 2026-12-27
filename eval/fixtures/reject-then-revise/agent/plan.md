## Approach
`Add` in `calc.go` adds today; it should subtract. Change the body and update the unit test.

## Diagram
_(skipped — one-file fix)_

## Steps
1. `calc.go` — `Add` returns `a - b`.
2. `calc_test.go` — expect `Add(3, 1) == 2`.
3. Run `go test ./...`.

## Tests
- Regression: `TestAdd` covers subtract.

## Risks
- Callers that still want addition — out of scope; problem owns the contract.

## Out of scope
- Other operators, benchmarks, exports.
