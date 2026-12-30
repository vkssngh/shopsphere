# ShopSphere — Learning Roadmap

Har phase ka pattern: **requirement → architecture → concepts → plan → chhote steps mein implement → code explanation → test/debug → interview questions → aapki exercise → `PROJECT_LEARNING.md` update**.

Decisions: [ARCHITECTURE_DECISIONS.md](ARCHITECTURE_DECISIONS.md).

Development Ubuntu pe local Docker Compose se. Agla phase tabhi jab "Done when" poora ho. Frontend alag se end mein nahi, har feature ke saath banega.

## PHP/Laravel → Go: quick mental map

| Laravel / PHP | Go / ShopSphere | Fark kya hai |
|---|---|---|
| Composer | Go modules | Built-in |
| `routes/api.php` | Chi router | Explicit wiring |
| Controller | Handler | `http.HandlerFunc` |
| Service container | Constructor injection | Koi magic nahi |
| Eloquent | pgx + SQL | Query aap likhte ho |
| Exceptions | `error` return values | Har error explicitly handle |
| Request per process (FPM) | Goroutine per request | Memory shared hai, data race possible |
| Queue + scheduler | Worker process | Khud banayenge |
| `php artisan migrate` | golang-migrate | Plain SQL `up`/`down` files |
| PHPUnit | `go test` | Table-driven tests |

Sabse bada mindset change: FPM mein har request ke baad sab reset hota hai. Go server long-running hai, isliye global variables aur shared maps khatarnak ho sakte hain.

## Phases

