# Test examples

Copy the *shape*, adapt the syntax to the repository's language and framework.

- [Unit test (AAA, injected clock)](#unit-test)
- [Parametrized cases](#parametrized-cases)
- [Regression test](#regression-test)
- [Contract test suite](#contract-test-suite)
- [Integration test with a real dependency](#integration-test)
- [Component / API test](#component-test)
- [Property-based test](#property-based-test)
- [Fuzz test](#fuzz-test)
- [Benchmark](#benchmark)
- [Snapshot / golden test](#snapshot-test)
- [Smoke test](#smoke-test)
- [Load test with thresholds](#load-test)

---

## Unit test

Arrange / Act / Assert, injected clock, data inline.

```python
def test_token_is_rejected_after_expiry():
    clock = FakeClock(datetime(2025, 1, 1, 12, 0, tzinfo=UTC))
    issuer = TokenIssuer(clock=clock, ttl=timedelta(minutes=5))
    token = issuer.issue(user_id="u-1")

    clock.advance(timedelta(minutes=5, seconds=1))

    with pytest.raises(TokenExpired):
        issuer.verify(token)
```

## Parametrized cases

Each case is reported independently. Never loop over cases with bare asserts.

```python
@pytest.mark.parametrize(
    ("raw", "expected"),
    [
        pytest.param("1s", timedelta(seconds=1), id="seconds"),
        pytest.param("250ms", timedelta(milliseconds=250), id="millis"),
        pytest.param("2h", timedelta(hours=2), id="hours"),
    ],
)
def test_parse_duration_accepts_valid_units(raw, expected):
    assert parse_duration(raw) == expected
```

```go
func TestParseDuration(t *testing.T) {
    tests := []struct {
        name string
        in   string
        want time.Duration
    }{
        {"seconds", "1s", time.Second},
        {"millis", "250ms", 250 * time.Millisecond},
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {   // subtest: each case reported separately
            got, err := ParseDuration(tt.in)
            if err != nil {
                t.Fatalf("ParseDuration(%q) error: %v", tt.in, err)
            }
            if got != tt.want {
                t.Errorf("ParseDuration(%q) = %v, want %v", tt.in, got, tt.want)
            }
        })
    }
}
```

## Regression test

Written first, fails before the fix, references the bug.

```python
def test_refund_of_partially_refunded_order_does_not_exceed_original_total():
    # Regression: ISSUE-1234 — second partial refund ignored the first.
    order = Order(total=Decimal("100.00"), refunded=Decimal("60.00"))

    with pytest.raises(RefundExceedsTotal):
        order.refund(Decimal("50.00"))
```

## Contract test suite

One suite, every implementation of the port. The fake runs in the fast stage; the real adapter
runs in the integration stage. This is what proves components are replaceable.

```python
# tests/contract/test_user_repository.py
import pytest

@pytest.fixture(
    params=[
        "memory",
        pytest.param("postgres", marks=pytest.mark.integration),
    ]
)
def repo(request):
    if request.param == "memory":
        return InMemoryUsers()
    dsn = request.getfixturevalue("postgres_dsn")   # see integration fixture below
    repo = PostgresUsers.connect(dsn)
    repo.truncate_for_tests()
    return repo


def test_get_returns_saved_user(repo):
    repo.save(User(id="u-1", email="a@example.com"))

    assert repo.get("u-1") == User(id="u-1", email="a@example.com")


def test_get_unknown_user_raises_not_found(repo):
    with pytest.raises(UserNotFound):
        repo.get("missing")


def test_save_overwrites_existing_user(repo):
    repo.save(User(id="u-1", email="old@example.com"))

    repo.save(User(id="u-1", email="new@example.com"))

    assert repo.get("u-1").email == "new@example.com"
```

## Integration test

Real dependency in a throwaway container; migrations applied exactly as in production.

```python
# tests/conftest.py
from testcontainers.postgres import PostgresContainer

@pytest.fixture(scope="session")
def postgres_dsn():
    with PostgresContainer("postgres:16-alpine") as pg:
        dsn = pg.get_connection_url()
        run_migrations(dsn)
        yield dsn
```

## Component test

The real router and handlers, with fakes behind the ports. No network, no database.

```go
func TestCreateOrder_ReturnsCreatedWithTotal(t *testing.T) {
    catalog := memory.NewCatalog(map[string]Money{"sku-1": MustMoney("9.99")})
    orders := memory.NewOrders()
    router := httpadapter.NewRouter(app.NewPlaceOrder(catalog, orders, memory.NewNotifier()))

    req := httptest.NewRequest(http.MethodPost, "/orders",
        strings.NewReader(`{"sku":"sku-1","qty":2,"email":"a@example.com"}`))
    rec := httptest.NewRecorder()
    router.ServeHTTP(rec, req)

    if rec.Code != http.StatusCreated {
        t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusCreated, rec.Body)
    }
    if !strings.Contains(rec.Body.String(), `"total":"19.98"`) {
        t.Errorf("body = %s, want total 19.98", rec.Body)
    }
}
```

## Property-based test

State an invariant; let the framework search for counterexamples.

```python
from hypothesis import given, strategies as st

@given(st.dictionaries(st.text(), st.integers()))
def test_encode_then_decode_round_trips(payload):
    assert decode(encode(payload)) == payload


@given(
    balance_a=st.integers(min_value=0, max_value=10**9),
    balance_b=st.integers(min_value=0, max_value=10**9),
    amount=st.integers(min_value=0, max_value=10**9),
)
def test_transfer_conserves_total_money(balance_a, balance_b, amount):
    a, b = Account(balance_a), Account(balance_b)

    try:
        transfer(a, b, amount)
    except InsufficientFunds:
        pass

    assert a.balance + b.balance == balance_a + balance_b
```

## Fuzz test

For anything that reads untrusted input. Seed with known cases; assert "no crash" plus any cheap
invariant. Commit the corpus; turn every crash into a regression test.

```go
func FuzzParseDuration(f *testing.F) {
    for _, seed := range []string{"1s", "250ms", "", "-1h", "9999999999h"} {
        f.Add(seed)
    }
    f.Fuzz(func(t *testing.T, in string) {
        d, err := ParseDuration(in)
        if err != nil {
            return   // rejecting input is fine; panicking or hanging is not
        }
        again, err := ParseDuration(d.String())
        if err != nil || again != d {
            t.Fatalf("round trip failed: %q -> %v -> %v (%v)", in, d, again, err)
        }
    })
}
```

```rust
// fuzz/fuzz_targets/parse.rs  (cargo-fuzz)
#![no_main]
libfuzzer_sys::fuzz_target!(|data: &[u8]| {
    let _ = my_crate::parse(data);
});
```

## Benchmark

Benchmark realistic inputs; report allocations; compare against a baseline with a statistical
tool rather than eyeballing a single run.

```go
func BenchmarkEncode(b *testing.B) {
    payload := loadFixture(b, "testdata/typical_order.json")
    b.ReportAllocs()
    for b.Loop() {   // Go 1.24+; use `for i := 0; i < b.N; i++` on older versions
        if _, err := Encode(payload); err != nil {
            b.Fatal(err)
        }
    }
}
```

```bash
set -eu
out=$(mktemp -d)
git worktree add --detach "$out/base" HEAD
trap 'git worktree remove "$out/base"' EXIT
(cd "$out/base" && go test -run=^$ -bench=Encode -count=10 ./codec) > "$out/old.txt"
go test -run=^$ -bench=Encode -count=10 ./codec > "$out/new.txt"
benchstat "$out/old.txt" "$out/new.txt"
```

## Snapshot test

Only for large, stable outputs. Review every snapshot diff; never bulk-update to make CI green.

```python
def test_invoice_renders_line_items_and_tax(snapshot):
    invoice = Invoice(lines=[Line("Widget", 2, Decimal("9.99"))], tax_rate=Decimal("0.08"))

    assert render_invoice(invoice) == snapshot
```

## Smoke test

Runs against a freshly built artifact or a fresh deployment. Checks it starts, is healthy, and
the single most critical path responds. Fast and binary: pass or fail.

```bash
#!/usr/bin/env bash
# Usage: scripts/smoke.sh <base-url>
set -euo pipefail

base_url="${1:?usage: smoke.sh <base-url>}"
deadline=$((SECONDS + 60))

until curl -fsS --max-time 2 "$base_url/healthz" >/dev/null; do
  if (( SECONDS >= deadline )); then
    echo "FAIL: $base_url/healthz not ready after 60s" >&2
    exit 1
  fi
  sleep 2
done

if ! body=$(curl -fsS --max-time 5 "$base_url/api/v1/version"); then
  echo "FAIL: GET /api/v1/version" >&2
  exit 1
fi
if ! grep -q '"version"' <<<"$body"; then
  echo "FAIL: unexpected /api/v1/version body: $body" >&2
  exit 1
fi

echo "PASS: smoke $base_url"
```

## Load test

Thresholds make it a gate, not just a graph.

```javascript
// load/checkout.js  (k6)
import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  stages: [
    { duration: '1m', target: 50 },   // ramp up
    { duration: '5m', target: 50 },   // steady state
    { duration: '1m', target: 0 },    // ramp down
  ],
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<300', 'p(99)<800'],
  },
};

export default function () {
  const res = http.get(`${__ENV.BASE_URL}/api/v1/items`);
  check(res, { 'status is 200': (r) => r.status === 200 });
  sleep(1);
}
```
