# Principle examples

Short before/after pairs. Python is used for most examples for readability; Go and TypeScript
show the same ideas where the language changes the idiom. Apply the *idea*, not the syntax.

---

## KISS

**Before** — a pattern where a function would do:

```python
class DiscountStrategyFactory:
    def create(self, kind: str) -> "DiscountStrategy":
        return {"none": NoDiscount, "member": MemberDiscount}[kind]()

price = DiscountStrategyFactory().create(kind).apply(price)
```

**After:**

```python
def discounted(price: Decimal, is_member: bool) -> Decimal:
    return price * Decimal("0.9") if is_member else price
```

Introduce the strategy/port only when a third, genuinely different discount rule shows up.

---

## YAGNI

**Before** — options nobody asked for:

```python
def export_report(rows, fmt="csv", compress=False, encrypt=False, plugin=None, retries=3):
    ...
```

**After** — exactly the requirement ("export CSV"):

```python
def export_csv(rows: Iterable[Row], out: TextIO) -> None:
    writer = csv.writer(out)
    for row in rows:
        writer.writerow(row.as_tuple())
```

---

## DRY (knowledge, not text)

**Before** — the same business rule in two places, guaranteed to drift:

```python
# signup.py
if len(password) < 12: raise WeakPassword()
# reset.py
if len(password) < 10: raise WeakPassword()   # already drifted
```

**After:**

```python
# domain/password.py
MIN_PASSWORD_LENGTH = 12

def validate_password(password: str) -> None:
    if len(password) < MIN_PASSWORD_LENGTH:
        raise WeakPassword(MIN_PASSWORD_LENGTH)
```

**Incidental duplication — leave it alone:** `invoice_total()` and `cart_total()` may both
sum line items today, but finance and checkout change them for different reasons. Merging them
couples two teams' rules.

---

## Separation of Concerns

**Before** — HTTP, validation, business rule, SQL, and email in one function:

```python
@app.post("/orders")
def create_order(req):
    data = req.json()
    if data["qty"] <= 0: return 400
    total = data["qty"] * db.execute("SELECT price FROM items WHERE id=%s", data["id"])[0]
    db.execute("INSERT INTO orders ...", ...)
    smtp.send(data["email"], f"Total {total}")
    return 201
```

**After** — each layer does one job:

```python
# domain/order.py — pure, no I/O
@dataclass(frozen=True)
class Order:
    item_id: str
    qty: int
    unit_price: Decimal

    def __post_init__(self):
        if self.qty <= 0:
            raise InvalidQuantity(self.qty)

    @property
    def total(self) -> Decimal:
        return self.unit_price * self.qty

# app/place_order.py — orchestration via ports
class PlaceOrder:
    def __init__(self, catalog: Catalog, orders: OrderRepository, notifier: Notifier):
        self._catalog, self._orders, self._notifier = catalog, orders, notifier

    def __call__(self, item_id: str, qty: int, email: str) -> Order:
        order = Order(item_id, qty, self._catalog.price_of(item_id))
        self._orders.save(order)
        self._notifier.order_placed(email, order)
        return order

# adapters/http.py — translate HTTP <-> use case, nothing else
@app.post("/orders")
def create_order(req):
    body = OrderRequest.parse(req.json())          # boundary validation
    order = place_order(body.item_id, body.qty, body.email)
    return 201, OrderResponse.from_domain(order)
```

---

## Law of Demeter

**Before:**

```python
city = order.customer.profile.address.city
if city in REMOTE_CITIES: fee += 10
```

**After** — ask the object that owns the knowledge:

```python
fee += order.remote_delivery_surcharge()
```

Or pass only what the function needs:

```python
def delivery_fee(city: str) -> Decimal: ...
```

---

## SOLID

### Single Responsibility

```python
# Before: changes when the report layout changes AND when the storage changes
class Report:
    def render(self): ...
    def save_to_s3(self): ...

# After
def render_report(data: ReportData) -> str: ...
class ReportStore(Protocol):
    def put(self, name: str, body: str) -> None: ...
```

