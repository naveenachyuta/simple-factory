## Approach
Update `Add` in `calc.go` to return `a - b` and update `TestAdd`.

## Steps
1. Change `calc.go` to subtract.
2. Update `calc_test.go` to expect `2`.
3. Run `go test ./...`.

## Tests
- Regression: `TestAdd` checks `Add(3, 1) == 2`.

## Out of scope
- Other operators.
