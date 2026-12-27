## Approach
Change `Add` in `calc.go` from `a + b` to `a - b` and update `TestAdd`.

## Steps
1. Edit `calc.go` to return `a - b`.
2. Update `calc_test.go` to expect `2`.
3. Run `go test ./...`.

## Tests
- Regression: `TestAdd` checks `Add(3, 1) == 2`.

## Out of scope
- Other operators or exports.