### Open/Closed — once the second variant exists

```go
// Before: every new channel edits this switch, in several files.
func notify(kind string, msg string) error {
    switch kind {
    case "email": return sendEmail(msg)
    case "sms":   return sendSMS(msg)
    }
    return fmt.Errorf("unknown kind %q", kind)
}

// After: add a channel by adding a type; existing code is untouched.
type Notifier interface {
    Notify(ctx context.Context, msg string) error
}
```

### Liskov Substitution

```python
# Violation: callers of Cache must now special-case ReadOnlyCache.
class ReadOnlyCache(Cache):
    def set(self, k, v):
        raise NotImplementedError

# Fix: split the interface (see ISP) so read-only callers depend on a Reader only.
```

### Interface Segregation — consumer-owned, minimal

```go
// Defined in the package that USES it, with only the method it calls.
package billing

type PriceLookup interface {
    PriceOf(ctx context.Context, sku string) (Money, error)
}
```

### Dependency Inversion

```typescript
// Before: business logic welded to a vendor
class Checkout {
  private stripe = new Stripe(process.env.STRIPE_KEY!);
}

// After: depend on a port; wire the vendor at the composition root
interface PaymentGateway {
  charge(amount: Money, token: string): Promise<ChargeId>;
}

class Checkout {
  constructor(private readonly payments: PaymentGateway) {}
}

// main.ts
const checkout = new Checkout(new StripeGateway(config.stripeKey));
```

---

## Fail Fast, Fail Loud

### Boot: validate everything, report every problem, refuse to start

```go
func LoadConfig(env func(string) string) (Config, error) {
    var errs []error
    cfg := Config{Addr: env("ADDR"), DatabaseURL: env("DATABASE_URL")}
    if cfg.Addr == "" {
        errs = append(errs, errors.New("ADDR is required"))
    }
    if cfg.DatabaseURL == "" {
        errs = append(errs, errors.New("DATABASE_URL is required"))
    }
    timeout, err := time.ParseDuration(env("REQUEST_TIMEOUT"))
    if err != nil {
        errs = append(errs, fmt.Errorf("REQUEST_TIMEOUT: %w", err))
    }
    cfg.RequestTimeout = timeout
    return cfg, errors.Join(errs...)   // all problems at once, not one per restart
}

func main() {
    cfg, err := LoadConfig(os.Getenv)
    if err != nil {
        slog.Error("invalid configuration", "err", err)
        os.Exit(1)
    }
    db, err := postgres.Open(context.Background(), cfg.DatabaseURL)
    if err != nil {
        slog.Error("database unreachable at startup", "err", err)
        os.Exit(1)
    }
    // ...
}
```

### Runtime: never swallow, propagate to the boundary

**Before**: the failure disappears and an empty profile looks like real data:

```python
def load_profile(user_id):
    try:
        return profiles.get(user_id)
    except Exception:
        return {}
```

**After**: the error propagates, and the boundary maps it, logs it once, and counts it:

```python
def load_profile(user_id: str) -> Profile:
    return profiles.get(user_id)   # raises ProfileNotFound / StoreUnavailable

# adapters/http.py
@app.get("/profiles/{user_id}")
def get_profile(user_id: str):
    try:
        return 200, ProfileResponse.from_domain(load_profile(user_id))
    except ProfileNotFound:
        return 404, {"error": "profile not found"}
    except StoreUnavailable:
        log.error("profile store unavailable", extra={"user_id": user_id}, exc_info=True)
        DEPENDENCY_ERRORS.labels(dependency="profile_store").inc()
        return 503, {"error": "temporarily unavailable"}
```

### Optional dependency: degrade gracefully, but loudly

