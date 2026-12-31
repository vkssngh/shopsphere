# ShopSphere — Architecture Decisions

_Last updated: 2026-12-30_

Yahan **kya** decide hua aur **kyun**. Diagrams, alternatives ke pros/cons aur production notes [SYSTEM_DESIGN.md](SYSTEM_DESIGN.md) ke linked sections mein hain.

**Status:**
- **Finalized:** aapne confirm kiya hai.
- **Given:** aapke original brief ka technology choice.
- **Proposed:** meri recommendation, approval baaki.

**Approval:** 2026-12-30 ko AD-01 se AD-26 tak, values aur limits ke saath (AD-20 ka blocking rule shaamil), approve hue. Neeche "proposed" likhi koi value ab approved hai. ID type Phase 2 mein decide hua: AD-27.

AD-08, 19, 20, 22, 24 ki poori specification (implementation, failures, constraints, tests): [Detailed specifications](#detailed-specifications-final-review-revision-3).

## Index

| ID | Decision | Status | Design section |
|---|---|---|---|
| AD-01 | Modular monolith, separate API and worker | **Finalized** | 3 |
| AD-02 | REST + JSON, `/api/v1` | **Finalized** | 4 |
| AD-03 | pgx with hand-written SQL, no ORM | **Finalized** | 4 |
| AD-04 | PostgreSQL as source of truth | Given | 11 |
| AD-05 | JWT + rotating refresh tokens + Argon2id | **Finalized** | 5 |
| AD-06 | Postgres FTS + pg_trgm, keyset pagination | **Finalized** | 6 |
| AD-07 | Guest cart allowed, merged after login | **Finalized** | 7 |
| AD-08 | Stock reservation, 15 min configurable | **Finalized** | 10 |
| AD-09 | Idempotency keys for checkout | **Finalized** | 8 |
| AD-10 | Fake gateway, signed webhooks, reconciliation | **Finalized** | 9 |
| AD-11 | Redis cache-aside | **Finalized** | 12 |
| AD-12 | Redis token bucket rate limiting | **Finalized** | 14 |
| AD-13 | Transactional outbox now, Kafka later | **Finalized** | 15 |
| AD-14 | Local Docker Compose on Ubuntu; VPS later; GitHub Actions | **Finalized** | 16 |
| AD-15 | INR, integer paise | **Finalized** | 11 |
| AD-16 | Login mandatory for checkout | **Finalized** | 7, 8 |
| AD-17 | k6 load ladder 100 → 10,000 VUs + checkout spike tests | **Finalized** | 13 |
| AD-18 | Durable payment initiation with worker retry | **Finalized** | 9 |
| AD-19 | Configurable GST rates, inclusive prices, per-line rounding | **Finalized** | 11 |
| AD-20 | One `PENDING_PAYMENT` order per user | **Finalized** | 8 |
| AD-21 | Cart merge (`merge_id` + version), `max` quantity, line-based reduce | **Finalized** | 7 |
| AD-22 | Late payment: atomic re-claim or refund; webhook and refund states | **Finalized** | 10 |
| AD-23 | Transaction boundaries and lock order | **Finalized** | 8 |
| AD-24 | Refresh rotation with family lock, grace, CSRF layers | **Finalized** | 5 |
| AD-25 | Cart storage: guest in `localStorage`, user cart in PostgreSQL | **Finalized** | 7 |
| AD-26 | Caddy reverse proxy; production on a single VM with Compose | **Finalized** | 2, 16 |
| AD-27 | UUIDv7 primary keys | **Finalized** | 11 |
| AD-28 | Cheapest price copied onto products, kept by a trigger | Implemented, aapka review baaki | 6 |
| AD-29 | Manual stock change needs an `Idempotency-Key`; actor recorded | Implemented, aapka review baaki | 6 |

## Finalized decisions

### AD-05: JWT + rotating refresh tokens + Argon2id
**Why:** access token DB lookup ke bina verify hota hai; refresh token se revoke control rehta hai; Argon2id password cracking mehenga banata hai.
**Accepted trade-off:** revoke hone pe bhi access token 15 min tak valid. Server session simpler hota.

### AD-07 and AD-16: guest cart, login for checkout
**Why:** guest ko browse/cart mein friction nahi; checkout mein har order ka owner, address aur history clear; abuse control aasaan.
**Trade-off:** kuch users login wall pe chhod dete hain.

### AD-08 (duration): 15-minute reservation
**Why:** payment ke liye kaafi time, aur stock zyada der block nahi. Config value hai; `expires_at` har reservation pe store hoga.

### AD-14: local Docker Compose first
**Why:** pehle app seekhna aur banana; VPS ka cost aur choice Phase 12 mein.
**Effect:** CI abhi test + build; deploy pipeline baad mein.

### AD-15: INR in integer paise
**Why:** exact arithmetic. Float kabhi nahi.

### AD-17: gradual load testing
**Why:** har step pe bottleneck alag dikhta hai; seedha 10k se kuch seekhne ko nahi milta. Spike test correctness check karta hai (oversell, duplicate), sirf speed nahi.

### AD-27: UUIDv7 primary keys
**Why:** URL mein guess karna mushkil, order count bahar nahi dikhta, time-ordered isliye B-tree inserts achhe; Postgres 18 mein built-in.
**Trade-off:** `BIGINT` (8 bytes) se bada (16 bytes), debug mein lamba, aur ID se creation time leak hota hai. Ownership check phir bhi zaroori.

### AD-28: `products.min_price_paise` (denormalized)
**Why:** price se sort har request pe saare SKUs se compute karne mein 4.6 s laga (100k products); column + index se milliseconds.
**Kaise:** `skus` pe row trigger; pehle product row `FOR NO KEY UPDATE` lock, phir minimum dobara compute, warna do parallel SKU changes purana minimum save kar sakte hain. Checkout price SKU se hi padhta hai, is column se nahi.
**Trade-off:** data do jagah; SKU writes thode slow; lock order `skus → products` (sirf admin price changes).

### AD-29: Admin stock change idempotent
**Why:** delta (`+50`) wali request retry ho to stock do baar badhta. `stock_movements.request_id` UNIQUE se ek key ek hi baar lagti hai; `actor_id` batata hai kisne badla.
**Kaise:** ek transaction: inventory row `FOR UPDATE`, phir key check, phir update + movement.
**Trade-off:** client ko har nayi change ke liye nayi UUID banani padti hai. Key stock movement ke saath hamesha rehti hai.

## Decisions from design review

### AD-18: durable payment initiation
**Problem:** order commit hone ke baad, gateway call se pehle crash → order latka.
**Decision:** checkout transaction mein `CREATED` payment attempt; inline try + worker retry with lease; gateway idempotency key = attempt ID; `UNKNOWN` state aur reconciliation. Naya attempt tabhi jab pichle sab attempts **confirmed closed** hon.
**Alternatives rejected:** sirf inline call (recovery nahi), commit se pehle call (orphan sessions), sirf worker (slow UX), Temporal (heavy).

### AD-21: cart concurrency — Finalized

**Pichhle revision ki galti:** maine `max` ko "idempotent, retry-safe" kaha tha. Woh tabhi sach hai jab beech mein kuch na badle. Merge `{A:2}` success, response kho gaya, user ne A hata diya, retry aaya → A wapas aa gaya.

#### Recommended implementation
1. **Cart version:** har cart change (user, merge, payment reduction) `version` badhata hai. Har mutation `expected_version` bhejta hai; cart lock ke baad match na ho → `409` + current cart. Stale ya retried request naye changes overwrite nahi karti.
2. **Merge operation ID:** client guest cart se `pending_merge {merge_id, items, user_id}` freeze karke `localStorage` mein rakhta hai; retry mein bilkul wahi payload. Server usi transaction mein `(user_id, merge_id)` save karta hai. Dobara aaye → kuch apply nahi, current cart lautao. Same ID, alag items → `422`.
3. Order of checks: cart lock → **pehle `merge_id`** (already applied to success, version chahe jo ho) → phir version.
4. Version mismatch pe client current cart padhkar same `merge_id` se retry kare. Pending merge 10 minute se purana ho to chupchaap apply nahi, user se poochho; 7 din baad discard. Server merge records 90 din rakhe.
5. Pending merge doosre user ke login pe apply **nahi** hota (discard).
6. Rule `max(server, guest)`; limits paar hon to server lines pehle, phir guest lines request order mein, aur bataya jaaye kya chhoota.

`merge_id` ke saath quantities jodna bhi retry-safe ho sakta hai; `max` isliye rakha hai ki same item dono jagah ho to aksar user ka matlab wahi item hota hai.

#### Payment ke baad quantity reduction
Har cart line ka `line_id` (remove karke dobara add kiya to naya ID). Order item checkout pe `cart_line_id` aur ordered quantity snapshot karta hai. Order `PAID` hone wali transaction mein, ek hi baar:

| Pending ke dauran user ne | `PAID` pe |
|---|---|
| Kuch nahi (2) | Line delete |
| Badhaya (2 → 5) | 3 bache |
| Ghataya (2 → 1) | Line delete (0 se neeche nahi) |
| Hataya | Kuch nahi |
| Hataya aur dobara add kiya | Naya `line_id`: **chhedna nahi** |
| Doosre items add kiye | Chhedna nahi |

Reduction `version` badhata hai. `SURPLUS`/refund captures cart nahi badalte.

**Trade-off:** user "set 3" kare jab 2 pehle se order mein hain, to `PAID` ke baad 1 bachega. UI pending order ke items saaf dikhaye.

#### Failure scenarios

| Failure | Behaviour |
|---|---|
| Merge response lost, baad mein edits | Retry kuch nahi badalta |
| Delayed purana update request | `409` (version) |
| Update success, response lost | Retry `409`; client current cart mein change dekh leta hai |
| Do tabs ek saath edit | Ek success, doosra `409` phir refresh |

#### Constraints aur transactions
`UNIQUE (user_id)` cart; `UNIQUE (user_id, merge_id)`; `UNIQUE (cart_id, sku_id)`; `CHECK (quantity >= 1)`; `version` check aur badlaav cart row lock ke andar.

#### Test cases

| ID | Scenario | Expected |
|---|---|---|
| K1 | Same merge do baar, sequential aur parallel | Ek baar apply |
| K2 | Merge, item remove, merge retry | Item wapas nahi aata |
| K3 | Same `merge_id`, alag items | `422` |
| K4 | Stale `expected_version` update | `409`, cart unchanged |
| K5 | User A ka pending merge, B login | Apply nahi |
| K6 | Merge limits se zyada | Deterministic drop aur notice |
| K7 | Pending order, quantity badhai, phir `PAID` | Sirf ordered quantity ghati |
| K8 | Line remove + re-add, phir `PAID` | Nayi line waisi hi |
| K9 | Same success webhook do baar | Reduction ek baar |
| K10 | Cart update aur `PAID` parallel | Koi update lost nahi |

## Detailed specifications (final review, revision 3)

Neeche ke sab decisions (AD-08, 19, 20, 22, 23, 24) **Finalized** hain (2026-12-30).

**Kuch terms pehle:**
- **Row lock (`SELECT ... FOR NO KEY UPDATE`):** transaction khatam hone tak us row ko doosra badal nahi sakta. Laravel ka `lockForUpdate()` isse thoda strong `FOR UPDATE` use karta hai (farak AD-23 mein).
- **Conditional update:** `UPDATE ... WHERE <condition>`; 0 rows = condition fail. Check aur change ek saath.
- **Partial unique index:** uniqueness sirf un rows pe jo ek `WHERE` condition match karti hain.
- **Savepoint:** transaction ke andar checkpoint; sirf uske baad ka kaam undo ho sakta hai, poora transaction nahi.

**Global lock order:** `idempotency key → cart → order → attempt → capture/refund → coupon → inventory (SKU ID sorted)`. Poora audit, retry rules aur concurrency tests: [AD-23](#ad-23-transaction-boundaries-aur-lock-order-audit--finalized).

---

### AD-08: Inventory reservation aur expiry — Finalized

#### Recommended implementation

**Timeline (configurable):**

| Time | Kya hota hai |
|---|---|
| T+0 | Stock reserve, `expires_at = T+15m` DB clock se |
| T+13m | Iske baad naya payment session create nahi (2 min se kam bacha) |
| T+14m | Gateway session ka apna `expires_at` |
| T+15m | Expiry sweeper order uthata hai |
| T+25m | **Hard limit:** gateway unclear ho tab bhi stock release |

**Expiry sequence:**

```mermaid
sequenceDiagram
    participant W as Expiry Worker
    participant DB as PostgreSQL
    participant G as Payment Gateway

    W->>DB: pick due PENDING_PAYMENT orders, SKIP LOCKED, set lease, commit
    alt no attempt was ever claimed
        W->>DB: T5 lock order, cancel CREATED attempt, expire, release
    else a gateway call may have happened
        W->>G: expire session by attempt ID
        alt closed and unpaid
            W->>DB: T5 lock order, recheck, expire, release
        else paid
            W->>DB: T4 apply success, consume reservation
        else processing, timeout or error
            W->>DB: keep order, schedule retry with backoff
            Note over W,DB: at hard limit T5 releases stock,<br/>attempt stays non-terminal
        end
    end
```

Steps:
1. **Claim:** due orders `FOR NO KEY UPDATE SKIP LOCKED` se, ek short lease ke saath. Commit.
2. **Verify (transaction ke bahar):** gateway `expire(attempt ID)`. Jawab: `CLOSED_UNPAID`, `PAID`, `PROCESSING` ya error.
3. **Apply (T5):** order lock karke **dobara check**: status abhi bhi `PENDING_PAYMENT` hai? Koi attempt `SUCCEEDED` to nahi ho gaya? Phir reservations `ACTIVE → EXPIRED` (jo rows badli sirf unka `reserved` ghatao), coupon release, order `EXPIRED`.
4. **Reconciliation:** hard limit pe release hone ke baad bhi non-terminal (`UNKNOWN`/`PROCESSING`/`CLOSING`) attempt **band nahi hota**. Status/expire check backoff ke saath chalta hai; 24 ghante baad bhi unclear → `NEEDS_ATTENTION`.

**`UNKNOWN` ke safe rules:**
- `UNKNOWN` ka matlab na success, na failure.
- Naya attempt (nayi key) nahi.
- Same key se `create` retry **sirf** jab order `PENDING_PAYMENT` ho aur 2 minute se zyada bache hon. Warna sirf status/expire.
- Claim transaction (T2) pehle order lock karke yahi condition check karta hai.
- Stock consume/release ka faisla **reservation status** se, ghadi se nahi. Success 15:30 pe aaye par order abhi `PENDING_PAYMENT` aur reservation `ACTIVE` ho, to stock abhi hamare paas hai: normal consume.

#### Atomic gateway contract

Gateway har `reference` (= attempt ID) ka **ek** record rakhta hai, `UNIQUE (reference)`. `create`, `pay`, `settle`, `expire` aur `status`, paanchon **usi record pe row lock** lete hain, isliye ek reference pe ek waqt mein ek hi chalta hai. Record na ho to `create`/`expire` pehle "insert if absent" karke lock lete hain.

Har operation lock ke andar, isi order mein: (1) record lock, (2) gateway clock padho (`clock_timestamp()`, transaction start wala `now()` nahi), (3) **lazy close:** state `OPEN` aur `now >= not_after` to `CLOSED`, (4) apna kaam, (5) commit, phir jawab.

**Gateway states:** `OPEN`, `PROCESSING`, `PAID`, `DECLINED`, `CLOSED`.

| State | `create` (same data) | `pay` | `settle(result)` | `expire` |
|---|---|---|---|---|
| record nahi | `now < not_after`: `OPEN`; warna `CLOSED` | reject (session hi nahi) | reject | tombstone `CLOSED`, answer `CLOSED_UNPAID` |
| `OPEN` | `OPEN` | `PROCESSING` | reject | `CLOSED`, `CLOSED_UNPAID` |
| `PROCESSING` | `PROCESSING` | reject (second pay nahi) | success: `PAID` + ek capture; fail: `DECLINED` | `PROCESSING`, koi badlaav nahi |
| `PAID` | `PAID` | reject | wahi result, koi naya capture nahi | `PAID` + `capture_id`, **koi badlaav nahi** |
| `DECLINED` | `DECLINED` | reject | ignore | `CLOSED`, `CLOSED_UNPAID` |
| `CLOSED` | `CLOSED` | reject | ignore | `CLOSED_UNPAID` |

Alag amount/currency/`not_after` wala `create` → `CONFLICT` (record `CLOSED` ho to `CLOSED`).

**Invariants:**
- `PAID` aur `PROCESSING` se `expire` kabhi `CLOSED_UNPAID` nahi deta.
- `CLOSED_UNPAID` jawab ka matlab: is reference pe capture **na hua hai, na kabhi hoga**.
- `not_after` `pay` shuru karne ki deadline hai, complete hone ki nahi. `not_after` se pehle shuru hua payment baad mein `PAID` ho sakta hai.

**Asynchronous payment:**
- Gateway `status` jawab: `OPEN`, `PROCESSING`, `PAID`, `DECLINED`, `CLOSED`, ya `NOT_FOUND` (final nahi). `UNKNOWN` gateway ki state **nahi**; woh hamari taraf ki "jawab nahi mila" state hai.
- Hum `PROCESSING` sunein to attempt `PROCESSING`: non-terminal, naya attempt blocked. `expire` baar baar karne se kuch nahi badalta; webhook ya status ka wait.
- Fake gateway `settle` test hook se chalta hai aur normal mode mein bounded time mein. Real gateway ka `PROCESSING` kitna lamba chalega, hum control nahi karte.
- Hard limit pe stock release ho jaata hai, attempt `PROCESSING`/`UNKNOWN` hi rehta hai; baad ka success re-claim ya refund.

**Closure confirmation:** attempt ko `FAILED` ya `EXPIRED` **sirf** `expire` se `CLOSED_UNPAID` milne par mark karte hain. Decline webhook, create rejection ya "closed" jawab pehle attempt ko `CLOSING` mein daalta hai; `expire` confirm kare tab terminal. Is tarah tombstone ban chuka hota hai aur delayed `create` bhi payable session nahi bana sakta.

**Hamari side:** T3 order dobara check karta hai; order live nahi to user ko URL nahi dete, attempt `CLOSING`. Cancel ya expire ho chuke order ke non-terminal attempts pe reconciliation `expire` chalata rehta hai jab tak confirm na ho.

**Payability do jagah check hoti hai:** `create` aur `pay` dono pe. Maan lo `create` ne `not_after` se thik pehle check pass kiya aur commit thoda baad hua: record `OPEN` dikh sakta hai, par `pay` use reject karega. Isliye "payable nahi" ki guarantee `pay` ke check se aati hai.

**Tombstone persistence:**
- Tombstone response bhejne se **pehle** commit hota hai.
- Fake gateway tombstones kabhi delete nahi karta.
- `create` ka `not_after` check tombstone pe depend nahi karta. Par agar gateway apna data kho de aur delayed `create` `not_after` se **pehle** aaye, to payable session ban sakta hai. Ye limitation hai; late payment rules (AD-22) inventory bachate hain.

**Gateway unavailable ho to:**

| Kab | Hamara behaviour |
|---|---|
| Checkout ke waqt | Order banta hai, attempt `UNKNOWN`, URL nahi; worker backoff se retry |
| Expiry ke waqt | Stock held; hard limit pe release; attempt `UNKNOWN` |
| User cancel ke waqt | Order turant `CANCELLED`; `expire` confirm hone tak retry |
| 24 ghante baad bhi | `NEEDS_ATTENTION` + alert |

Connection refused aur timeout dono ko `UNKNOWN` maante hain. `FAILED` sirf `expire` se closure confirm hone ke baad.

**Fake gateway storage:** apna alag schema usi local Postgres container mein, taaki restart ke baad tombstones bachein. Shop app us schema ko kabhi nahi padhta. Koi naya infrastructure nahi.

#### Real gateway limitation
Ho sakta hai real gateway `not_after`, reference se `expire`, ya tombstone support **na** kare, ya minimum session lifetime hamare 15 minute se lambi rakhe. Tab:
- Guarantee 1 aur 2 **nahi** milti; late payment possible hai.
- Inventory phir bhi safe hai, kyunki late success atomic re-claim ya refund se guzarta hai (AD-22). Nuksaan user experience ka hai (zyada refunds).
- `create` retry se pehle status lookup karna padega, aur duplicate session ka chance poori tarah band nahi hota.
- Provider choose karte waqt ye verify karna **adoption ki shart** hai; na mile to hold duration aur design dobara review.

#### Deterministic concurrency tests

"1000 baar chala ke dekho" kabhi bug pakadta hai, kabhi nahi. Isliye fake gateway mein **test hooks** honge: ek controllable clock aur named pause points (`before_lock`, `after_lock_before_commit`). Test khud tay karta hai ki kaun pehle chalega, bina `sleep` ke.

| ID | Steps | Expected |
|---|---|---|
| D1 | `create` ko lock ke saath pause → `expire` bhejo → `create` resume | `expire` tab tak blocked; ant mein `CLOSED` |
| D2 | `expire` ko lock ke saath pause → `create` bhejo → resume | `create` ko `CLOSED` |
| D3 | `create` ko lock se pehle pause → `expire` poora → resume | `CLOSED` |
| D4 | `create` lock wait mein; clock `not_after` ke aage | `CLOSED` |
| D5 | `pay` aur `expire`, dono order mein | Ek hi jeete; `PAID`/`PROCESSING` aur `CLOSED_UNPAID` saath nahi |
| D6 | `create` commit ke baad, response se pehle process band → retry | Wahi session, ek record |
| D7 | `expire` ke baad gateway restart → delayed `create` | `CLOSED` |
| D8 | Gateway down: initiation, expiry, cancel teeno | Upar wali "unavailable" table |
| D9 | `pay` lock ke saath pause → `expire` → resume | `expire` blocked, phir `PROCESSING` |
| D10 | `expire` lock ke saath pause → `pay` → resume | `pay` reject, `CLOSED` |
| D11 | `pay` `not_after` se pehle; clock aage; `settle` success | `PAID`, ek capture |
| D12 | `pay` lock wait mein; clock `not_after` ke aage | Reject (lazy close) |
| D13 | `settle` aur `expire`, dono order | `expire` ko `PROCESSING` ya `PAID`; `CLOSED_UNPAID` kabhi nahi |
| D14 | `PAID` pe `expire` 10 baar | State `PAID` hi |
| D15 | `create` commit se pehle pause → `pay` | Session dikhta nahi ya `pay` wait kare; bina commit session pe capture nahi |
| D16 | `settle` do baar | Ek capture |

#### Failure scenarios

| Failure | Behaviour |
|---|---|
| Sweeper claim ke baad crash | Lease expire, doosra worker uthata hai |
| Gateway down | Retry; hard limit pe stock release; attempt `UNKNOWN` |
| Expire call aur user payment ek saath | Gateway jo jawab de (`PAID`/`CLOSED_UNPAID`) wahi truth |
| Gateway call ke dauran webhook aa gaya | T5 recheck order ko `PAID` dekhta hai, kuch release nahi |
| Do sweepers same order pe | Order lock + conditional reservation update: release ek hi baar |
| Sab workers band | Stock atka rehta hai; heartbeat alert |

#### Constraints aur transactions
- `inventory`: `CHECK (reserved >= 0 AND reserved <= on_hand)`.
- `reservations`: `UNIQUE (order_id, sku_id)`, status `CHECK` (`ACTIVE, CONSUMED, RELEASED, EXPIRED`).
- `stock_movements`: `UNIQUE (order_id, sku_id, type)`, taaki ek order ka stock do baar consume na ho.
- `payment_attempts`: non-terminal set = `CREATED, INITIATING, UNKNOWN, AWAITING_PAYMENT, PROCESSING, CLOSING`. Partial unique `(order_id)` **aur** `(user_id)` is set pe (AD-20).
- Isolation `READ COMMITTED` + explicit row locks + conditional updates. Network call transaction ke bahar.

#### Test cases

| ID | Scenario | Expected |
|---|---|---|
| E1 | Stock 1, 50 parallel checkouts | 1 success, 49 `409`, `reserved = 1` |
| E2 | Do SKUs ulte order mein, parallel | Deadlock nahi |
| E3 | Expiry, gateway `CLOSED_UNPAID` | Order `EXPIRED`, `reserved` wapas, coupon released |
| E4 | Expiry, gateway `PAID` | Order `PAID`, stock consumed |
| E5 | Gateway timeout, T+20m | Stock abhi held |
| E6 | Gateway timeout, T+25m | Stock released, attempt `UNKNOWN` |
| E7 | Do sweepers ek saath | Release exactly once |
| E8 | Expired order ka `UNKNOWN` attempt | Koi `create` call nahi |
| E9 | `expire` pehle, delayed `create` baad mein | `CLOSED`, koi payable session nahi |
| E10 | `create` `not_after` ke baad pahunchi, `expire` kabhi nahi | `CLOSED` |
| E11 | `create` `not_after` se pehle shuru, lock wait mein time nikal gaya | `CLOSED` |
| E12 | `create` aur `expire` parallel, 1000 runs | Har baar ant mein `CLOSED`, ek hi record |
| E13 | `not_after` ke baad `pay` | Reject |
| E14 | Gateway down, phir restart | Attempts retry, tombstones bache, koi duplicate session nahi |
| E15 | Gateway 25 min se zyada down | Stock release, attempt `UNKNOWN`, baad mein reconcile |
| E16 | Session ban gaya, response drop (timeout) | Retry ko wahi session |
| E17 | `pay` aur `expire` parallel | Ya `CLOSED_UNPAID` aur pay reject, ya `PROCESSING`/`PAID`; dono kabhi nahi |

---

### AD-19: GST, inclusive pricing aur rounding — Finalized

> **Ye production GST compliance nahi hai.** Ye seekhne ke liye simplified model hai. HSN classification, CGST/SGST/IGST split, shipping/discount ka legal treatment, invoice numbering, credit notes aur return filing **covered nahi** hain. Real business se pehle qualified accountant se verify karna zaroori hai.

#### Recommended implementation
- **Configurable rates:** `tax class` (naam) → rates with `effective_from`/`effective_to`. Product ek tax class se juda. Code mein koi rate hardcode nahi; admin badalta hai.
- Rate basis points mein (`1800` = 18%). Catalog price GST-inclusive.
- Order time pe rate aur computed amounts **order item pe snapshot**. Baad mein rate badle to purane order waise hi.
- Calculation **sirf server pe**, ek hi Go function (preview aur checkout dono), integer math:

```text
net     = price × qty − discount_share
tax     = floor((net × rate + floor((10000 + rate) / 2)) / (10000 + rate))   // half-up
taxable = net − tax
```

**Formula kyun?** Inclusive price = `taxable × (1 + rate)`. To `tax = net × rate / (100% + rate)`. ₹118 @ 18% ka tax ₹18 hai, ₹118 ka 18% (₹21.24) nahi.

#### Examples (rates illustrative)

| Case | Net (paise) | Rate | Tax | Taxable |
|---|---|---|---|---|
| Exact | 11800 | 18% | 1800 | 10000 |
| Round up | 29997 (3 × ₹99.99) | 18% | 4576 (4575.81) | 25421 |
| Half-up | 16 | 28% | 4 (3.5) | 12 |
| Zero rated | 49900 | 0% | 0 | 49900 |

**Rounding level matter karta hai:** 3 × ₹99.99 ko **line** pe calculate karo to tax `4576`; **per unit** (`1525`) karke ×3 karo to `4575`. Hum line level fix karte hain.

**Discount remainder:** ₹10 (1000 paise) discount, lines `33333, 33333, 33334`: floor shares `333, 333, 333`, 1 paisa bacha → sabse bade remainder wali teesri line ko → `333, 333, 334`. Remainder barabar ho to pehli line ko.

#### Failure scenarios

| Failure | Behaviour |
|---|---|
| Product ki tax class/rate nahi mili | Checkout fail, `0%` assume **nahi** |
| Do rates ki dates overlap | DB reject |
| Cart dekhne aur checkout ke beech rate badla | Inclusive total same, sirf andar ka split badalta hai; checkout time wala rate snapshot |
| Float kahin use hua | Lint/review rule; tests exact integers compare karte hain |

#### Constraints aur transactions
- `CHECK (rate_bps BETWEEN 0 AND 10000)`.
- Ek tax class ke rate periods overlap na hon (PostgreSQL exclusion constraint).
- Order item: `CHECK (net = gross − discount)`, `CHECK (net = taxable + tax)`, sab `>= 0`.
- Order total = lines ka sum: cross-row hai, `CHECK` se nahi hota; T1 mein app ensure karegi, aur ek invariant job verify karega.
- Rate lookup aur snapshot T1 ke andar.

#### Limits aur int64 overflow protection

Go mein `int64` overflow **chupchaap** wrap ho jaata hai; koi exception nahi. Isliye pehle limits, phir calculation.

| Limit | Default (config) | Hard ceiling (code aur DB) |
|---|---|---|
| Unit price | 1 paise se ₹10,00,000 (`100000000`) | `1000000000` |
| Quantity per line | 10 | 1000 |
| Lines per order | 50 | 100 |
| Line amount (`price × qty`) | ₹50,00,000 (`500000000`) | ₹1 crore (`1000000000`) |
| Order subtotal (discount se pehle) | ₹50,00,000 (`500000000`) | ₹1 crore (`1000000000`) |
| Order total (`subtotal − discount`) | min 100, max = subtotal limit | ₹1 crore (`1000000000`) |

Config ceiling se upar ho to app start hi na ho. Subtotal ceiling se total bhi bounded hai.

**Proof (worst case, `int64` max ≈ 9.22 × 10¹⁸):**

| Calculation | Max value |
|---|---|
| `price × qty` | 10⁹ × 10³ = 10¹² |
| Subtotal sum (cap check se pehle) | 100 × 10¹² = 10¹⁴ |
| Percentage discount `subtotal × bps` | 10⁹ × 10⁴ = 10¹³ |
| Discount apportion `discount × line_gross` | 10⁹ × 10⁹ = 10¹⁸ |
| Tax `net × rate` | 10⁹ × 10⁴ = 10¹³ |

Apportion sabse tight hai: subtotal ceiling lagbhag `3 × 10⁹` se upar karte hi overflow possible ho jaata. Isliye ceiling badalne se pehle ye table dobara check karo.

**Checked arithmetic ki definition** (money values kabhi negative nahi; ye pseudocode hai):

```text
checkedAdd(a, b):  error if a < 0 or b < 0 or a > MaxInt64 - b;  else a + b
checkedMul(a, b):  error if a < 0 or b < 0
                   0 if a == 0 or b == 0
                   error if a > MaxInt64 / b;  else a * b
```

Check operation se **pehle** hota hai; baad mein "result negative hai kya" dekhna bharosemand nahi. Tax ka `net × rate` aur `+ half` bhi inhi se.

**Reject, clamp nahi:** range se bahar input ko chupchaap limit tak kaatna mana hai. Galat format/type → `400`; valid number par business limit paar → `422`. Cart add, merge aur checkout teeno pe check. Money kahin `float` ya 32-bit `int` mein convert nahi hota. Admin ka "499.999" (2 se zyada decimals) reject.

Order of checks: input range → multiply → sum → **subtotal cap** → discount → tax. Saath mein ek `checkedMul`/`checkedAdd` helper jo overflow pe error de (defense in depth). Frontend mein ye values JavaScript ke safe integer range ke bahut andar hain.

DB: `CHECK` price aur quantity ranges, `gross = unit_price × quantity`, order subtotal ceiling.

#### Effective-dated rates aur `btree_gist`
**Required hai? Haan, is design mein:** ek hi GiST exclusion constraint mein `tax_class_id` ki equality aur date range ka overlap saath check karna hai. Sirf range overlap hota to extension ki zaroorat nahi hoti. Illustration (migration nahi):

```sql
CREATE EXTENSION IF NOT EXISTS btree_gist;

EXCLUDE USING gist (
  tax_class_id WITH =,
  tstzrange(effective_from, effective_to) WITH &&
)
```

- GiST index range overlap (`&&`) khud samajhta hai, par normal column ki equality (`=`) ke liye `btree_gist` extension chahiye.
- Range half-open `[from, to)`: ek rate ka `to` agle ka `from` ho sakta hai. `effective_to` `NULL` = abhi tak chalu.
- PostgreSQL 13+ mein ye trusted extension hai (database pe `CREATE` privilege wala user install kar sakta hai). Managed database choose karo to availability verify karo.

**Extension na mil sake to alternative:** sirf `effective_from` store karo, `UNIQUE (tax_class_id, effective_from)`, aur rate = sabse naya `effective_from <= now`. Overlap ban hi nahi sakta; trade-off: "is period mein koi rate nahi" express nahi hota.

#### Test cases

| ID | Scenario | Expected |
|---|---|---|
| G1 | Upar ke table wale amounts | Exact same tax |
| G2 | Discount remainder example | `333, 333, 334`; sum 1000 |
| G3 | Random carts (property test) | `taxable + tax = net`, discount shares ka sum = discount |
| G4 | Rate change ke baad purana order padho | Purana rate aur tax |
| G5 | Missing rate | Checkout error, order nahi |
| G6 | Coupon total se bada | Payable minimum 100 paise |
| G7 | Price `0`, negative, max, max+1 | Sirf valid range accept |
| G8 | Quantity `0`, limit, limit+1 | Sirf `1..limit` |
| G9 | Subtotal exactly cap, cap+1 paise | Accept, reject |
| G10 | Hard ceilings pe sab max | Result `math/big` wale oracle ke barabar |
| G11 | `checkedMul(MaxInt64, 2)` | Error, wrap nahi |
| G12 | JSON mein `1.5` ya bahut bada number | `400` |
| G13 | Fuzz (Go built-in): random price, qty, rate, discount | Koi panic/negative nahi; `taxable + tax = net`; shares ka sum = discount; har share `<=` line gross |
| G14 | Overlapping rate periods, adjacent periods | Reject, accept |
| G15 | Line amount cap, cap+1 (price aur qty alag alag valid) | Accept, `422` |
| G16 | `checkedAdd(MaxInt64, 1)`, `checkedAdd(MaxInt64, 0)` | Error, `MaxInt64` |
| G17 | Config limit hard ceiling se upar | App start nahi |
| G18 | Admin price "499.999", "-1", "1e9" | Reject |

---

### AD-20: Ek user, ek pending order aur ek live payment — Finalized

**Do guarantees:** (a) ek user ka ek `PENDING_PAYMENT` order, (b) ek user ka ek **non-terminal payment attempt** (partial unique `(user_id)` on `payment_attempts`). (b) ki wajah se cancel/expire ke baad bhi naya payment tab tak shuru nahi hota jab tak purana confirmed closed na ho.

- T1 attempt insert order insert ke **turant baad**, coupon/inventory se **pehle**. Violation → rollback, `409 PAYMENT_CLOSING`.
- **Trade-off (bada):** gateway unclear/down ho ya `PROCESSING` latka ho to user naya checkout nahi kar sakta. UI reason dikhaye; lamba chale to `NEEDS_ATTENTION` aur support. Manual closure sirf gateway ke evidence pe.
- **Alternative:** sirf per-order rule. User turant naya order kar sakta hai, par dono charge ho sakte hain aur purana refund karna padta hai.

#### Recommended implementation
Guarantee database deta hai, application check nahi (illustration, migration nahi):

```sql
CREATE UNIQUE INDEX one_pending_order_per_user
ON orders (user_id) WHERE status = 'PENDING_PAYMENT';
```

T1 ka order:
1. Idempotency key insert (`ON CONFLICT DO NOTHING`). Conflict → purana order lautao.
2. Cart row `FOR NO KEY UPDATE`: same user ke checkouts line mein lag jaate hain.
3. Pending order check (friendly `409` ke liye).
4. Price/tax calculate, order **insert** (index yahan enforce hota hai).
5. Coupon, phir inventory. Order pehle insert karne se fail hone wali request inventory lock leti hi nahi.

**Isolation aur locking:** `READ COMMITTED` kaafi hai; `SERIALIZABLE` ki zaroorat nahi. Cart lock ke baad wali nayi query committed data dekhti hai. Aur agar koi code path lock bhool bhi jaaye, to do parallel inserts mein doosra pehle ke commit/rollback ka wait karta hai, phir unique violation (`23505`) paata hai. Us error pe transaction rollback karo, **naye** query se existing order padho, `409` do.

Sirf "pehle `SELECT`, phir `INSERT`" safe **nahi** hai: dono requests "koi pending nahi" dekh sakti hain.

#### Failure scenarios

| Failure | Behaviour |
|---|---|
| Do tabs, alag keys | Ek order, doosre ko `409` + existing order ID |
| Same key do baar | Dono ko same order |
| Pehli request rollback (out of stock) | Doosri aage badhti hai |
| Expiry worker late, purana order abhi pending | `409`; user pay ya cancel kare |
| Cancel ke turant baad naya checkout | Purana attempt close confirm hone tak `409`; confirm ke baad success |

Checkout khud purane order ko expire **nahi** karta, kyunki uske liye gateway verify chahiye.

#### Constraints aur transactions
- Upar wala partial unique index.
- Idempotency key `UNIQUE (user_id, key)`, request hash ke saath; alag body → `422`.
- Cart `UNIQUE (user_id)`.
- Global lock order follow.

#### Test cases

| ID | Scenario | Expected |
|---|---|---|
| P1 | 20 parallel checkouts, alag keys | 1 order, 19 `409`, stock ek baar reserve |
| P2 | 20 parallel, same key | 1 order, sab ko same ID |
| P3 | App check bypass karke 2 direct inserts | Index ek reject kare |
| P4 | Cancel, `expire` confirm, phir checkout | Success |
| P7 | Cancel, gateway down, phir checkout | `409 PAYMENT_CLOSING`, koi stock hold nahi |
| P8 | Purana attempt `PROCESSING`, naya checkout | `409` |
| P9 | App check bypass: do live attempts ek user ke | Unique index reject |
| P5 | Same key, alag body | `422` |
| P6 | Checkout aur success webhook ek saath | Deadlock nahi, consistent result |

---

### AD-22: Late payment, webhooks aur refunds — Finalized

**"Late" kab?** Jab success aaye aur order `EXPIRED` ya `CANCELLED` ho (reservation ab `ACTIVE` nahi).

#### Recommended implementation

**Ek attempt pe kitne captures?** Rule: **maximum ek.** Fake gateway ise enforce karta hai (ek reference = ek session = ek capture, `UNIQUE`).

Phir bhi hum is bharose pe money data nahi chhodte:
- Har capture ka apna record: `UNIQUE (provider, capture_id)`, `attempt_id`, `order_id`, amount, `disposition`.
- `attempt_id` pe unique constraint **nahi** lagate. Lagate to gateway bug se aaya doosra capture reject ho jaata aur paisa record se gayab rehta.
- Contract toot jaaye (ek attempt, do capture IDs) to: record karo, alert, aur extra capture refund.

| `disposition` | Matlab | Order pe asar |
|---|---|---|
| `APPLIED` | Is capture ne order pay kiya | Order status isi se juda |
| `SURPLUS` | Extra ya duplicate capture | **Order kabhi nahi badalta**; sirf refund |
| `UNFULFILLABLE` | Late success, re-claim fail ya cancelled | Order `REFUND_PENDING` |
| `MISMATCH` | Amount/currency mismatch | Order paid nahi; us captured amount ka refund |
| `ORPHAN` | Reference hamare kisi attempt se match nahi | Koi order nahi; `HELD` refund, manual release |

- `UNIQUE (order_id) WHERE disposition = 'APPLIED'`: ek order ko ek hi capture pay kar sakta hai.
- Refund **capture** ka hota hai: `refund(capture_id, refund_key, amount)`, `refund_key` = refund record ID. Har capture ka apna record aur apni key.
- Webhook aur status check dono same capture bata sakte hain; event ID dedupe isko nahi pakadta, `capture_id` pakadta hai.

**Naye capture ka faisla (order lock ke baad):**

| Order ki haalat | Capture | Order |
|---|---|---|
| Amount/currency mismatch | `MISMATCH` + refund | Badlaav nahi |
| Unknown reference | `ORPHAN` + `HELD` refund | Koi order nahi |
| `APPLIED` capture pehle se hai | `SURPLUS` + refund | Badlaav nahi |
| `PENDING_PAYMENT`, reservation `ACTIVE` | `APPLIED` | `PAID` |
| `EXPIRED`, re-claim pass | `APPLIED` | `PAID` |
| `EXPIRED`, re-claim fail | `UNFULFILLABLE` + refund | `REFUND_PENDING` |
| `CANCELLED` | `UNFULFILLABLE` + refund | `REFUND_PENDING` |
| `REFUND_PENDING` ya `REFUNDED` | `SURPLUS` + refund | Badlaav nahi |

**Har unexpected capture ka apna refund intent**, usi transaction mein jisme capture record hota hai. `ORPHAN` ka intent `HELD` rehta hai (aadmi approve kare), kyunki shared gateway account mein woh paisa kisi doosre environment ka ho sakta hai.

**Purana attempt aur naya attempt:**

Contradiction kya thi: `FAILED`/`EXPIRED` se `SUCCEEDED` allow karna, aur usi `FAILED` pe naya payable attempt banana, dono saath chalein to double charge possible.

Rule:
1. `FAILED`/`EXPIRED`/`CANCELLED` = **permanently non-payable**. `FAILED`/`EXPIRED` sirf `expire` ke `CLOSED_UNPAID` se; `CANCELLED` sirf tab jab request kabhi bheji hi nahi (`CREATED`, kabhi claim nahi hua).
2. Jab tak confirm na ho: `CLOSING`, jo non-terminal hai.
3. Naya attempt tabhi jab us **user** ka koi non-terminal attempt na ho (order ke andar bhi aur orders ke paar bhi; AD-20).
4. Isliye contract sahi ho to purane attempt se delayed **capture** naye attempt ke baad ho hi nahi sakta. Sirf delayed **notification** aa sakta hai, aur woh bhi un attempts ka jo abhi non-terminal hain.
5. Contract toot jaaye (closed attempt se capture): anomaly + alert, capture record, disposition order ki haalat se (upar ki table). Attempt ka terminal state badalte nahi. Order `PENDING_PAYMENT` ho aur naya attempt chal raha ho, to yeh capture order pay kare, naya attempt `CLOSING`, aur naye pe bhi capture aaya to `SURPLUS` + refund.

**Real gateway `expire` confirm na kar sake** to rule 3 ki guarantee nahi di ja sakti; tab naya payment lene se double charge + refund ka risk hai.

**Duplicate notification:** same `capture_id` kitni bhi baar, kisi bhi event ID ya status check se aaye, ek hi record aur ek hi refund.

**Duplicate refund processing:** refund result conditional update hai (sirf non-final state se). `SUCCEEDED` ke baad aaya `FAILED` ignore + alert. Submit retry same refund key se.

**Re-claim sirf tab, jab sab sach ho:**
1. Order `EXPIRED` (`CANCELLED` kabhi nahi).
2. Amount aur currency match.
3. Expiry ko 30 minute se kam hue (revive window).
4. User ne is order ke baad koi naya pending/paid order nahi banaya (warna do baar maal + paisa).
5. SKUs abhi bhi sellable.
6. Coupon (agar tha) disabled nahi aur usage slot available.
7. Poora stock available.

**Atomic re-claim (ek transaction, T4):**
```text
BEGIN
  record webhook event (duplicate → stop)
  lock cart → order → attempt
  insert capture by capture_id (already there → stop)
  mark attempt SUCCEEDED (attempt terminal tha to state na badlo: anomaly + alert)
  if order already has an APPLIED capture:
     capture SURPLUS, insert refund, COMMIT (order untouched)
  (any other live attempt of this order → CLOSING)
  SAVEPOINT reclaim
    coupon: used_count + 1 only if used_count < max_uses
    for each SKU in sorted order:
       on_hand − qty only if on_hand − reserved >= qty
    any step changes 0 rows → ROLLBACK TO SAVEPOINT reclaim
  if re-claim worked: capture APPLIED, order PAID, redemption CONSUMED,
                      stock movements, cart reduce
  else:               capture UNFULFILLABLE, order REFUND_PENDING, insert refund
  (CANCELLED order: re-claim skip, seedha else wala raasta)
  outbox event
COMMIT
```

Ye late path hai. Order `PENDING_PAYMENT` ho aur reservation `ACTIVE`, to capture `APPLIED` aur normal consume.

**Savepoint rollback sirf "0 rows" pe.** Deadlock, serialization ya timeout **error** aaye to poora transaction abort aur restart; use "stock nahi mila" samajhna galat refund bana dega.

Savepoint ki wajah se aadha stock kabhi nahi katta, aur "attempt succeeded + refund intent" ek saath save hote hain.

**Refund states:**

```mermaid
stateDiagram-v2
    [*] --> REQUESTED: saved in same transaction as the reason
    [*] --> HELD: orphan capture
    HELD --> REQUESTED: admin approves
    REQUESTED --> SUBMITTING: worker claims with lease
    SUBMITTING --> PENDING: gateway accepted
    SUBMITTING --> UNKNOWN: timeout or lease expired
    SUBMITTING --> FAILED: definite rejection
    UNKNOWN --> SUBMITTING: retry with same refund key
    UNKNOWN --> PENDING: gateway has the refund
    UNKNOWN --> SUCCEEDED: gateway confirms
    UNKNOWN --> FAILED: gateway confirms failure
    PENDING --> SUCCEEDED: webhook or status check
    PENDING --> FAILED: gateway reports failure
    FAILED --> [*]
    SUCCEEDED --> [*]
```

- Refund result likhne wala T7 **pehle order row lock** karta hai, phir capture, phir refund.
- Order update conditional: `REFUND_PENDING → REFUNDED` sirf jab us order ke har `UNFULFILLABLE` ya `APPLIED` capture ka refund `SUCCEEDED` ho. `SURPLUS`/`MISMATCH`/`ORPHAN` captures apne record aur alert se track hote hain, order ko atkate nahi. `PAID` order is condition mein aata hi nahi, isliye `SURPLUS` refund (success ya fail) use nahi badalta.
- Order lock isliye bhi: do refunds ek saath complete hon to `READ COMMITTED` mein dono ek doosre ko "unfinished" dekh sakte hain aur order hamesha ke liye atak jaata.
- `FAILED` pe alert aur `NEEDS_ATTENTION` flag; order `REFUND_PENDING` hi rehta hai. Dobara try ek **naya** refund record aur nayi key se, sirf confirmed failure ke baad. `UNKNOWN` pe hamesha same key.
- Bahut der `UNKNOWN`/`PENDING` rahe to `NEEDS_ATTENTION`.

**Duplicate aur out-of-order webhooks:**
- Event ID insert aur processing **same** transaction mein; `2xx` sirf commit ke baad.
- Alag event IDs, same matlab → conditional state transition no-op banata hai.
- `SUCCEEDED` absorbing: baad mein aaya `FAILED`/`PROCESSING` ignore + log.
- Terminal `FAILED`/`EXPIRED` attempt pe capture aaye → contract violation: capture record + alert (upar rule 5).
- Refund webhook submit result se pehle aaye → refund reference se match; baad ka T7 update 0 rows.
- Unknown reference ya amount mismatch → capture record + refund intent, alert, order paid **nahi**, `200`.

#### Failure scenarios

| Failure | Behaviour |
|---|---|
| T4 beech mein crash | Sab rollback; gateway redelivery ya reconciliation |
| Stock sirf kuch SKUs ka | Savepoint rollback, full refund |
| Refund call timeout | `UNKNOWN`, same key se retry, double refund nahi |
| Refund permanently fail | `NEEDS_ATTENTION`, manual |
| Webhook kabhi na aaye | Reconciliation + daily gateway list |

#### Constraints aur transactions
- `UNIQUE (provider, event_id)` webhook events.
- Captures: `UNIQUE (provider, capture_id)`; partial unique `(order_id)` jahan `disposition = 'APPLIED'`.
- Refunds: partial unique `(capture_id)` jahan state `<> 'FAILED'`; `amount` = us capture ka amount (full refund only).
- Coupon: `CHECK (used_count >= 0 AND used_count <= max_uses)`; redemption `UNIQUE (coupon_id, order_id)`, states `HELD, CONSUMED, RELEASED`.
- T4 global lock order follow karta hai (cart pehle).

#### Test cases

| ID | Scenario | Expected |
|---|---|---|
| L1 | Late success, stock + coupon available | `PAID`, `on_hand` ek baar ghata |
| L2 | Late success, ek SKU khatam | Koi stock change nahi, `REFUND_PENDING`, 1 refund |
| L3 | Late success, coupon limit full | Same as L2 |
| L4 | Contract violation: user ka naya order hone ke baad purane ka success | Refund, stock re-claim nahi |
| L5 | Success on `CANCELLED` | Refund |
| L6 | Same webhook 10 baar parallel | Ek effect |
| L7 | `SUCCEEDED` phir `FAILED` | `SUCCEEDED` hi |
| L8 | Re-claim vs naya checkout, last unit | Sirf ek ko stock |
| L9 | Refund timeout phir retry | Gateway pe ek refund |
| L10 | Refund `FAILED` | Order `REFUND_PENDING`, alert |
| L11 | Fake gateway: ek session pe 20 parallel `pay` | Ek capture |
| L12 | Contract violation inject: ek attempt, do capture IDs | 1 `APPLIED`, 1 `SURPLUS` + apna refund, order `PAID`, alert |
| L13 | Contract violation: do attempts dono succeed | Order `PAID`; extra ka refund; `SURPLUS` refund ke baad bhi `PAID` |
| L14 | `SURPLUS` refund `FAILED` | Order `PAID`, alert |
| L15 | Same capture webhook aur status check se | Ek capture record |
| L16 | Do captures wale unfulfillable order ke refunds ek saath complete | Order `REFUNDED` |
| L17 | Same capture, do alag event IDs, parallel | Ek capture, max ek refund |
| L18 | Same refund success webhook 10 baar; phir `FAILED` | `SUCCEEDED` hi |
| L19 | Do workers same refund submit karein (lease expire) | Gateway pe ek refund |
| L20 | Second capture jab order `REFUNDED` | `SURPLUS` + refund; order `REFUNDED` |
| L21 | Refund `PENDING` alert threshold se zyada | Alert, reconciliation chalta rahe, doosra refund nahi |
| L22 | Decline ke baad `expire` confirm se pehle "retry payment" | `409`, naya attempt nahi |
| L23 | `expire` confirm ke baad retry, phir purane reference pe delayed `create` aur `pay` | Dono reject |
| L24 | Contract violation: naye attempt ke baad purane se capture, phir naye se | Pehla `APPLIED`, doosra `SURPLUS` + refund |
| L25 | Amount mismatch capture | `MISMATCH`, refund intent, order paid nahi |
| L26 | Unknown reference capture | `ORPHAN`, `HELD` refund, auto submit nahi |
| L27 | Gateway `PROCESSING` hard limit ke paar, phir success | Stock release; baad mein re-claim ya refund |

---

### AD-24: Refresh rotation aur CSRF — Finalized

(AD-05, yaani JWT + rotating refresh + Argon2id, **Finalized** hai.)

#### Recommended implementation

**Data:** `token family` (ek login/device: `user_id`, `absolute_expires_at`, `revoked_at`) aur `refresh token` (`family_id`, `token_hash`, `parent_id`, `status`, `rotated_at`, `expires_at`).

**Rotation:**
1. Hash se family ID dhoondo.
2. `BEGIN`; **family row lock**; token row dobara padho.
3. Family revoked ya expired → `401`.
4. Token `active` → `rotated`, naya child insert, `COMMIT`.
5. Token `rotated` aur DB clock se ≤10s → `409`, **kuch issue nahi, cookie header bilkul nahi**.
6. Token `rotated` aur >10s → family revoke, `401`.

**Family lock kyun?** Sirf token row lock ho to reuse-detection "family revoke" kar rahi ho aur usi waqt naye token ka rotation chal raha ho, to naya token revoke se **bach** sakta hai. Pichhle draft mein ye gap tha.

**`409` pe cookie kyun nahi chhedni?** Clear-cookie header jeetne wali request ki nayi cookie mita sakta hai.

**Client:**
- Tabs ke beech Web Locks API: ek time pe ek refresh.
- `409` pe ~500 ms baad ek retry (tab tak browser mein nayi cookie aa chuki hogi).
- Phir `409` → 10s window ke baad ek aakhri try. Nayi cookie aa gayi to success; warna `401` aur family revoke. Infinite loop nahi.

**Grace mein kya milta hai:** replay karne wale ko bhi sirf `409`. Isliye grace period se koi naya token nahi nikalta.

**Storage aur revocation:**

| Cheez | Kahan / kaise |
|---|---|
| Access token | Sirf JS memory |
| Refresh token | `HttpOnly; Secure; SameSite=Strict; Path=/api/v1/auth` cookie; DB mein SHA-256 hash |
| Logs | Token ya cookie kabhi log nahi |
| Logout | Family revoke + cookie clear |
| Logout all, password change, account disable | User ki saari families revoke |
| Access token | Revoke ke baad bhi max 15 min valid; sensitive admin actions DB check karein |
| CSRF | `SameSite=Strict` + exact `Origin` + `POST` JSON + custom header |

#### Failure scenarios

| Failure | Behaviour |
|---|---|
| Do tabs ek saath | Ek rotate, doosra `409` phir success |
| Response kho gaya | Retry `409`, phir re-login (accepted trade-off) |
| Attacker ne purana token baad mein use kiya | Family revoke, dono logout |
| Attacker ne pehle use kiya | Real user ke agle refresh pe (>10s) family revoke |
| Real user dobara refresh hi na kare | Attacker family expiry (idle 7d, max 30d) tak reh sakta hai. **Remaining risk** |
| XSS | Cookie padh nahi sakta par requests kar sakta hai; CSP aur escaping |

#### Constraints aur transactions
- `UNIQUE (token_hash)`.
- Partial unique `(family_id)` jahan `status = 'active'`: ek family mein ek hi live token.
- `UNIQUE (parent_id)`: ek parent ke do children nahi (family fork nahi).
- Rotation ek transaction; lock order family → token. Logout/revoke bhi family lock lete hain.

#### Test cases

| ID | Scenario | Expected |
|---|---|---|
| A1 | Same token se 10 parallel refresh | 1 `200`, 9 `409`, 1 active token |
| A2 | Rotated token 5s baad | `409`, koi naya token nahi, `Set-Cookie` nahi |
| A3 | Rotated token 11s baad | `401`, family revoked |
| A4 | Reuse detection aur latest token refresh ek saath | Ant mein koi usable token nahi |
| A5 | Logout ke baad refresh | `401` |
| A6 | Galat `Origin` | `403`, rotation nahi |
| A7 | Idle/absolute expiry | `401` |
| A8 | Password change | Sab families revoked |

---

### AD-23: Transaction boundaries aur lock-order audit — Finalized

**Deadlock kya hai:** T-A ne row 1 lock ki aur row 2 chahiye; T-B ne row 2 lock ki aur row 1 chahiye. Dono wait karte rehte hain; PostgreSQL ek ko error (`40P01`) dekar maarta hai. Bachav: sab transactions **same order** mein lock lein.

**Order:** `idempotency key → cart → order → attempt → capture → refund → coupon → inventory (SKU sorted)`.
Auth alag: `user → token family (ID sorted) → refresh token`.

#### Audit

**Likhne ka tareeka:** `L` = explicit row lock, `W` = update/insert (naya ya badla row bhi lock hota hai), `U` = unique index pe wait ho sakta hai. Bina-lock reads nahi ginte.

| Tx | Exact acquisition order | Global order se match |
|---|---|---|
| T1 Checkout | U idem key → L cart → W order (U pending-order) → W attempt (U live-attempt) → W coupon + redemption → W inventory (SKU asc) → W items, reservations, outbox (naye rows) | Haan |
| T1b Retry payment | L order → W attempt (U live-attempt) | Haan |
| T2 Claim | L order (`SKIP LOCKED`) → L attempt | Haan |
| T3 Record result | L order → L attempt → W attempt | Haan |
| T4 Payment result | U event → L cart → L order → L attempts of order (ID asc) → W capture (U `capture_id`) → L coupon → W inventory (SKU asc) → W reservations, cart items → W refund (naya) | Haan; refund naya row hai, neeche note |
| T4-orphan | U event → W capture → W refund | Haan |
| T5 claim | L order (`SKIP LOCKED`) | Haan |
| T5 Expire | L order → L attempt → L coupon → W inventory (SKU asc) → W reservations | Haan |
| T6 User cancel | L order → L attempt → L coupon → W inventory (SKU asc) → W reservations | Haan |
| T6 Admin cancel (paid) | L order → L capture → W refund → L coupon → W inventory (SKU asc) | Haan |
| T7 Refund claim/result | L order → L capture → L refund → W order status | Haan |
| T7-orphan | L capture → L refund | Haan |
| T8 Cart update | L cart → W cart items | Haan |
| T8 Merge | L cart → W merge record (U `merge_id`) → W cart items | Haan |
| Admin stock | W inventory (SKU asc) | Haan |
| Outbox worker | L outbox (`SKIP LOCKED`) | Akela |
| Auth | user → family (ID asc) → token | Alag hierarchy |

**Attempt, capture, refund:** hamesha `attempt → capture → refund`; ek hi type ke kai rows ID order mein. Beech ka level chhodna allowed (T7 attempt lock nahi karta), ulta chalna nahi. T4 ka late path refund coupon/inventory ke **baad** insert karta hai: woh bilkul naya row hai jiska capture isi transaction ke paas locked hai, isliye koi doosra transaction uska wait nahi kar raha.

**T3 aur T5** gateway se "paid" sunkar usi transaction mein success apply **nahi** karte; nayi T4 chalti hai (warna order ke baad cart lena padta).

**Live-attempt unique index wait:** T1 insert wait kar sakta hai jab koi T3/T5 purane attempt ko terminal bana raha ho. Us waqt T1 ke paas sirf idem key, cart aur naya order hai; T3/T5 ko inme se kuch nahi chahiye. **Invariant:** attempt insert hamesha coupon aur inventory se pehle.

**Cart row invariant:** T4 ka "user ka naya order nahi" check cart lock pe tika hai. Isliye har user ki cart row registration pe banti hai aur delete nahi hoti (sirf items hatte hain). Row na ho to T4 ke paas lock karne ko kuch nahi, aur parallel checkout se double order ho sakta hai.

**Audit ki seema:** is table mein koi known cycle nahi bacha, par ye **proof nahi** hai. Ye audit design padhkar kiya hai; koi code abhi nahi hai. Implementation naye locks (triggers, FK, admin tools) la sakti hai. Deadlock ko possible maan kar retry rakhte hain.

#### Chhupe hue locks
- **Foreign keys:** child row insert karne par PostgreSQL parent pe `FOR KEY SHARE` leta hai, jo `FOR UPDATE` se takraata hai. Isliye row locks **`FOR NO KEY UPDATE`** se (Laravel ka `lockForUpdate()` `FOR UPDATE` hai, fark yaad rakhna). Keys (`id`) kabhi update nahi karte. Webhook event row pe attempt/order ka FK nahi, kyunki woh sab se pehle insert hoti hai.
- **Unique index bhi wait karata hai.** Idempotency key aur webhook event insert tab hote hain jab transaction ke paas aur koi lock nahi. "One pending order" index pe T1 sirf key aur cart pakad ke wait karta hai, coupon/inventory lene se pehle; T5/T6 ko woh dono chahiye nahi, isliye cycle nahi banta. **Ye invariant todna mana hai:** order insert hamesha coupon aur inventory se pehle.

#### Retry rules
1. `40P01` (deadlock) ya `40001` (serialization) pe **poora transaction** `BEGIN` se dobara: saari reads aur decisions bhi. Sirf fail hui query dobara chalana galat hai.
2. Kul maximum **3 attempts** (pehla + 2 retry), lagbhag 10 ms aur 50 ms backoff + jitter. `lock_timeout` (`55P03`) bhi isi tarah. Khatam hone pe: API `503` + `Retry-After`; webhook non-2xx taaki gateway dobara bheje; worker agle cycle mein.
3. Transaction function mein koi network call ya bahar ka side effect nahi, tabhi retry safe hai.
4. Savepoint se in errors ko "handle" nahi karte.
5. Unique violation (`23505`) business jawab hai (`409`), blind retry nahi.
6. `COMMIT` ke waqt connection tootne par pata nahi commit hua ya nahi. Dobara chalana safe tabhi hai jab transaction idempotency key ya conditional transition se guard ho, jo upar ke sab flows mein hona chahiye.

#### Constraints aur transactions
`READ COMMITTED` + explicit locks + conditional updates + upar ke unique constraints.

#### Failure scenarios

| Failure | Behaviour |
|---|---|
| Naya code path order todta hai | Deadlock metric aur concurrency tests pakdein; code review checklist |
| Retry khatam | API `503` retry-able; worker agle cycle mein |
| Hot coupon ya SKU | Deadlock nahi, par line lagti hai |

#### Concurrency tests
Har pair ko do tarah chalayenge: (a) test hooks/barriers se dono ko ulte waqt pe rok kar, (b) hazaaron baar loop. **Retry deadlock ko chhupa deta hai**, isliye assert: deadlock retry counter `= 0` (sirf final result dekhna kaafi nahi). Real PostgreSQL pe, mock pe nahi.

| ID | Pair | Expected |
|---|---|---|
| C1 | T1 checkout vs T4 webhook, same user | Deadlock 0 |
| C2 | T2 claim vs T4 webhook, same order | Deadlock 0 |
| C3 | T2 claim vs T5 expiry | Expired order pe koi gateway `create` nahi |
| C4 | T4 success vs T5 expiry | `PAID`, ya `EXPIRED` phir re-claim/refund; stock invariant sahi |
| C5 | T4 success vs T6 cancel | `PAID` ya `CANCELLED` + refund |
| C6 | T7 vs T7, same order | Order atakta nahi |
| C7 | T8 cart update vs T1 aur T4 | Deadlock 0, cart sahi |
| C8 | Ulte SKU order wale checkouts, admin restock ke saath | Deadlock 0 |
| C9 | T4 re-claim ke beech `40P01` inject | Poora retry; galat refund nahi |
| C10 | Har transaction mein `40001` inject | Effect exactly once |
| C11 | Refresh vs logout vs revoke all | Koi usable token nahi bachta |
| C12 | T1b do baar parallel | Ek live attempt |
| C13 | Gateway `create` jawab "paid" (T3 → T4 handoff) | T3 cart lock nahi leta; deadlock 0 |
| C14 | T5 gateway `PAID` bole, saath mein checkout | Deadlock 0, order `PAID` |
| C15 | Har attempt pe `40P01` inject | 3 attempts ke baad `503`; koi aadha effect nahi |
| C16 | T1 vs T3/T5 jo usi user ka attempt close kar raha ho | Deadlock 0; success ya `409` |
| C17 | T1b vs T5 expiry | Expired order pe naya attempt nahi |
| C18 | T8 merge/update vs T4 cart reduce | Koi update lost nahi |

---

## Change log

### Approval (2026-12-30)
Saare Proposed decisions, values aur limits approve hue, AD-20 blocking rule ke saath. Phase 1 shuru.

### Revision 7 (2026-12-30)
| Change | Kyun |
|---|---|
| Gateway state × operation table, `settle`, lazy close, D9–D16 | `pay` ke baad ka behaviour define nahi tha |
| `CLOSING` state; terminal = confirmed closed; `FAILED`/`EXPIRED → SUCCEEDED` hataya | Naye attempt ke saath contradiction |
| Ek user ka ek live attempt (AD-20) | Purana attempt payable rehte naya na bane |
| `MISMATCH`/`ORPHAN` capture, `HELD` refund | Har unexpected capture ka refund intent |
| Har transaction ka exact lock order; C16–C18 | Attempt/capture/refund order saaf nahi tha |
| Cart version, `merge_id`, `line_id` reduction, K1–K10 | `max` akela retry-safe nahi tha |

Koi finalized decision ya status nahi badla. AD-20 aur AD-21 ka **content** badla hai aur dono Proposed hain.

### Revision 6 (2026-12-30)
Duplicate capture acceptance criteria saaf kiye aur L21 add kiya. Koi decision ya status nahi badla.

### Revision 5 (2026-12-30)
| Change | Kyun |
|---|---|
| Gateway: payability rule, tombstone persistence, downtime table, D1–D8 | Race tests random nahi, deterministic hon |
| AD-08 test IDs `R` → `E` | Risk IDs se takraav |
| Line amount aur order total limits, checked arithmetic definition, G15–G18 | Line amount limit define nahi tha |
| Capture disposition table, refund idempotency, L17–L20 | Har order status pe extra capture define nahi tha |
| T3/T5 success apply nahi karte; cart row invariant; bounded retry; C13–C15 | Ulta lock order aur ek missing lock |
| AD-25, AD-26 alag Proposed entries | System design inhe decided jaisa dikha raha tha |

Finalized decisions (AD-05, 07, 08 duration, 14, 15, 16, 17) unchanged.

### Revision 4 (2026-12-30)
| Change | Kyun |
|---|---|
| Atomic `create(reference, not_after)` / `expire` / `pay` contract | Delayed `create` payable session na banaye |
| Price, quantity, subtotal limits aur overflow proof | `int64` chupchaap wrap hota hai |
| `btree_gist` requirement | Tax rate overlap constraint |
| Capture records; refund per capture | Attempt-wise unique refund doosre capture ko refund nahi hone deta |
| Worker claim order → attempt | Webhook ke saath deadlock tha |
| `FOR NO KEY UPDATE`, whole-transaction retry | Foreign key locks; savepoint error handling |

Finalized decisions aur unke status mein koi badlaav nahi.

### Revision 3 (2026-12-30), final review
| Gap in revision 2 | Fix |
|---|---|
| Checkout (cart → order) aur payment webhook (order → cart) deadlock kar sakte the | Ek global lock order, cart pehle |
| Family revoke ke saath chalta rotation bach sakta tha | Family row lock + DB constraints |
| Expired order ke `UNKNOWN` attempt pe bhi `create` retry ho sakta tha | Retry sirf live order pe; claim order check karta hai |
| "Not found" ke baad late `create` payable session bana sakta tha | Gateway `expire(reference)` tombstone |
| Re-claim user ke naye order ke baad bhi ho sakta tha | Naya order ho to refund; 30 min revive window |
| Refund states aur failure define nahi the | Refund state machine, per payment attempt |
| GST rate ka source define nahi tha | Configurable, effective-dated rates |

### Revision 2 (2026-12-30)
| Change | Pehle | Ab | Kyun |
|---|---|---|---|
| Payment initiation | Commit ke baad inline call; fail hone pe user "retry payment" kare | Durable attempt + worker (AD-18) | Crash pe koi automatic recovery nahi thi |
| Idempotency record | Poora response transaction mein save | `order_id` + request hash; response current state se | Saved response mein payment URL ho hi nahi sakta tha |
| Duplicate orders | Sirf idempotency key | + ek pending order per user | Do tabs do alag keys banate hain |
| Cart merge | Quantities jodo | `max` | Retry pe quantity double hoti thi |
| Cart clear | Define nahi tha | `PAID` pe | Failed payment pe cart bacha rahe |
| Price change | Define nahi tha | `expected_total_paise` check, `409` | Bina bataye alag amount charge na ho |
| Reservation expiry | Gateway status poochho | Session expire karo, phir release; 10 min hard limit | Release ke baad payment hone ka chance kam |
| Late success + coupon | Sirf stock check | Stock aur coupon dono | Coupon limit na toote |
| Money | Integer paise | + GST, discount, rounding rules | Totals reconcile hon |
| Load test | 1k, 10k | 100, 500, 1k, 5k, 10k + spike | Aapka decision |

### Revision 1 (2026-12-27)
Pehla system design draft aur roadmap.