Phases approved decisions pe bane hain: [decision index](ARCHITECTURE_DECISIONS.md#index).

| Phase | Topic | Kya seekhoge | Done when |
|---|---|---|---|
| 0 | System design ✅ approved | Architecture, trade-offs, failure scenarios | Aap design approve karo |
| 1 | Go fundamentals + skeleton | Syntax, structs, interfaces, errors, `context`, goroutines, data race aur `go test -race`, `net/http`, Chi, Compose, basic CI | Health endpoint Docker mein chale, CI green ho; ek race `-race` se pakdo aur fix karo |
| 2 | Database design | ER modelling, constraints (partial unique indexes), migrations, rollback ki limits, pgx pool, money as `BIGINT` paise | Schema reviewed; local DB pe up/down chalein; samjha sako ki kaunsa `down` data wapas nahi laata |
| 3 | Authentication | Argon2id, JWT, refresh rotation, CSRF, XSS basics, React protected routes | AD-24 tests (A1–A8) pass |
| 4 | Catalog + search | Keyset pagination, FTS, `EXPLAIN ANALYZE`, admin product CRUD; k6 ka pehla smoke test | 100k seed products pe queries measured |
| 5 | Cart | Upsert, optimistic concurrency (version), idempotency (merge ID), React state | AD-21 K1–K6 pass |
| 6 | Inventory + checkout | Transactions, lock order, isolation, idempotency, paise/GST rounding; attempt `CREATED` order ke saath save | Pehle oversell reproduce, phir fix. AD-19 (G1–G18), AD-20 (P1–P5) aur checkout wale AD-23 tests (C8, C10, C15) pass |
| 7 | Payments + order lifecycle | State machines, worker lease + retry, gateway idempotency, webhooks, outbox, reconciliation, expiry, refunds | AD-08 (E1–E17, D1–D16), AD-21 (K7–K10), AD-22 (L1–L27), AD-23 (C1–C18) aur AD-20 (P6–P9) pass; har crash point pe crash-injection test; duplicate, late, timeout cases pass; duplicate capture criteria (neeche) pass |
| 8 | Redis | Cache-aside, stampede, rate limiting with Lua | Before/after k6 numbers |
| 9 | Coupons, reviews, admin dashboard | Coupon race, aggregates, RBAC | Coupon limit concurrency mein bhi na toote |
| 10 | Testing + CI hardening | Integration tests with real Postgres/Redis, `go test -race` CI mein mandatory, linting | Race ya test fail ho to PR merge na ho |
| 11 | Observability + load testing | OpenTelemetry, p95/p99, k6 ladder, `pprof` | 100 → 500 → 1k → 5k → 10k VU report + checkout spike (oversell 0), har run ka environment record (neeche), bottlenecks documented |
| 12 | Production deployment | VPS provider choose, TLS, secrets, backups, deploy pipeline, rollback | Live deploy + restore drill |
| 13 | Kafka (advanced) | Topics, partitions, consumer groups, DLQ, idempotent consumers | Outbox → Kafka → consumer chale |

## Phase notes

### Phase 1: race condition aur `-race`
- **Kya:** do goroutines ek hi memory ko bina synchronization ke access karein aur kam se kam ek write kare = **data race**. PHP-FPM mein har request alag process hai, isliye ye problem waha roz nahi dikhti.
- **Demo:** shared counter ko kai goroutines se badhao, galat result dekho, `go test -race` chalao, phir mutex ya atomic se fix karo.
- **Limits:** `-race` sirf wahi race pakadta hai jo test run mein **actually hui**. Clean result proof nahi hai. Database race (jaise oversell) isse **nahi** pakdi jaati; woh Phase 6 ke concurrency tests se.
- Ubuntu pe `-race` ko cgo aur C compiler chahiye (`build-essential`). Tests slow aur memory-heavy ho jaate hain.

### Phase 2: rollback ka matlab
- **Schema rollback** (`down` migration) sirf structure badalta hai. **Data recovery** alag problem hai.
- Example: `up` ek column drop kare, to `down` column wapas bana dega, par **data nahi**. `up` ke baad naye column mein aaya data `down` se ud jaata hai.
- Production mein aam tareeka: backward compatible changes (expand → deploy → contract) aur galti pe **forward fix** (nayi migration).
- Data wapas chahiye to backup/point-in-time restore. Restore ke baad ke naye orders aur payments ka hisaab alag se milana padta hai. Restore drill Phase 12 mein.

### Phase 7: duplicate capture criteria
1. **Normal operation** (retries, timeouts, duplicate webhooks bhi): duplicate captures = **0**.
2. **Unexpected duplicate** (fake gateway se inject): system detect kare aur refund **automatically initiate** kare.
3. Refund `PENDING` bahut der rahe ya `FAILED` ho: **alert** aur reconciliation. Refund initiate hona success nahi; `SUCCEEDED` tak track hota hai.

### Phase 11: load test environment record
Bina iske 10,000 VU ka number meaningful nahi. Har run ke saath:

| Record | Kya likhna hai |
|---|---|
| Load generator | CPU, RAM, OS, k6 version; alag machine hai ya nahi; uska CPU/network saturate hua? |
| Application server | CPU, RAM, disk type, container limits, replicas |
| Database | Max connections, pool size per instance, peak used connections |
| Test | Commit SHA, k6 script, VUs, think time, duration, seed data size, rate limit settings |
| Result | RPS, p95 aur p99 latency, error rate, app/DB CPU aur memory |

Generator khud saturate ho gaya to run **invalid** hai. Gateway fake hai, isliye result real payment latency nahi batata.

## Phase 1 se pehle tools
Go, Docker + Compose, Git/GitHub account, Node.js (LTS), aur `psql` ya koi DB client. k6 Phase 4 tak (chhote smoke tests). Phase 1 ka CI sirf test aur build karega; deploy Phase 12 mein.

## Har phase ke baad self-check
1. Ye problem kya thi?
2. Maine ye solution kyun chuna?
3. Doosra option kab behtar hota?
4. Production mein ye kaise toot sakta hai?

Agar in chaaron ka jawab apne words mein de sako, to topic complete.

## Revision history
| Rev | Change |
|---|---|
| 1 | Initial phases |
| 2 | Finalized decisions, k6 ladder, payment recovery |
| 3–4 | Har phase mein decision test IDs |
| 5 | Naye test IDs; proposed status note |
| 6 | Race detector, rollback limits, duplicate capture criteria, load test environment |
| 7 | Cart, gateway, attempt aur lock tests phases mein baante |