```python
def recommendations_for(user_id: str) -> Recommendations:
    try:
        return recommender.top(user_id, timeout=0.2)
    except (RecommenderUnavailable, TimeoutError) as err:
        log.warning("recommender unavailable, serving defaults",
                    extra={"user_id": user_id, "err": repr(err)})
        RECOMMENDER_FALLBACKS.inc()
        return Recommendations(items=DEFAULT_ITEMS, degraded=True)
```

### Batch: one bad item neither kills the batch nor vanishes

```python
def import_rows(rows: Iterable[RawRow]) -> ImportResult:
    result = ImportResult()
    for row in rows:
        try:
            store.save(parse_row(row))
            result.succeeded += 1
        except InvalidRow as err:
            dead_letter.put(row, reason=str(err))
            IMPORT_FAILURES.inc()
            result.failed += 1
    return result   # caller reports partial failure; never "success" when failed > 0
```

### Broken logic invariant: fail fast, never "heal"

**Before** — continues on a false world:

```python
def apply_debit(account: Account, amount: Money) -> None:
    if account.balance < amount:
        amount = account.balance   # silently rewrite the request
    account.balance -= amount
```

**After** — the invariant violation is visible and stops the operation:

```python
def apply_debit(account: Account, amount: Money) -> None:
    if amount <= Money.ZERO:
        raise InvalidAmount(amount)
    if account.balance < amount:
        raise InsufficientFunds(account.id, account.balance, amount)
    account.balance -= amount
```

---

## Explicit state machines

**Before** — boolean soup; illegal combinations are possible and "reconciled":

```python
class Drain:
    def __init__(self):
        self.started = self.stopping = self.drained = False

    def begin(self):
        self.started = True

    def stop(self):
        if self.drained:
            self.stopping = False   # silently no-op an illegal call
            return
        self.stopping = True
```

**After** — named states, one transition table, illegal steps fail loud:

```python
class Phase(Enum):
    IDLE = "idle"
    DRAINING = "draining"
    STOPPED = "stopped"

_ALLOWED = {
    (Phase.IDLE, "begin"): Phase.DRAINING,
    (Phase.DRAINING, "stop"): Phase.STOPPED,
}

def transition(phase: Phase, event: str) -> Phase:
    try:
        return _ALLOWED[(phase, event)]
    except KeyError:
        raise IllegalTransition(phase, event)
```

For concurrent or distributed protocols (leases, failover, multi-party workflows), write the
same machine in TLA+ (or equivalent), model-check the safety invariants, then implement the
checked transitions — don't invent the protocol only in production code.

---

## Ports and adapters: a complete replaceable component (Go)

```go
// app/ports.go — owned by the consumer
type UserRepository interface {
    Get(ctx context.Context, id UserID) (User, error)
    Save(ctx context.Context, u User) error
}

var ErrNotFound = errors.New("not found")

// adapters/postgres/users.go — translation only
type Users struct{ db *sql.DB }

func (r *Users) Get(ctx context.Context, id app.UserID) (app.User, error) {
    var row userRow
    err := r.db.QueryRowContext(ctx, `SELECT id, email FROM users WHERE id = $1`, id).
        Scan(&row.ID, &row.Email)
    if errors.Is(err, sql.ErrNoRows) {
        return app.User{}, app.ErrNotFound          // map vendor error -> domain error
    }
    if err != nil {
        return app.User{}, fmt.Errorf("get user %s: %w", id, err)
    }
    return row.toDomain(), nil                     // never leak userRow
}

// adapters/memory/users.go — fake for tests and local dev
type Users struct {
    mu sync.Mutex
    m  map[app.UserID]app.User
}

// main.go — the only place that knows concrete types
func main() {
    cfg := config.MustLoad()
    db := postgres.MustOpen(cfg.DatabaseURL)
    svc := app.NewUserService(postgres.NewUsers(db), clock.System{})
    http.ListenAndServe(cfg.Addr, httpadapter.NewRouter(svc))
}
```

Both `postgres.Users` and `memory.Users` must pass the same contract suite (see the
`software-testing` skill). Swapping Postgres for another store = one new adapter + one line in
`main`.
