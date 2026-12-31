# ShopSphere — System Design

> **Status:** Revision 7, **approved** (2026-12-30). Database schema Phase 2 mein banega.
>
> Decisions ki list: [ARCHITECTURE_DECISIONS.md](ARCHITECTURE_DECISIONS.md).
>
> Is document mein jo SQL ya endpoint names dikhte hain, woh sirf concept samjhane ke liye hain. Woh final schema ya API contract nahi hain.

**Status labels:** **Finalized** = approved decision. **Given** = original brief ki technology. Har section ka status us section ke upar likha hai.

**Har major decision ka format:** Problem → Solution → Alternatives (pros/cons) → Production notes.

## Contents

1. [What we are building and why](#1-what-we-are-building-and-why)
2. [High-level architecture](#2-high-level-architecture)
3. [Modular monolith vs microservices](#3-modular-monolith-vs-microservices)
4. [Request flow: frontend to backend](#4-request-flow-frontend-to-backend)
5. [Authentication](#5-authentication)
6. [Product catalog](#6-product-catalog)
7. [Cart](#7-cart)
8. [Checkout and order processing](#8-checkout-and-order-processing)
9. [Payment processing](#9-payment-processing)
10. [Inventory management](#10-inventory-management)
11. [PostgreSQL design concepts](#11-postgresql-design-concepts)
12. [Redis use cases](#12-redis-use-cases)
13. [High concurrency](#13-high-concurrency)
14. [Rate limiting](#14-rate-limiting)
15. [Kafka's future role](#15-kafkas-future-role)
16. [Docker and deployment](#16-docker-and-deployment)
17. [Decisions and remaining risks](#17-decisions-and-remaining-risks)

---

## 1. What we are building and why

**ShopSphere** ek single-seller ecommerce store hai (marketplace nahi): user register karta hai, products search karta hai, cart banata hai, checkout karta hai, (fake) payment karta hai, aur order track karta hai. Admin products, stock, coupons aur orders manage karta hai.

**Ecommerce hi kyun?** Kyunki ek hi app mein system design ke lagbhag saare important problems mil jaate hain:

| Feature | Asli engineering problem |
|---|---|
| Catalog, search | Read-heavy traffic, indexing, caching |
| Cart | Temporary par important state |
| Checkout | Transactions, race conditions, idempotency |
| Inventory | Overselling rokna |
| Payment | Unreliable external system, retries, webhooks |
| Emails, notifications | Asynchronous processing |
| Flash sale | High concurrency, rate limiting |

### Scope

- **In scope:** auth, catalog, search/filter, cart, inventory, checkout, orders, payment simulation, coupons, reviews, admin dashboard.
- **Out of scope (abhi):** multiple sellers, multiple warehouses, real payment gateway, real shipping partner, recommendations, multiple currencies.

Scope chhota rakhne ka reason: hume *depth* seekhni hai. 10 features adhoore banane se behtar hai checkout bilkul sahi banana.

### Non-functional requirements (targets)

Ye **targets** hain, promises nahi. Inhe k6 se measure karke verify karenge.

| Area | Target |
|---|---|
| Correctness | Stock kabhi negative nahi, ek order pe do baar charge nahi, ye har load pe sach rahe |
| Latency (p95) | Product list/detail < 200 ms, checkout < 800 ms (gateway time chhodkar) |
| Load | 100 → 500 → 1,000 → 5,000 → 10,000 concurrent virtual users (k6, think time ke saath), checkout spike test alag |
| Error rate | < 1% server errors under target load |
| Recovery | Koi bhi API container restart ho, data loss nahi |

Sabse important rule: **Correctness > Availability > Speed** (checkout ke liye). Browsing ke liye thoda stale data chalega, checkout ke liye bilkul nahi.

---

## 2. High-level architecture

**Status:** Finalized (AD-01, AD-10, AD-26).

```mermaid
flowchart TB
    U["Browser: React + TypeScript SPA"]
    P["Reverse Proxy: Caddy - TLS and static files"]

    subgraph APP["Go backend - one codebase"]
        API["API server: net/http + Chi"]
        W["Worker: expiry, outbox, emails, reconciliation"]
    end

    PG[("PostgreSQL: source of truth")]
    R[("Redis: cache and rate limits")]
    PAY["Fake Payment Gateway"]
    OBS["OpenTelemetry Collector, then metrics and traces UI"]
    K["Kafka - later phase"]

    U -->|HTTPS| P
    P -->|/api| API
    API --> PG
    API --> R
    API -->|create payment| PAY
    U -->|pay on gateway page| PAY
    PAY -->|signed webhook| P
    W --> PG
    W --> R
    W -->|create retry, status, expire, refund| PAY
    API -.-> OBS
    W -.-> OBS
    W -.->|future| K
```

### Diagram samjho

- **React SPA** browser mein chalta hai. Ye sirf UI hai. Iske kisi bhi data (price, discount, stock) pe backend bharosa nahi karta.
- **Reverse proxy** ghar ka main gate hai: HTTPS handle karta hai, React ki static files deta hai, aur `/api` requests Go ko bhejta hai. Frontend aur API same domain pe hone se CORS ka jhanjhat nahi.
- **API server** user ki request ka turant jawab deta hai.
- **Worker** background kaam karta hai. Same codebase, alag process. Laravel mein jaise `php artisan queue:work` aur scheduler.
- **PostgreSQL** asli sach (source of truth) hai. Paisa, order, stock sab yahin.
- **Redis** speed ke liye hai. Redis ud bhi jaaye to data loss nahi hona chahiye, sirf app slow ho.
- **Fake Payment Gateway** alag container hai taaki real gateway jaisa behave kare: slow, fail, duplicate webhook.
- **Dotted lines** observability aur future Kafka.

---

## 3. Modular monolith vs microservices

**Status:** Finalized (AD-01).

### Problem
Code ko kaise organise aur deploy karein taaki aaj simple ho aur kal scale ho sake?

### Solution: Modular monolith

Ek deployable app, andar clear modules: `auth`, `catalog`, `cart`, `inventory`, `order` (checkout included), `payment`, `coupon`, `review`, `admin`.

Rules:
1. Har module apni tables ka **owner** hai. Doosra module un tables ko seedha query nahi karega.
2. Modules ek doosre ko Go **interfaces** ke through call karte hain.
3. Dependency ek direction mein (order → inventory, inventory → order kabhi nahi). Go circular imports compile hi nahi hone deta.
4. Checkout jaise flows mein ek shared DB transaction modules ke beech pass hoga.

Rule 4 ek conscious compromise hai: isse modules thode coupled hote hain, lekin badle mein atomicity free milti hai.

`admin` alag business logic nahi rakhta, woh baaki modules ke interfaces ko admin permissions ke saath expose karta hai.

### Alternatives

| Option | Pros | Cons |
|---|---|---|
| **Modular monolith** (finalized) | Ek deploy, ek DB transaction, easy debugging, fast learning | Sab ek saath scale hota hai, discipline na ho to "big ball of mud" |
| Layered monolith (controllers/services/repositories folders) | Laravel jaisa familiar | Module boundaries nahi banti, sab sabko call karne lagta hai |
| Microservices | Independent deploy aur scaling, team autonomy | Network failures, distributed transactions (Saga), service discovery, zyada infra. Akele developer ke liye bahut overhead |

### Production considerations
- Microservices mostly **organisational** problem solve karte hain (kai teams), sirf traffic problem nahi.
- Monolith bhi horizontally scale hota hai: API ke 5 containers chala do, kyunki app stateless hai.
- Module tab alag service banega jab proof ho: alag scaling need, alag release cycle, ya alag team. Payment ya notification pehle candidates honge.

---

## 4. Request flow: frontend to backend

**Status:** Finalized (AD-02, AD-03).

Example: logged-in user cart mein item add karta hai.

```mermaid
sequenceDiagram
    participant B as React SPA
    participant P as Reverse Proxy
    participant M as Go Middleware
    participant H as Handler
    participant S as Service
    participant Repo as Repository
    participant DB as PostgreSQL

    B->>P: POST /api/v1/cart/items with access token
    P->>M: forward request
    Note over M: request ID, logging, recover, timeout,<br/>rate limit, auth
    alt token invalid or limit crossed
        M-->>B: 401 or 429
    else allowed
        M->>H: request with user in context
        H->>H: decode JSON and validate shape
        H->>S: AddItem(ctx, userID, skuID, qty)
        S->>S: business rules
        S->>Repo: save item
        Repo->>DB: parameterized query via pgx pool
        DB-->>Repo: result
        Repo-->>S: domain object
        S-->>H: updated cart
        H-->>B: 200 JSON
    end
```

### Diagram samjho

| Layer | Kaam | Laravel equivalent |
|---|---|---|
| Middleware | Cross-cutting checks | Middleware |
| Handler | HTTP samajhta hai: decode, validate, status code | Controller + FormRequest |
| Service | Business rules, HTTP ka koi gyaan nahi | Service class |
| Repository | Sirf SQL | Repository (Eloquent ki jagah hand-written SQL) |

`ctx` (`context.Context`) Go ka important concept hai: agar user ne tab band kar diya ya timeout ho gaya, to `ctx` cancel hota hai aur DB query bhi ruk jaati hai. PHP mein iska direct equivalent roz use nahi hota.

### Decision: REST + JSON
- **Problem:** Frontend aur backend ka communication style.
- **Solution:** REST, versioned (`/api/v1`), ek consistent error format (`code`, `message`, `details`, `request_id`).
- **Alternatives:** GraphQL (flexible fetching, lekin caching aur rate limiting complex). gRPC (fast, typed, lekin browser ke liye extra proxy chahiye).
- **Production notes:** Har response mein request ID, har external/DB call pe timeout, list APIs mein pagination mandatory.

### Decision: `net/http` + Chi, pgx without ORM
- **Problem:** Framework aur data access choose karna.
- **Solution:** Chi (standard `net/http` handlers ke saath compatible, sirf routing aur middleware) aur pgx mein khud SQL.
- **Alternatives:** Gin/Fiber (zyada batteries, apne context types; Fiber `net/http` pe bana hi nahi hai). GORM (Eloquent jaisa fast CRUD, lekin SQL aur locking chhup jaata hai). `sqlc` (SQL se type-safe Go code; baad mein consider kar sakte hain).
- **Production notes:** Hand-written SQL mein boilerplate zyada hai, par query optimization seekhne ke liye yahi chahiye. Hamesha parameterized queries (SQL injection se bachav).

---

## 5. Authentication

**Status:** Finalized (AD-05).

### Problem
HTTP stateless hai. Har request pe pata hona chahiye ki user kaun hai aur kya kar sakta hai, bina har baar password maange. Aur token chori ho to nuksaan limited rahe.

### Solution

| Cheez | Design |
|---|---|
| Password | Argon2id. Starting params: 19 MiB memory, 2 iterations, parallelism 1 (OWASP minimum), server pe tune karenge |
| Access token | JWT, 15 min, React memory mein. Claims: `sub`, `role`, `sid` (token family), `iss`, `aud`, `iat`, `exp` |
| Refresh token | 256-bit random, DB mein sirf SHA-256 hash (token high-entropy hai, isliye slow hash ki zaroorat nahi) |
| Cookie | `HttpOnly; Secure; SameSite=Strict; Path=/api/v1/auth`, `Domain` set nahi |
| Lifetime | Idle 7 din, absolute 30 din (configurable) |
| Authorization | Roles `customer`, `admin` + ownership check |

### Register (Phase 3 step 1)

`POST /api/v1/auth/register` body `{email, password}`.

| Jawab | Kab |
|---|---|
| `201` `{id, email, role}` | Account bana; usi transaction mein khali cart |
| `400` / `415` | Galat JSON, extra field, 4 KiB se badi body / content type |
| `422` | Galat email, ya password 8 se 128 characters ke bahar |
| `409` | Email pehle se hai (case-insensitive) |

Ek saath maximum 4 Argon2id hashes (semaphore). Trade-off: `409` se pata chal jaata hai ki email registered hai; email verification ke bina ise chhupana mushkil hai, isliye register pe rate limit (Phase 8) zaroori.

### Login (Phase 3 step 2)

`POST /api/v1/auth/login` body `{email, password}` → `200` `{access_token, token_type: "Bearer", expires_in: 900, user}`, `Cache-Control: no-store`.

- Galat password, unknown email aur disabled account: teeno ka same `401`. Unknown email pe bhi dummy hash verify hota hai (timing).
- Har login ek `token_families` row (30 din absolute). Uski ID JWT ka `sid`.
- JWT HS256; verify mein algorithm, `iss`, `aud`, `exp` fixed. Secret `JWT_SECRET` (minimum 32 bytes); compose ka default sirf local ke liye.
- Refresh cookie step 3 mein. Login rate limit Phase 8 tak **nahi** hai.

### Implementation status (Phase 3 step 3)

| Endpoint | Jawab |
|---|---|
| `POST /auth/login` | `200` + access token + refresh cookie |
| `POST /auth/refresh` | `200` nayi jodi; `409` 10s grace; `401` login again |
| `POST /auth/logout` | `204`, is device ki family revoke + cookie clear |

- Teeno pe `Origin` (`ALLOWED_ORIGINS`), header `X-CSRF-Protection`, aur `Content-Type: application/json` zaroori.
- Lifetimes `SESSION_IDLE` (168h) aur `SESSION_MAX` (720h).
- `401` pe cookie clear nahi karte (purani request nayi cookie mita sakti thi).
- A1–A8 tests: `backend/internal/auth/postgres_session_test.go` (A6 `httpapi/session_test.go`).

### Protected endpoints (Phase 3 step 4)

`Authorization: Bearer <access token>` chahiye; warna `401`.

| Endpoint | Jawab |
|---|---|
| `GET /api/v1/me` | Database se current account; disabled/deleted → `401` |
| `POST /api/v1/auth/password` `{current_password, new_password}` | `204`, saare sessions revoke; galat current → `422` |
| `POST /api/v1/auth/logout-all` | `204` |
| `GET /api/v1/admin/ping` | Sirf role `admin`, warna `403` (role check ka demo) |

- Role token se padha jaata hai, to badlaav naye token pe lagta hai (max 15 min). Sensitive admin actions database se dobara check karenge (Phase 9).
- Admin banane ka API nahi hai; local pe SQL se.

### Frontend (Phase 3 step 5)

`frontend/`: React + TypeScript + Vite, port `15173`; `/api` Vite proxy se Go API pe (same origin).

- Access token sirf memory mein; reload pe `/auth/refresh` se naya.
- Single-flight refresh + Web Locks; `409` pe 500 ms, phir 10 s baad aakhri try.
- Protected routes sirf UX ke liye hain; asli suraksha API pe hai.
- Tests: `npm test` (refresh logic). Poora browser flow ek baar headless Chrome mein manually chalaya; wo test repo/CI mein abhi nahi hai.

### Refresh rotation

```mermaid
sequenceDiagram
    participant B as Browser
    participant A as Auth API
    participant DB as PostgreSQL

    B->>A: POST /auth/refresh, cookie sent automatically
    A->>A: check Origin header
    A->>DB: BEGIN, lock token family, then read token
    alt token active
        A->>DB: mark old as rotated, insert new in same family
        A->>DB: COMMIT
        A-->>B: new access token and new cookie
    else rotated within last 10 seconds
        A->>DB: ROLLBACK
        A-->>B: 409 retry, no token and no cookie header
    else rotated earlier or family revoked
        A->>DB: revoke whole family, COMMIT
        A-->>B: 401 login again
    else unknown or expired
        A->>DB: ROLLBACK
        A-->>B: 401
    end
```

Family lock, constraints aur tests: [AD-24](ARCHITECTURE_DECISIONS.md#ad-24-refresh-rotation-aur-csrf--finalized).

**Samjho:**
- Har refresh token **ek hi baar** use hota hai. Purana token dobara aaya matlab do log ke paas copy hai, isliye poori family band.
- Do tabs ek saath refresh karein to ye galat alarm ban sakta hai. Isliye: (1) client pe single-flight refresh (tabs ke beech Web Locks API), (2) server pe 10 second ka grace, jisme naya token nahi dete, bas "retry" bolte hain.
- **Trade-off:** agar server ne rotate kar diya par response browser tak pahuncha hi nahi, to user ko dobara login karna padega. Hum security ke liye ye accept kar rahe hain.
- Page reload pe access token memory se ud jaata hai, isliye app start hote hi ek refresh call.
- Logout = family revoke + cookie clear. Password change = user ki saari families revoke.

### CSRF protection
CSRF tab hota hai jab browser cookie **apne aap** bhej deta hai. Normal APIs `Authorization: Bearer` header se chalti hain jo browser apne aap nahi lagata. Risk sirf cookie wale endpoints pe hai (`refresh`, `logout`), aur `login` pe login-CSRF.

Layers:
1. `SameSite=Strict`. SPA aur API same origin pe hain, isliye normal use nahi tootta.
2. `Origin` header exact allowlist se match (sibling subdomain "same-site" hota hai, ye layer usko rokti hai).
3. Sirf `POST`, `Content-Type: application/json` aur ek custom header required.

**CSRF se bada khatra XSS hai:** injected script user ke naam pe API call kar sakta hai, chahe cookie padh na sake. Isliye output escaping, `dangerouslySetInnerHTML` se bachav, aur Content-Security-Policy.

### Alternatives

| Option | Pros | Cons |
|---|---|---|
| Server session | Simplest, turant revoke | Har request pe lookup |
| Sirf long-lived JWT | Koi lookup nahi | Revoke nahi kar sakte |
| **Short JWT + rotating refresh** (finalized) | Fast verify + revoke control | Zyada moving parts |
| Third party (Auth0, Keycloak) | MFA, battle-tested | Internals seekhne ko nahi milte |
| Grace mein naya token dena (hamare reject ke bajaye) | Lost response pe re-login nahi | Chori hue token ko bhi window milti hai |

### Production considerations
- Logout/role change ke baad access token max 15 min valid. Sensitive admin actions pe DB se dobara check.
- JWT verify mein algorithm fix (HS256, single service ke liye kaafi). Secret git mein nahi, rotation ka plan.
- Local development mein bhi Caddy ke through HTTPS, taaki cookie behaviour production jaisa ho.
- Login pe rate limit, same error message.
- Argon2id memory khaata hai: 100 parallel hashes ≈ 1.9 GB. Isliye concurrent hashing pe semaphore. Load test mein users login ramp-up mein karein, sab ek second mein nahi.

---

## 6. Product catalog

**Status:** Finalized (AD-06).

### Data model (concept)
- **Product:** "Cotton T-Shirt" (name, description, category, brand).
- **SKU / Variant:** "Cotton T-Shirt, Blue, M". Price aur stock **SKU** pe hote hain, product pe nahi.
- **Category:** tree structure (Men → Clothing → T-Shirts).
- **Images:** file object storage/volume mein, DB mein sirf URL.

### Decision: Search aur filtering PostgreSQL mein

- **Problem:** `LIKE '%shirt%'` normal index use nahi karta, bade table pe slow. Relevance ranking bhi nahi.
- **Solution:** PostgreSQL Full-Text Search (`tsvector` + GIN index), typos ke liye `pg_trgm`. Filters (category, price, rating) ke liye normal aur composite indexes.

| Alternative | Pros | Cons |
|---|---|---|
| **Postgres FTS** (finalized) | Extra infra nahi, data hamesha in sync | Ranking/typo handling limited, facet counts heavy ho sakte hain |
| Elasticsearch / OpenSearch | Powerful relevance, facets | Heavy infra, DB se sync karna padta hai |
| Meilisearch / Typesense | Easy setup, typo tolerance | Phir bhi ek aur system aur sync |

- **Production notes:** Search ko `catalog` module ke interface ke peeche rakhenge, taaki baad mein search engine laga sakein (sync outbox events se).

### Decision: Keyset (cursor) pagination
- **Problem:** `OFFSET 100000` matlab DB 100000 rows padhke phenkta hai.
- **Solution:** "Is last item ke baad wale 20 do" (`sort_value, id` cursor).
- **Alternative:** Offset pagination. Simple hai aur "page 7 pe jao" deta hai; admin tables mein theek hai.
- **Production notes:** Sort order stable hona chahiye, isliye tie-breaker `id`.

### Product list API (Phase 4 step 1)

`GET /api/v1/products?category=<slug>&limit=<1..100>&cursor=<opaque>` (login nahi chahiye) → `{items: [{id, name, slug, brand, category, min_price_paise, in_stock}], next_cursor}`.

- Newest first, keyset `(created_at, id)`. Category mein subcategories shaamil. Unknown category `404`, galat cursor/limit `400`.
- Migration `000007`: partial indexes `WHERE is_active`.

Local measurement (100,000 products, `EXPLAIN ANALYZE`, sirf products table ki query; ek laptop, ek run):

| Query | Index ke bina | Index ke saath |
|---|---|---|
| Pehla page | 249 ms | 0.8 ms |
| Page 2500, `OFFSET 50000` | 488 ms | 131 ms |
| Page 2500, keyset | (naapa nahi) | 0.8 ms |

Sample data: `backend/db/seed/seed.sql` (hatane ke liye `unseed.sql`).

### Search, filters aur sort (Phase 4 step 2)

Same endpoint, extra params: `q` (max 100 characters), `sort=relevance|newest|price_asc|price_desc` (`q` ho to default relevance), `min_price_paise`, `max_price_paise`, `in_stock=true`. Cursor apne sort se bandha hai.

- Full-text: generated `search_vector` (name A, brand B, description C) + GIN. Koi full-text match na ho tabhi typo matching (`pg_trgm`, name pe).
- `products.min_price_paise`: sabse saste active SKU ki copy, `skus` trigger se (AD-28).
- List query do hisson mein: pehle page ke products, phir sirf unka category aur stock.
- Rating filter reviews ke saath (Phase 9).

Local measurement (100,000 products, API response, ek laptop):

| Request | Pehle | Ab |
|---|---|---|
| Price sort | 4.6 s (SKUs se compute), 1.7 s (column, ek-step query) | ~20 ms |
| Full-text search (`laptop`, 25,000 matches) | 3.1 s | 0.2–0.3 s |
| Typo search (`lapto`) | 3.8 s | 1.5 s |

**Limits:** typo search bade data pe dheema hai (25,000 rows ko rank karta hai). Har typo nahi pakadta: `phnes` ka similarity 0.44 hai, threshold 0.6. Zyada behtar search chahiye to search engine (Meilisearch/OpenSearch).

### Product detail aur categories (Phase 4 step 3)
Dono public hain (login nahi chahiye).

- `GET /api/v1/products/{slug}` → `{id, name, slug, brand, description, breadcrumb: [{name, slug}], images: [url], skus: [{id, code, name, price_paise, in_stock}]}`
- `GET /api/v1/categories` → `{items: [{name, slug, children: [...]}]}` (poora tree)

Niyam:
- Hidden product, bina active SKU wala product aur na-maujood slug: teeno ka jawab same `404`, taaki bahar se farak pata na chale.
- Sirf active SKUs, sasta pehle. Stock ki ginti nahi bhejte, sirf `in_stock`.
- Detail = 2 round trips: pehle product, phir SKUs + images + breadcrumb ek `pgx.Batch` mein. Har query apna snapshot leti hai, jo yahan theek hai kyunki stock waise bhi sirf hint hai.
- Category tree Go mein banta hai (ek hi query). Loop wali categories tree se bahar rehti hain; breadcrumb query depth 10 pe rukti hai, isliye usse gehra path upar se kat jayega.
- Zero byte ya tooti UTF-8 wala input Postgres reject karta hai. Ab app pehle hi check karke `400`/`404` deta hai (pehle `500` aata tha).

### Admin: products, SKUs, stock (Phase 4 step 4)
Sab `/api/v1/admin` ke andar: token nahi to `401`, customer ko `403`. Bearer token hai, cookie nahi, isliye CSRF check nahi chahiye.

| Endpoint | Kaam |
|----------|------|
| `POST /products` | `{name, slug, brand, description, category, tax_class}` |
| `GET /products/{id}` | hidden cheezein aur `on_hand`/`reserved` bhi |
| `PATCH /products/{id}` | jo field bheji wahi badlegi; `slug` nahi badalta |
| `POST /products/{id}/skus` | `{code, name, price_paise}`; inventory row 0 stock se banti hai |
| `PATCH /skus/{id}` | `{name, price_paise, is_active}` |
| `POST /skus/{id}/stock` | `{delta, reason}` + header `Idempotency-Key: <uuid>` |

Status codes: galat format `400`, business rule `422`, duplicate slug/code ya reused key `409`, na-maujood `404`.

Stock change ek transaction hai: inventory row lock (`FOR UPDATE`) → key pehle lagi kya → `on_hand` kabhi `reserved` se kam ya 10 lakh se zyada nahi → update + `stock_movements` row. `reason`: `restock` (sirf +) ya `adjustment` (+/-).

**Abhi nahi hai:** category/tax class/image manage karne ke API, price badlaav ka audit log, aur do admins ke ek saath edit ka detection (aakhri wala jeetta hai). Role token se padha jaata hai, to hataya gaya admin max 15 min tak kaam kar sakta hai (DB recheck Phase 9).

Migration `000009` `stock_movements` mein `request_id` (UNIQUE) aur `actor_id` jodti hai. `down` karne se ye data mit jaata hai.

### Catalog pages (Phase 4 step 5)
`/products` aur `/products/:slug`, bina login.

- **Server data TanStack Query mein:** 30 s tak cache taaza, purani request cancel, `4xx` pe retry nahi.
- **Filters URL mein** (`?q=&category=&sort=&min=&max=&in_stock=`): link share ho sakta hai, reload aur Back kaam karte hain. URL mein price rupaye mein, API ko paise mein (text se convert, float se nahi).
- **Search submit pe**, har keystroke pe nahi (typo search abhi ~1.5 s).
- "Load more" keyset cursor se. Cart button abhi nahi (cart Phase 5).

### Smoke test (Phase 4 step 6)
`docker run --rm -i --network host grafana/k6:2.4.0 run - < loadtest/smoke.js`

5 virtual users, 1 minute, 1–2 s think time: categories → list → next page → category + price sort → search → detail.

| Request | p95 | Limit |
|---------|-----|-------|
| list / next page / filtered | 6 / 3 / 6 ms | 200 ms |
| detail | 3 ms | 200 ms |
| categories | 12 ms | 200 ms |
| search (poore shabd) | 65 ms | 500 ms |

246 requests, 0 failed. **Environment:** 2027-01-01, API aur k6 ek hi machine pe (8 core, 31 GB, shared, load average 3–8), 100k seed products, commit `080b536` + uncommitted step 5–6.

**Isse kya saabit nahi hota:** capacity. Load bahut chhota hai (~4 requests/s), network nahi hai, data warm hai, aur typo search shaamil nahi. Ladder test Phase 11 mein.

Usi din typo search (`lapto`) `curl` se 0.17–0.2 s aaya, jabki pehle ~1.5 s naapa tha. Farak ki wajah abhi jaanchi nahi gayi (machine load ya cache ho sakta hai), isliye ek number pe bharosa na karein.

### Catalog caching
Catalog read-heavy hai (ek purchase ke pehle bahut saare views). Product detail aur category list Redis mein cache-aside se (details section 12). Product page pe stock sirf indicative hai ("In stock"). **Final faisla hamesha checkout pe Postgres karta hai.**

---

## 7. Cart

**Status:** Finalized (AD-07, AD-16, AD-25, AD-21).

### Problem
Cart baar baar change hota hai, guest bhi use karta hai, login ke baad doosre device pe dikhna chahiye, aur merge retry hone pe quantity galat nahi honi chahiye.

### Solution
- **Guest:** `localStorage` mein sirf `sku_id` aur `quantity`.
- **Logged-in:** cart PostgreSQL mein, server hi authoritative.
- Price har baar server se. Cart mein stock reserve **nahi** hota.

### Merge (login ke baad)
1. Client guest cart ko `pending_merge {merge_id, items}` ke roop mein freeze karta hai.
2. Server ek transaction mein: cart lock → `merge_id` pehle apply hua? (haan to kuch nahi) → `expected_version` check → har SKU `max(server, guest)` → `merge_id` save, version badhao.
3. Inactive/unknown SKU drop, limits (10 per SKU, 50 lines), aur response mein bataya jaata hai kya badla.
4. **Success ke baad hi** client pending merge clear karta hai.

`max` akela retry-safe **nahi** hai (beech mein item remove hua to retry use wapas laata), isliye `merge_id` zaroori hai. Details aur tests: [AD-21](ARCHITECTURE_DECISIONS.md#ad-21-cart-concurrency--finalized).

### Authenticated cart behaviour
- Har mutation `expected_version` bhejta hai; mismatch → `409` + current cart. Stale request naye changes overwrite nahi karti.
- Logout pe browser state clear; server cart `localStorage` mein copy nahi (shared computer).
- Checkout request mein client `expected_total_paise` bhejta hai. Server ka total alag ho (price/coupon badla) to `409`, user naya price confirm kare. Server kabhi client ka total use nahi karta, sirf compare karta hai.
- Cart items checkout pe **nahi** hatte; `PAID` hote hi order wali **usi cart line** (`line_id`) se ordered quantity ghatti hai. Remove karke dobara add ki gayi line nahi chhedi jaati.

### Alternatives

| Option | Pros | Cons |
|---|---|---|
| **localStorage (guest) + Postgres (user)** (finalized) | Simple, durable, guest ka server cost zero | Merge logic chahiye |
| Redis cart | Fast, TTL cleanup | Eviction/persistence pe cart kho sakta hai |
| Server-side guest cart | Cross-session analytics | Bot junk, cleanup |
| Merge by sum | "Dono jagah add kiya" preserve | Retry-safe banane ke liye merge ID store karna padta hai |
| Merge by `max` + `merge_id` (finalized) | Exactly once; duplicate items double nahi | Dono jagah alag add kiya to total jodta nahi |

### Production considerations
- `localStorage` data untrusted hai: server validate kare.
- Cart mein reserve nahi, warna carts banake koi poora stock block kar de.
- Cart mutations aur checkout dono cart row lock karte hain, taaki checkout ke beech item na badle.

---

## 8. Checkout and order processing

**Status:** Finalized (AD-16, AD-09, 18, 20, 23).

Ye project ka **sabse important** part hai.

### Problems
1. Double click ya network retry → do orders.
2. Do users last item ek saath → oversell.
3. Beech mein crash → stock reserve, order gayab.
4. Slow gateway → DB transaction khuli.
5. **Order commit ho gaya, gateway call se pehle API crash** → order latka, stock 15 minute blocked, koi retry nahi.

### Solution
1. **Idempotency-Key** har checkout attempt ke liye.
2. **Ek short DB transaction:** cart, price, coupon, stock, order, **payment attempt (`CREATED`)**, outbox. Sab ya kuch nahi.
3. **Gateway call transaction ke bahar.**
4. **Durable payment initiation:** attempt row hi "ye kaam baaki hai" ka record hai. API turant try karti hai; woh na kar paaye to worker karta hai (section 9).
5. **Ek user ka ek `PENDING_PAYMENT` order aur ek live payment attempt** (AD-20): purana payment confirmed closed hone tak naya checkout `409`.
6. **Reservation:** 15 minute (configurable).

### Checkout sequence

```mermaid
sequenceDiagram
    participant B as React SPA
    participant API as Order API
    participant DB as PostgreSQL
    participant G as Payment Gateway

    B->>API: POST /checkout with Idempotency-Key and expected total
    API->>DB: T1 BEGIN, claim idempotency key, unique per user
    alt key already completed
        API->>DB: ROLLBACK
        API->>DB: load current state of that order
        API-->>B: same order with current payment state
    else new key
        API->>DB: lock cart
        alt pending order exists, price changed, or no stock or coupon
            API->>DB: ROLLBACK
            API-->>B: 409 with reason
        else all good
            API->>DB: insert order and attempt CREATED
            API->>DB: redeem coupon, reserve stock in SKU order
            API->>DB: items, reservations, outbox
            API->>DB: save order ID on idempotency key, COMMIT
            API->>DB: T2 claim attempt, CREATED to INITIATING
            API->>G: create session, idempotency key = attempt ID
            G-->>API: session ID and payment URL
            API->>DB: T3 attempt AWAITING_PAYMENT
            API-->>B: order ID and payment URL
        end
    end
    B->>G: user pays on gateway page
    G->>API: signed webhook with result
    API->>DB: T4 event once, attempt SUCCEEDED, order PAID, stock consumed, outbox
    API-->>G: 200 OK
    B->>API: poll order status
    API-->>B: PAID
```

Browser ka "success" redirect proof nahi hai; proof sirf signed webhook ya gateway status check hai. Confirmation email worker outbox se bhejta hai.

Agar `T1` ke baad kahin bhi crash ya error ho, order safe hai. Client wahi key dobara bheje to usi order ka **current** state milta hai; URL abhi nahi bana to `payment: initiating`, aur client status poll karta hai.

> **Pehle draft se fix:** wahan poora response checkout transaction mein save hota tha. Lekin payment URL tab tak bana hi nahi hota, to retry pe user ko bina URL wala purana response milta. Ab key sirf `order_id` aur request hash store karti hai; response current state se banta hai.

### Order lifecycle

```mermaid
stateDiagram-v2
    [*] --> PENDING_PAYMENT: checkout committed
    PENDING_PAYMENT --> PAID: payment confirmed
    PENDING_PAYMENT --> CANCELLED: user cancels
    PENDING_PAYMENT --> EXPIRED: reservation timeout
    EXPIRED --> PAID: late success, stock and coupon re-claimed
    EXPIRED --> REFUND_PENDING: late success, cannot re-claim
    CANCELLED --> REFUND_PENDING: late success
    PAID --> PROCESSING: admin accepts
    PAID --> REFUND_PENDING: cancelled after payment
    PROCESSING --> REFUND_PENDING: cancelled before shipping
    PROCESSING --> SHIPPED
    SHIPPED --> DELIVERED
    REFUND_PENDING --> REFUNDED: gateway confirms refund
    DELIVERED --> [*]
    CANCELLED --> [*]
    EXPIRED --> [*]
    REFUNDED --> [*]
```

**Samjho:** order ek state machine hai, har transition conditional ("sirf agar abhi ye status hai"). Payment fail hona order ka state nahi; woh attempt pe record hota hai aur user expiry tak retry kar sakta hai.

### Database transaction boundaries

| Tx | Kaam (sab atomic) | Lock order | Gateway call |
|---|---|---|---|
| T1 Checkout | Order, items, coupon, reservations, attempt `CREATED`, history, outbox | idem key → cart → order → attempt → coupon → inventory | Nahi |
| T1b Retry payment | Naya attempt | order → attempt | Nahi |
| T2 Claim | Order live check, attempt → `INITIATING` + lease | order → attempt | Commit ke **baad** |
| T3 Record result | Session ID, URL, status (lease conditional) | order → attempt | Ho chuka |
| T4 Payment result | Event dedupe, capture, order, stock, cart reduce, re-claim ya refund intent | cart → order → attempt → capture → coupon → inventory | Nahi |
| T5 Expire | `EXPIRED`, stock aur coupon release | order → attempt → coupon → inventory | `expire` **pehle**, bahar |
| T6 Cancel | `CANCELLED`, release ya refund intent | order → attempt/capture → coupon → inventory | Baad mein, bahar |
| T7 Refund | Claim ya result | order → capture → refund | Bahar |
| T8 Cart update/merge | Cart items, version, merge record | cart → merge record → items | Nahi |

Rules:
1. **Transaction ke andar network call kabhi nahi.**
2. Global order: idempotency key → cart → order → attempt → capture → refund → coupon → inventory (sorted SKU ID), row locks `FOR NO KEY UPDATE`.
3. T3 ya T5 ko gateway "paid" bataye to woh khud apply nahi karte; alag T4 chalti hai (warna cart lock order ke baad lena padta).
4. Deadlock ho **sakta** hai. `40P01`/`40001` pe poora transaction `BEGIN` se, maximum 3 attempts, phir error.
5. Webhook dedupe aur uska processing **same** transaction mein.

Poora audit aur tests: [AD-23](ARCHITECTURE_DECISIONS.md#ad-23-transaction-boundaries-aur-lock-order-audit--finalized).

### Alternatives

| Approach | Pros | Cons |
|---|---|---|
| **Sync reserve + durable async payment** (finalized) | Stock ka turant jawab, crash-safe | States aur worker zyada |
| Sab synchronous | Simple | Slow gateway sab rok deta hai; crash pe koi record nahi |
| Poora checkout queue mein | Spikes smooth | UX complex |
| Saga (microservices) | Cross-service consistency | Abhi zaroorat nahi |

### Production considerations
- Same key + alag request body = `422` error.
- Keys 24 ghante baad cleanup.
- Order items mein price, name, tax, discount ka snapshot.
- Har status change ki history.
- Coupon limit bhi conditional update; expire/cancel pe use wapas.
- "Ek pending order" rule ka UX: UI "aapka ek order payment pending hai: pay karo ya cancel karo" dikhaye.

---

## 9. Payment processing

**Status:** Finalized (AD-10, 18, 22).

### Problem
Gateway external hai: slow, timeout, duplicate ya late webhook. Aur hamara apna process kabhi bhi crash ho sakta hai. Do systems (hamara DB aur gateway) ko ek transaction mein nahi baandh sakte.

### Solution: durable intent + idempotent calls + reconciliation

Teen ideas:
1. **Pehle likho, phir call karo.** Attempt row order ke saath commit hoti hai (amount, currency, attempt ID, `next_action_at`).
2. **Har retry same key se.** Gateway idempotency key = attempt ID.
3. **Shak ho to poochho.** Gateway hi batata hai ki paisa gaya ya nahi.

### Payment attempt states

```mermaid
stateDiagram-v2
    [*] --> CREATED: saved with the order
    CREATED --> INITIATING: claimed with lease
    CREATED --> CANCELLED: order closed, never sent
    INITIATING --> AWAITING_PAYMENT: session saved
    INITIATING --> UNKNOWN: timeout or lease expired
    INITIATING --> CLOSING: rejected or closed
    UNKNOWN --> INITIATING: same key, order still pending
    UNKNOWN --> AWAITING_PAYMENT: gateway says open
    UNKNOWN --> PROCESSING: gateway says processing
    UNKNOWN --> CLOSING: order over or declined
    AWAITING_PAYMENT --> PROCESSING: payment started
    AWAITING_PAYMENT --> CLOSING: declined, cancelled or expiry due
    PROCESSING --> CLOSING: declined
    CLOSING --> FAILED: closure confirmed after decline
    CLOSING --> EXPIRED: closure confirmed after expiry or cancel
    INITIATING --> SUCCEEDED: paid
    UNKNOWN --> SUCCEEDED: paid
    AWAITING_PAYMENT --> SUCCEEDED: paid
    PROCESSING --> SUCCEEDED: paid
    CLOSING --> SUCCEEDED: was already paid
    SUCCEEDED --> [*]
    FAILED --> [*]
    EXPIRED --> [*]
    CANCELLED --> [*]
```

**Samjho:**
- `FAILED`, `EXPIRED`, `CANCELLED` ka matlab: is attempt se paisa **kabhi nahi** katega. Isliye `FAILED`/`EXPIRED` sirf gateway ke `expire` → `CLOSED_UNPAID` ke baad; tab tak `CLOSING`.
- Baaki sab states non-terminal hain: jab tak koi attempt inme hai, us user ka naya attempt nahi.
- Gateway contract toot kar terminal attempt pe capture aaye to anomaly: capture record hota hai aur order ki haalat ke hisaab se apply ya refund.

Refund alag record hai: `REQUESTED → SUBMITTING → PENDING → SUCCEEDED / FAILED` (aur `UNKNOWN`; orphan capture ke liye `HELD`).

### Worker recovery

```mermaid
sequenceDiagram
    participant API as Order API
    participant DB as PostgreSQL
    participant W as Worker
    participant G as Payment Gateway

    API->>DB: T1 commit order and attempt CREATED
    Note over API: API crashes here
    W->>DB: find due attempts without locking
    W->>DB: lock order then attempt, set INITIATING with lease, commit
    W->>G: create session, key = attempt ID
    alt clear answer
        G-->>W: session, same one if already created
        W->>DB: AWAITING_PAYMENT if lease still ours
    else timeout
        W->>DB: UNKNOWN with next retry time
        W->>G: later, get status by attempt ID
    end
```

### Har crash point pe kya hota hai

| Kahan toota | Recovery |
|---|---|
| T1 commit se pehle | Sab rollback. Client same key se retry |
| T1 ke baad, call se pehle | Attempt `CREATED`; worker uthata hai |
| Claim ke baad, call ke dauran | Lease expire → `UNKNOWN` → same key se retry |
| Gateway ne session bana diya, T3 se pehle crash | Same key se retry → gateway **wahi** session lautata hai |
| T3 ke baad, browser ko response nahi | Client same Idempotency-Key se retry ya poll |
| Webhook kho gaya | Reconciliation status poochta hai |
| Webhook processing ke beech crash | T4 rollback; gateway webhook dobara bhejta hai, warna reconciliation |

### Retry aur lease
- Worker har kuch second mein due attempts uthata hai; API ka inline try fast path hai, correctness worker pe tika hai.
- Exponential backoff + jitter (jaise 5s, 15s, 45s, phir 60s), reservation expiry tak.
- Lease (jaise 60s) gateway timeout (jaise 10s) se lambi. Phir bhi do workers ne call kar di to idempotency key bachati hai; T3 ka conditional update purane worker ka result reject karta hai.
- Reservation mein 2 minute se kam bache to naya session create nahi karte.

### Gateway contract (fake gateway aise banega)
- `create(reference, amount, currency, not_after)` atomic aur idempotent: ek reference = maximum ek session; alag data → conflict; `not_after` ke baad payable session kabhi nahi.
- `expire(reference)` atomic: session na ho to tombstone.
- `pay` sirf `OPEN` session pe aur `not_after` se pehle (`OPEN → PROCESSING`); `settle` se `PAID`/`DECLINED`; ek reference pe maximum ek capture. `expire` `PAID`/`PROCESSING` ko kabhi nahi badalta.
- Status lookup reference se; `refund(capture_id, refund_key, amount)`.
- Idempotency keys aur tombstones hamari retry window se zyada din.
- Testing hooks: delay, timeout-after-create, downtime, duplicate webhook, late success, double capture.

**`create`, `pay`, `settle`, `expire`:** sab ek hi reference record pe lock lete hain, isliye ek ke baad ek chalte hain. `create` vs `expire`:

| Pehle lock | `create` ko | `expire` ko | Ant mein |
|---|---|---|---|
| `create` | `OPEN` (ya `not_after` nikla ho to `CLOSED`) | `CLOSED_UNPAID` | `CLOSED` |
| `expire` | `CLOSED` (tombstone) | `CLOSED_UNPAID` | `CLOSED` |

- Delayed `create` payable session nahi bana sakta: `not_after` ke baad `create` aur `pay` dono reject.
- Gateway unavailable → attempt `UNKNOWN`, retry; hard limit pe stock release.
- Ye guarantees **fake gateway** ki hain. Real gateway de, ye verify karna padega.

State × operation table, deterministic tests (D1–D16), persistence aur limitation: [AD-08](ARCHITECTURE_DECISIONS.md#ad-08-inventory-reservation-aur-expiry--finalized).

### Duplicate session aur duplicate charge se bachav
| Layer | Guard |
|---|---|
| Order | Idempotency-Key + ek pending order aur ek live attempt per user |
| Attempt | DB constraint: ek order aur ek user ka ek hi non-terminal attempt |
| Gateway | Idempotency key = attempt ID |
| Retry payment (user) | Naya attempt sirf jab pichle sab confirmed closed hon (`FAILED`/`EXPIRED`/`CANCELLED`). `CLOSING`, `UNKNOWN`, `PROCESSING` pe nahi |
| Webhook | Signature, unique event ID, amount aur currency match |
| Safety net | Har capture ka record; extra capture `SURPLUS` + apna refund. `PAID` order nahi badalta |

**Honest baat:** distributed systems mein duplicate charge ko 100% "prevent" karne ki guarantee hum akele nahi de sakte; ye gateway ke behaviour pe bhi depend karta hai. Hum chance bahut kam karte hain, **detect** karte hain aur **refund** karte hain.

### Reconciliation (uncertain outcomes)
- **Har minute:** `INITIATING` (lease expired), `UNKNOWN`, `PROCESSING`, `CLOSING` aur purane `AWAITING_PAYMENT` attempts.
- **"Not found" ka matlab turant failure nahi:** pehli create request abhi raaste mein ho sakti hai. Time bacha ho to same key se create; warna gateway se session `expire`/block confirm karke hi attempt band.
- **Daily:** gateway ki transaction list vs hamara DB, taaki koi paisa bina record ke na rahe.
- Refunds bhi isi pattern pe (states aur rules: [AD-22](ARCHITECTURE_DECISIONS.md#ad-22-late-payment-webhooks-aur-refunds--finalized)). Confirmed failure ya bahut der uncertain → `NEEDS_ATTENTION` + alert.

### Webhook security
HMAC signature (timestamp ke saath, constant-time compare), purane timestamp reject, raw body pe verify. Out-of-order events possible, isliye state rules order pe depend nahi karte.

**Key rule:** timeout ka matlab failure nahi, "pata nahi".

### Alternatives (payment initiation)

| Option | Pros | Cons |
|---|---|---|
| Sirf request ke andar call | Sabse simple | Crash pe order latka, koi retry nahi |
| Commit se pehle gateway call | Order hamesha session ke saath | Transaction khuli; rollback pe orphan session |
| Sirf outbox/worker se initiate | Ek hi code path | User ko URL ke liye hamesha wait/poll |
| **Attempt row + inline try + worker** (finalized) | Fast aur crash-safe | Lease aur states handle karne padte hain |
| Workflow engine (Temporal) | Retries built-in | Naya heavy infra, seekhne wala hissa chhup jaata hai |

### Production considerations
- Card data hamare server pe kabhi nahi (PCI DSS).
- Real gateway lagane se pehle verify karo ki woh idempotency keys aur reference lookup support karta hai, aur keys kitne din rakhta hai. Na kare to ye design badlega.
- Alerts: 5 minute se purana `UNKNOWN`, `NEEDS_ATTENTION` refunds, worker heartbeat band.
- Logs mein secrets/PII mask.

---

## 10. Inventory management

**Status:** Finalized (AD-08, 22).

### Problem: race condition
Stock = 1. Request A aur B dono padhte hain "1 available", dono order bana dete hain. Ye **check-then-act** bug hai. Laravel mein bhi yahi hota hai:

```php
if ($product->stock >= $qty) {          // dono yahan pass ho sakte hain
    $product->decrement('stock', $qty);
}
```

### Solution
SKU ke liye do numbers: `on_hand` (bechne layak total) aur `reserved` (pending orders ke liye held). `available = on_hand - reserved`.

Check aur update **ek hi statement** mein (illustration):

```sql
UPDATE inventory
SET reserved = reserved + $qty
WHERE sku_id = $sku AND on_hand - reserved >= $qty;
-- 0 rows updated = out of stock
```

PostgreSQL row lock leta hai; doosra transaction wait karta hai aur phir condition ko **naye** values pe dobara check karta hai (default `READ COMMITTED` mein). Isliye oversell nahi hota. Upar se DB `CHECK` constraint (`reserved >= 0 AND reserved <= on_hand`) last safety net.

### Inventory reservation flow

```mermaid
flowchart TD
    A["Checkout request"] --> B["Sort items by SKU ID"]
    B --> C{"Conditional update reserves every SKU?"}
    C -->|No| D["Rollback all, tell user out of stock"]
    C -->|Yes| E["Reservation ACTIVE, expires in 15 minutes"]
    E --> F{"What happens first?"}
    F -->|Payment success| G["CONSUMED: on_hand and reserved both decrease"]
    F -->|User cancels| H["RELEASED: reserved decreases"]
    F -->|Time over| I{"Gateway call possibly made?"}
    I -->|No| K["EXPIRED: reserved decreases"]
    I -->|Yes| J["Ask gateway to expire the session"]
    J --> L{"Gateway answer"}
    L -->|Closed, not paid| K
    L -->|Already paid| G
    L -->|Unclear| M{"Hard limit crossed?"}
    M -->|No| J
    M -->|Yes| K
```

### Diagram samjho
- Items ko **sorted SKU ID** order mein lock karte hain taaki deadlock ka risk kam ho (zero nahi; retry phir bhi chahiye).
- Ek bhi item na mile to poora rollback.
- Reservation movie seat "hold" jaisa hai.
- Expiry pe pehle gateway ka darwaza band karte hain, phir stock chhodte hain.

### Reservation expiry aur late payment rules

| Rule | Value / behaviour |
|---|---|
| Duration | 15 minute (**finalized**), config se badal sakte hain. `expires_at` row mein store, config change purane orders pe asar nahi |
| Retry payment | Expiry **aage nahi badhti**, warna koi stock hamesha hold kare |
| Hard limit | Gateway jawab na de to expiry + 10 minute pe stock release; attempt `UNKNOWN` rehta hai aur reconcile hota hai (finalized) |
| Late success, order `EXPIRED` | Atomic re-claim: stock **aur** coupon mile, 30 minute ke andar, aur user ka naya order na ho to `PAID` (purana price); warna full refund |
| Late success, order `CANCELLED` | Hamesha full refund |
| Expiry vs webhook race | Dono pehle order row lock karte hain; jo pehle aaya woh jeeta, doosra naya status dekhkar apna rule lagata hai |

Exact sequence, constraints aur tests: [AD-08](ARCHITECTURE_DECISIONS.md#ad-08-inventory-reservation-aur-expiry--finalized).

Expiry worker band ho to stock atka rehta hai, isliye kai workers safe hain (`FOR NO KEY UPDATE SKIP LOCKED`) aur heartbeat monitor hoga.

### Alternatives

| Approach | Pros | Cons |
|---|---|---|
| **Atomic conditional update** (finalized) | Simple, fast, short lock | Complex multi-step logic fit nahi hota |
| `SELECT ... FOR UPDATE` (pessimistic) | Read ke baad complex logic possible | Lock zyada der, deadlock risk |
| Optimistic locking (`version` column) | Lock wait nahi | Hot item pe bahut retries |
| `SERIALIZABLE` isolation | DB khud conflicts pakadta hai | Retry logic mandatory |
| Redis distributed lock | DB ke bahar coordination | Expiry/failover edge cases, akela safety guarantee nahi |
| Redis stock counter (Lua) | Flash sale mein bahut fast | Redis aur Postgres sync rakhna mushkil |

Hum pehle galat (naive) version bhi likhenge, k6 se oversell **reproduce** karenge, phir fix karenge. Aise hi concept pakka hota hai.

### Production considerations
- **Hot row:** flash sale mein ek SKU row pe sab line mein lagte hain. Isliye transaction bahut chhoti rakho; aage queueing ya stock buckets.
- **Stock movement ledger:** har change ka record (restock, sale, cancel, adjustment) taaki audit ho sake.
- Admin stock update bhi delta se (`+50`), purani value overwrite karke nahi.
- Paid order cancel hone pe restock explicit step hai.
- Invariant check job: `reserved` = active reservations ka sum?

---

## 11. PostgreSQL design concepts

**Status:** Finalized (AD-15, AD-19).

Abhi schema nahi, sirf principles.

### Entities by module

| Module | Main entities |
|---|---|
| auth | users, refresh tokens |
| catalog | categories, products, SKUs, images |
| cart | carts, cart items |
| inventory | inventory levels, reservations, stock movements |
| order | orders, order items, status history, idempotency keys, addresses |
| payment | payment attempts (initiation state, lease), captures, webhook events, refunds |
| coupon | coupons, redemptions |
| review | reviews |
| shared | outbox events |

### Decision: PostgreSQL as single source of truth
- **Problem:** Orders, paisa aur stock mein consistency chahiye.
- **Solution:** Ek PostgreSQL database, ACID transactions.
- **Alternatives:** MySQL (bilkul capable, aapko familiar; Postgres ke partial indexes, FTS, `SKIP LOCKED`, `JSONB` seekhne layak). MongoDB (flexible schema, par hamara data relational hai). Database per service (microservices ke liye, abhi nahi).
- **Production notes:** Automated backups **aur restore test**. Bina test kiya backup, backup nahi.

### Design principles
- **Normalize first**, denormalize sirf measured need pe (jaise product pe `average_rating`).
- **Snapshots** orders mein (ye intentional duplication hai).
- **Money integer paise mein** (details neeche).
- **Time** `timestamptz`, UTC.
- **IDs (AD-27, finalized):** UUIDv7, Postgres 18 ke `uuidv7()` se. Guess karna mushkil aur time-ordered isliye index friendly; par 16 bytes, aur ID se banne ka time pata chalta hai. Authorization ka replacement nahi.
- **Constraints DB mein:** `NOT NULL`, `UNIQUE`, `CHECK`, foreign keys. App code mein bug ho to bhi data sahi.

### Schema: auth (migration `000002_auth`)

```mermaid
erDiagram
    users ||--o{ token_families : "logins"
    token_families ||--o{ refresh_tokens : "rotations"
    refresh_tokens |o--o| refresh_tokens : "parent of"
    users {
        uuid id PK
        text email "unique on lower(email)"
        text password_hash
        text role "customer or admin"
        timestamptz disabled_at
    }
    token_families {
        uuid id PK
        uuid user_id FK
        timestamptz absolute_expires_at
        timestamptz revoked_at
    }
    refresh_tokens {
        uuid id PK
        uuid family_id FK
        bytea token_hash UK
        uuid parent_id FK "unique"
        text status "active or rotated"
        timestamptz rotated_at
        timestamptz expires_at
    }
```

- Ek family mein ek hi `active` token (partial unique index). Isliye rotation mein **pehle** purana `rotated`, **phir** naya insert.
- Parent usi family ka hona chahiye (composite foreign key).
- Revocation family pe hai (`revoked_at`), token pe nahi.

Migrations golang-migrate se. Constraint tests: `backend/db/tests/`.

### Schema: catalog (migration `000003_catalog`)

```mermaid
erDiagram
    categories |o--o{ categories : "parent of"
    categories ||--o{ products : has
    tax_classes ||--o{ products : "taxes"
    tax_classes ||--o{ tax_rates : "rates over time"
    products ||--o{ skus : variants
    products ||--o{ product_images : images
    tax_rates {
        uuid tax_class_id FK
        int rate_bps "0 to 10000"
        timestamptz effective_from
        timestamptz effective_to "null means current"
    }
    skus {
        uuid product_id FK
        text code UK
        bigint price_paise "GST inclusive"
        boolean is_active
    }
```

- Tax rate periods overlap nahi ho sakte (`EXCLUDE USING gist`), adjacent allowed.
- Product aur SKU delete ke bajaye `is_active = false`.
- Category mein lamba cycle (A → B → A) database nahi rokta; app code check karega.
- Search indexes (FTS, `pg_trgm`) Phase 4 mein.

### Schema: cart aur inventory (migration `000004_cart_inventory`)

```mermaid
erDiagram
    skus ||--o| inventory : stock
    inventory ||--o{ stock_movements : history
    users ||--o| carts : owns
    carts ||--o{ cart_items : lines
    skus ||--o{ cart_items : "in"
    users ||--o{ cart_merges : applied
    inventory {
        uuid sku_id PK
        int on_hand
        int reserved "0 to on_hand"
    }
    carts {
        uuid user_id UK
        bigint version
    }
    cart_items {
        uuid id PK "line_id"
        uuid sku_id FK "unique per cart"
        int quantity "1 to 1000"
    }
    cart_merges {
        uuid user_id PK
        uuid merge_id PK
        bytea items_hash
    }
```

- `reservations` orders ke saath banegi, kyunki usse `order_id` chahiye.
- Cart row registration pe banegi aur delete nahi hogi (AD-23); ye Phase 3 ke register code ki zimmedari hai.
- Demo: `backend/db/tests/oversell_demo.sh` dikhata hai ki conditional update last item do logon ko nahi deta.

### Schema: orders aur payments (migration `000005_orders_payments`)

```mermaid
erDiagram
    users ||--o{ addresses : saves
    users ||--o{ orders : places
    users ||--o{ checkout_keys : sends
    orders ||--o{ order_items : contains
    orders ||--o{ order_status_history : history
    order_items ||--o| reservations : holds
    orders ||--o{ payment_attempts : "paid by"
    payment_attempts ||--o{ payment_captures : "money taken"
    payment_captures ||--o{ refunds : "returned by"
    orders {
        uuid user_id FK
        text status
        bigint total_paise
        jsonb shipping_address "snapshot"
        timestamptz expires_at
    }
    payment_attempts {
        uuid id PK "gateway reference"
        text status
        timestamptz next_action_at
    }
    payment_captures {
        text capture_id UK "with provider"
        text disposition
    }
```

`webhook_events` bina foreign key ke alag table hai.

| Database khud rokta hai | App code ki zimmedari |
|---|---|
| Ek user ka ek pending order aur ek live attempt | Status transitions (conditional `UPDATE`) |
| Ek order pe ek `APPLIED` capture, ek open refund, sirf full refund | Order total = items ka sum (invariant job bhi) |
| Line ka money math, same order ka stock do baar consume nahi | Attempt amount = order total |

Saved addresses `addresses` mein; order apni copy `jsonb` mein rakhta hai. Fake gateway ka schema Phase 7 mein.

### Schema: coupons, reviews, outbox (migration `000006_coupons_reviews_outbox`)

```mermaid
erDiagram
    coupons ||--o{ coupon_redemptions : used
    orders ||--o| coupon_redemptions : "at most one"
    products ||--o{ reviews : has
    users ||--o{ reviews : writes
    coupons {
        text code "unique on lower(code)"
        text kind "FLAT or PERCENT"
        int used_count "0 to max_uses"
    }
    outbox_events {
        text event_type
        uuid aggregate_id
        jsonb payload
        timestamptz processed_at
        timestamptz failed_at
    }
```

- Ek order pe ek hi coupon (`UNIQUE (order_id)`).
- Per-user coupon limit aur "sirf buyer review kare" abhi design mein nahi; Phase 9 mein decide.
- `average_rating` abhi store nahi (measure karke).
- `outbox_events` bina foreign key; worker sirf unfinished rows padhta hai (partial index).

### Migration checks aur rollback

`bash backend/db/check.sh` ek temporary database pe `up`, constraint tests, schema review, `down -all`, `up` chalata hai aur schema compare karta hai. CI mein yahi script `database` job hai.

| `down` | Kya khota hai |
|---|---|
| `000001` | Sirf extension; koi data nahi |
| `000002`–`000006` | Us migration ki tables ki **saari rows**; `up` sirf khali tables wapas laata hai |
| `000005` | Upar ke saath `stock_movements.order_id` column ka data bhi |

Production mein galti ho to aam tareeka nayi "forward fix" migration hai, `down` nahi.

### Connection pool aur health checks

- `pgxpool`, max connections `DB_MAX_CONNS` (default 10, 1 se 100). Startup pe ping; fail ho to app start nahi hota.
- Saare instances ka pool mila kar Postgres ke `max_connections` se kam rehna chahiye.
- `GET /healthz` (liveness): process zinda hai? Database check **nahi** karta.
- `GET /readyz` (readiness): database ping 2s mein; fail pe `503`, detail sirf log mein.

### Money: INR, paise, tax, rounding

**Problem:** float mein `0.1 + 0.2 != 0.3`. Paise ka fark reconciliation tod deta hai.

**Finalized (AD-15):** currency INR, har amount integer paise (₹1 = 100 paise). Go mein `int64`, DB mein `BIGINT`, API fields `_paise` suffix ke saath. React sirf display ke waqt format kare (`en-IN`). Admin input "499.99" ko string se parse karo, float × 100 se nahi.

**Finalized (AD-19):**

| Rule | Choice |
|---|---|
| Catalog price | GST-inclusive (MRP style) |
| Tax rate | Configurable tax class, effective dates ke saath; basis points (18% = `1800`) |
| Line tax | `gross × rate ÷ (10000 + rate)`, half-up, integer math; taxable = gross − tax |
| Rounding level | Har order line pe ek baar; order total = lines ka sum |
| Discount | Tax nikalne se **pehle**; percentage discount neeche round; lines mein proportionally baanto, bache paise largest remainder wali line ko |
| Minimum payable | ₹1; coupon total ko isse neeche nahi le ja sakta |
| Refund | Abhi sirf full order refund, stored amount se (dobara calculate nahi) |
| Shipping fee | Abhi nahi (free) |

Worked example (rates sirf illustration), ₹100 flat coupon:

| Line | Gross | Discount | Net payable | GST included | Taxable |
|---|---|---|---|---|---|
| 2 × ₹499 @ 5% | 99800 | 4345 | 95455 | 4545 | 90910 |
| 1 × ₹1299 @ 18% | 129900 | 5655 | 124245 | 18953 | 105292 |
| **Total** | 229700 | 10000 | **219700** (₹2,197.00) | 23498 | 196202 |

- **Alternatives:** tax-exclusive prices (B2B mein common, par checkout pe price "badh" jaata hai); order level rounding (lines ka sum mismatch ho sakta hai); `NUMERIC` type (exact hai, par Go mein handling bhaari).
- Limits (price, quantity, subtotal), `int64` overflow protection, `btree_gist`, rounding examples aur tests: [AD-19](ARCHITECTURE_DECISIONS.md#ad-19-gst-inclusive-pricing-aur-rounding--finalized).
- **Production note:** ye learning simplification hai, production GST compliance nahi, tax advice nahi. Real invoicing mein HSN-wise rates, CGST/SGST/IGST split aur invoice rules accountant se verify karne honge.

### Indexing basics

| Index | Kab |
|---|---|
| B-tree | `=`, range, sorting (default) |
| Composite | Multiple columns saath filter; column order matter karta hai |
| Partial | Sirf kuch rows, jaise active reservations by expiry |
| GIN | Full-text search, `JSONB` |

Index reads tez karta hai par writes slow. Har index ko `EXPLAIN ANALYZE` se justify karenge. Foreign key columns pe Postgres index **khud nahi** banata (MySQL InnoDB se alag).

### Concurrency concepts
- **MVCC:** readers writers ko block nahi karte.
- **Isolation levels:** default `READ COMMITTED`; kya guarantee nahi karta, ye practically dekhenge.
- **Locks aur deadlocks**, short transactions.
- **Connection pooling:** har Postgres connection ek process hai. `pgxpool` se limited connections share karo.
- **Baad mein:** read replicas (replication lag ka dhyan), partitioning (bahut bade tables), PgBouncer.

---

## 12. Redis use cases

**Status:** Finalized (AD-11).

| Use case | Phase | Key idea |
|---|---|---|
| Product/category cache | Core | Cache-aside + TTL |
| Rate limiting | Core | Atomic counters/token bucket |
| Stampede protection | Core | Ek hi request DB se rebuild kare |
| Flash sale stock gate | Advanced experiment | Postgres ke aage filter |

**Jo Redis mein nahi rakhenge:** orders, payments, asli stock, idempotency records, refresh tokens. Ye durable aur transactional chahiye.

### Decision: Cache-aside
- **Problem:** Same product baar baar DB se padhna wasteful.
- **Solution:** Pehle Redis dekho; miss pe DB se padho, Redis mein TTL ke saath daalo. Update pe DB commit ke **baad** cache key delete.

| Strategy | Pros | Cons |
|---|---|---|
| **Cache-aside** (finalized) | Simple, Redis down to bhi chalta hai | Thoda stale data possible |
| Write-through | Cache fresh | Har write slow, unused data bhi cache |
| Write-behind | Writes bahut fast | Data loss risk |
| No cache | Zero invalidation bugs | DB pe load |

### Production considerations
- **Stampede:** popular key expire ho aur 1000 requests DB pe toot padein. Fix: `singleflight` (Go), TTL jitter.
- **Penetration:** non-existent IDs baar baar. Fix: chhota negative cache.
- **Invalidation** kabhi fail ho sakta hai, TTL safety net hai.
- **Redis down:** short timeout, DB fallback. Dhyan rahe, achanak poora load DB pe aayega.
- `maxmemory` aur eviction policy set karo; `KEYS *` production mein nahi.
- Pehle **measure**, phir cache. Before/after k6 numbers compare karenge.

---

## 13. High concurrency

**Status:** Finalized (AD-17).

### Pehle terms samjho
"10,000 concurrent" ke teen alag matlab ho sakte hain:

- **Concurrent users:** site pe 10,000 log, har koi ~10 second mein ek request → ~1,000 requests/sec.
- **Requests per second (RPS):** throughput.
- **In-flight requests:** ek hi moment pe process ho rahi. Little's Law: `in-flight = RPS × latency`. 10,000 in-flight at 100 ms = 100,000 RPS, jo bahut alag level hai.

**Finalized (AD-17):** k6 se dheere dheere badhayenge, realistic think time ke saath.

| Step | Virtual users | Approx. RPS (~10s think time) |
|---|---|---|
| 1 | 100 | ~10 |
| 2 | 500 | ~50 |
| 3 | 1,000 | ~100 |
| 4 | 5,000 | ~500 |
| 5 | 10,000 | ~1,000 |

RPS rough estimate hai: har user ~10 second mein **ek** request maana hai. Agar page load pe kai API calls hon to RPS usi ratio mein badhega.

Har step pe p95/p99 aur error targets pass hon tabhi agla step. **Checkout spike test alag:** bahut users ek hi limited-stock SKU pe achanak; pass tab jab oversell = 0, duplicate orders = 0, aur normal operation mein duplicate captures = 0 (inject kiya duplicate detect hokar auto refund initiate ho; pending/failed refund pe alert). Har run ka environment record hoga: [roadmap Phase 11](LEARNING_ROADMAP.md#phase-11-load-test-environment-record).

### Problem
Bottleneck aksar Go nahi, **database** hota hai. Goroutine bahut sasta hai (PHP-FPM worker ke mukable), par DB connections limited hain.

### Solution: layers
1. **Static files** proxy/CDN se, Go tak aaye hi nahi.
2. **Stateless API:** multiple containers, state Postgres/Redis mein.
3. **Cache** reads ke liye.
4. **Bounded DB pool** (jaise 20-50 per instance, test karke tune). Zyada connections = zyada contention, faster nahi.
5. **Timeouts everywhere:** server, context, DB, external calls.
6. **Backpressure / load shedding:** queue bhar jaaye to jaldi `503`, latkao mat.
7. **Async:** email jaise kaam request ke bahar.
8. **Short transactions**, sahi indexes, no N+1.
9. **Graceful shutdown:** deploy pe chal rahi requests poori hon.

### Alternatives

| Approach | Pros | Cons |
|---|---|---|
| Vertical scaling (bada server) | Easy, koi code change nahi | Limit aur single point of failure |
| **Horizontal stateless API** (finalized) | Scale aur redundancy | Load balancer chahiye, DB phir bhi shared |
| Auto-scaling (Kubernetes/cloud) | Spikes handle | Complexity, cost |
| DB sharding | Write scale | Bahut complex, hume zaroorat nahi |

### Production considerations
- Measure → bottleneck dhoondo → fix → dobara measure. Guess nahi.
- p50 nahi, **p95/p99** dekho.
- Load generator aur app same laptop pe ho to numbers misleading.
- Goroutine leaks aur unbounded goroutines se bacho.
- OS limits (file descriptors) bhi check karo.
- Single server pe API replicas CPU scale karte hain, par machine fail hone se nahi bachate.

---

## 14. Rate limiting

**Status:** Finalized (AD-12).

### Problem
Bots, brute-force login, scraping, ya ek buggy client poora system slow kar de.

### Solution
Go middleware + Redis **token bucket**. Bucket mein tokens fix rate se bharte hain; har request ek token leti hai; khali to `429` + `Retry-After`. Check-and-update atomic ho isliye Lua script. Redis mein isliye kyunki kai API instances ko same count dikhna chahiye.

Starting limits (test ke baad tune):

| Endpoint | Key | Limit idea |
|---|---|---|
| Login/register | IP + email | ~5 per minute |
| Search | IP or user | ~60 per minute |
| Browse | IP | ~300 per minute |
| Checkout | User | ~10 per minute |
| Webhook | Signature verify | Generous, genuine retries block na hon |

### Alternatives

| Algorithm | Pros | Cons |
|---|---|---|
| Fixed window | Bahut simple | Window boundary pe 2x burst |
| Sliding window log | Accurate | Memory heavy |
| Sliding window counter | Accurate enough, sasta | Approximate |
| **Token bucket** (finalized) | Controlled burst allow | Thoda zyada logic |
| Leaky bucket | Smooth output | Burst friendly nahi |

Jagah ke alternatives: in-memory limiter (fast, par har instance ka apna count), proxy level (Nginx mein built-in hai; Caddy mein plugin chahiye), CDN/WAF (production mein DDoS ke liye best).

### Production considerations
- Client IP: `X-Forwarded-For` sirf apne trusted proxy se maano, warna spoof ho sakta hai.
- Office/mobile network mein kai users ek IP share karte hain.
- Redis down: browsing fail-open; login pe in-memory fallback limiter.
- Load test ke time limits configurable hone chahiye, warna k6 sirf 429 test karega.
- Rate limiting DDoS ka poora solution nahi.

---

## 15. Kafka's future role

**Status:** Finalized (AD-13).

### Problem
Order paid hone ke baad kai kaam: email, analytics, search update, notifications. Sab request mein karein to slow aur fragile.

Ek subtle problem, **dual write:** DB commit ho gaya par message publish fail → event kho gaya.

### Solution
- **Ab:** **Transactional outbox.** Order ke saath usi transaction mein `outbox` row. Worker outbox padhke handlers chalata hai.
- **Baad mein:** Worker wahi events Kafka pe publish karega; consumers: notification, analytics, search indexer.

Events: `OrderCreated`, `PaymentSucceeded`, `OrderExpired`, `ProductUpdated`.

### Alternatives

| Option | Pros | Cons |
|---|---|---|
| **Postgres outbox + worker** (finalized for now) | No extra infra, reliable | Polling, limited fan-out |
| Redis Streams | Light, consumer groups | Durability config pe depend |
| RabbitMQ | Task queues, routing, retries | Replay natural nahi |
| Kafka | High throughput, replay, multiple consumers | Operationally heavy |
| Goroutine fire-and-forget | 1 line | Crash pe kaam gayab |

### Production considerations
- Delivery **at-least-once** hai, isliye consumers **idempotent** hone chahiye.
- Ordering sirf ek partition mein; key = order ID.
- Retry with backoff, phir dead-letter queue.
- Event schema versioning; consumer lag monitor.
- **Stock reservation Kafka pe nahi:** user ko turant haan/naa chahiye.
- Honest baat: is app ko Kafka ki *zaroorat* nahi hai. Hum seekhne ke liye add karenge.

---

## 16. Docker and deployment

**Status:** Finalized (AD-14, AD-26).

### Problem
"Mere machine pe chalta hai" wali problem, aur manual deploy mein galtiyan.

### Solution

**Local:** Docker Compose services: `proxy`, `api`, `worker`, `fake-gateway`, `postgres`, `redis`, baad mein `otel-collector` + UI aur `kafka`.

**Images:** multi-stage build (Go compile ek stage mein, final image mein sirf binary, non-root user). React build ki static files proxy serve karta hai.

**CI/CD:**

```mermaid
flowchart LR
    A["Push or Pull Request"] --> B["Lint and tests"]
    B --> C["Build Docker images"]
    C --> D["Push to registry, tag with commit SHA"]
    D --> E["Run DB migrations"]
    E --> F["Deploy to server"]
    F --> G["Health check, rollback if failed"]
```

PR pe sirf test/build hoga; push/deploy steps sirf main branch pe.

**Finalized (AD-14):** shuruaat Ubuntu pe local Docker Compose se. VPS provider Phase 12 mein choose karenge; tab tak CI sirf test aur build karega, deploy steps baad mein.

**Production (baad mein):** ek Linux VM, Docker Compose, Caddy auto HTTPS.

**Observability:** OpenTelemetry se traces aur metrics, structured logs with request ID. OTel sirf data collect/export karta hai; dekhne ke liye backend chahiye (jaise Prometheus, Grafana, Jaeger).

### Alternatives

| Option | Pros | Cons |
|---|---|---|
| **Single VM + Compose** (finalized) | Sasta, poora control, fundamentals seekhte ho | Single point of failure |
| PaaS (Render, Fly.io, Railway) | Bahut easy | Internals chhup jaate hain |
| Managed cloud (ECS + RDS + ElastiCache) | Production grade, backups/failover | Cost, cloud-specific learning |
| Kubernetes | Auto healing, scaling, rolling deploys | Is stage pe over-engineering |

### Production considerations
- Secrets git mein nahi (GitHub Secrets / server env).
- DB aur Redis ports public internet pe expose nahi.
- **Migrations backward compatible** (expand → deploy → contract), taaki rollback possible ho.
- Liveness aur readiness endpoints, graceful shutdown.
- Single API container replace karte waqt thoda downtime hoga; zero-downtime ke liye do instances aur rolling switch.
- Volumes + off-server backups; log rotation.
- Load test apne hi server pe, aur provider ki policy check karke.

---

## 17. Decisions and remaining risks

Saare decisions, unka status aur changes: [ARCHITECTURE_DECISIONS.md](ARCHITECTURE_DECISIONS.md).

### Remaining risks

| # | Risk | Mitigation | Kya bacha rehta hai |
|---|---|---|---|
| R1 | Real gateway hamare fake jaisa idempotency/lookup support na kare | Adopt karne se pehle verify | Design change ho sakta hai |
| R2 | Gateway bug se double charge | Guards + reconciliation + auto refund | Customer ko kuch din paisa kata dikhega |
| R3 | Late payment pe stock khatam | Session expiry + refund | Kharab user experience |
| R4 | Worker band | Multiple workers safe, heartbeat alert | Alert na dekha to orders atkenge |
| R5 | Refund baar baar fail | `NEEDS_ATTENTION` queue | Manual kaam |
| R6 | Single Postgres/single VM | Backups + restore drill | Downtime; backup ke baad ka data kho sakta hai (gateway list se payments milane honge) |
| R7 | Flash sale hot row | Short transaction, rate limit | Throughput ki ek limit |
| R8 | Fake accounts se stock hoarding | Login, ek pending order, rate limit | Kai accounts se phir bhi possible |
| R9 | XSS | CSP, escaping | Token in memory bhi misuse ho sakta hai |
| R10 | Lost refresh response / 15 min revoke delay | Documented trade-off | Kabhi re-login; revoked user 15 min tak |
| R11 | GST simplification | Sirf learning scope | Real business ke liye insufficient |
| R12 | Laptop pe 10k VU test | Load generator alag machine | Local numbers production capacity nahi batate |
| R13 | Real gateway `not_after`/`expire(reference)`/tombstone support na kare | Adopt se pehle verify | Late payment possible; refund pe nirbhar |
| R14 | Chori hua refresh token, real user dobara refresh na kare | Idle/absolute expiry, logout all | Attacker 30 din tak |
| R15 | Payment `not_after` se pehle shuru, bahut der se complete | Re-claim ya refund | Release ke baad refund ho sakta hai |
| R16 | Gateway "ek capture" contract tode | Capture record, auto refund, alert | Customer ko kuch time double debit |
| R17 | Lock audit kaagaz pe hai; code naya lock path la sakta hai | C1–C18, deadlock metric, review | Test na hue interleavings |
| R18 | Gateway unclear/`PROCESSING` latka ho | `NEEDS_ATTENTION`, support | User naya checkout nahi kar pata |
| R19 | `expected_version` conflicts | Client refetch | Do devices pe edit karne wale ko kabhi retry |

---

## Revision history

| Rev | Date | Summary |
|---|---|---|
| 1 | 2026-12-27 | Initial design |
| 2 | 2026-12-30 | Finalized decisions record; durable payment initiation, money, auth, cart |
| 3 | 2026-12-30 | Specs for expiry, GST, one pending order, late payment, refresh |
| 4 | 2026-12-30 | Gateway contract, overflow limits, captures, lock-order audit |
| 5 | 2026-12-30 | Status labels per section; T3/T5 lock fix; transaction table; deterministic tests |
| 6 | 2026-12-30 | Spike test ka duplicate capture criterion aur load test environment record |
| 7 | 2026-12-30 | Gateway state table, `CLOSING` state, ek live attempt per user, cart version + merge ID, lock audit |

Har change ki wajah: [decision change log](ARCHITECTURE_DECISIONS.md#change-log).
