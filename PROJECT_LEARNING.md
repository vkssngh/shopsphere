# ShopSphere — Project Learning Tracker

_Last updated: 2026-12-30_

## Current phase
**Phase 4: Catalog + search (steps 1–6 ho gaye). Agla Phase 5: Cart.** (Phase 1 ka ek step baaki: CI GitHub pe green hona.)

### Phase 4 steps
- [x] 1. 100k seed products, `GET /api/v1/products` (keyset pagination, category), indexes + `EXPLAIN ANALYZE`
- [x] 2. Search (FTS + typo fallback), filters, price sort, `min_price_paise` trigger (AD-28)
- [x] 3. Product detail aur category APIs (`pgx.Batch`, category tree); `%00` input pe 500 wala bug fix
- [x] 4. Admin: products, SKUs, stock (idempotent stock change, `FOR UPDATE`, migration `000009`; AD-29 review baaki)
- [x] 5. React: list, search, product page (TanStack Query, filters URL mein)
- [x] 6. k6 smoke test (`loadtest/smoke.js`, sab thresholds pass)

### Phase 3 steps
- [x] 1. Argon2id password hashing, `POST /api/v1/auth/register` (user + cart ek transaction)
- [x] 2. Login, JWT access token (`POST /api/v1/auth/login`)
- [x] 3. Refresh rotation, logout, CSRF; A1–A8 tests pass
- [x] 4. Auth middleware, `/me`, roles, password change API, logout all
- [x] 5. React: register, login, protected routes, password change (`frontend/`)
- [x] 6. Walkthrough (5 parts): code + Postman diya. Concepts tab tick honge jab aap samjha sako

### Phase 2 steps
- [x] 1. Local Postgres 18 (`localhost:15432`), golang-migrate, pehli migration (`btree_gist`), up/down local pe tested
- [x] 2. ID type UUIDv7 (AD-27); `users`, `token_families`, `refresh_tokens` + constraint tests
- [x] 3. Catalog aur tax rates (6 tables, exclusion constraint) + constraint tests
- [x] 4. Cart aur inventory (5 tables), constraint tests, oversell demo (reservations step 5 mein)
- [x] 5a. Orders aur payments (10 tables) + constraint tests
- [x] 5b. Coupons, reviews, outbox (4 tables) + constraint tests
- [x] 6. Schema review, up/down check (`bash backend/db/check.sh`); CI job likha hai, GitHub pe abhi chala nahi
- [x] 7. pgx connection pool (`internal/database`), `/readyz`, real Postgres test

**Phase 2 ka code complete.** Baaki: aapka schema review, aur CI GitHub pe chalana.

**Frontend:** `cd frontend && npm install && npm run dev`, phir http://localhost:15173. `ENOSPC` error aaye to `CHOKIDAR_USEPOLLING=true npm run dev`.
**Migrations:** `docker compose up -d postgres`, phir `docker compose run --rm migrate up` (ya `down 1`, `version`). `docker compose down -v` database ka **saara data delete** karta hai.
**Constraint tests:** `docker compose exec -T postgres psql -U shopsphere -d shopsphere -q < backend/db/tests/auth_constraints.sql` (sab rollback hota hai). Baaki: `catalog_constraints.sql`, `cart_inventory_constraints.sql`, `orders_payments_constraints.sql`, `coupons_reviews_outbox_constraints.sql`.
**Oversell demo:** `bash backend/db/tests/oversell_demo.sh`

## Phase 1 record

### Phase 1 steps
- [x] 1. Module, packages, health endpoint, table-driven test
- [x] 2. Structs, interfaces, pointers, error wrapping, config
- [x] 3. Chi router, middleware, `context`, graceful shutdown, `/version`
- [x] 4. Goroutines, data race demo, `go test -race`
- [x] 5. Dockerfile aur Docker Compose (`localhost:18080`)
- [ ] 6. CI: workflow likha hai, **GitHub pe abhi chala nahi**

Code likh diya gaya hai (user ke kehne pe poora code mentor likhta hai). Concept tracker tab tick hoga jab aap samjha sako.

**Run:** `docker compose up -d --build`, phir `curl localhost:18080/healthz`. Band: `docker compose down`.
**Race demo:** `cd backend && go test -race -tags racedemo ./internal/racedemo` (fail hona expected hai).

## Working rule (har phase aur task)
- Task khatam hone se pehle ye tracker update hoga: current phase, completed/pending topics, decisions, next step.
- Koi decision ya behaviour badle to [system design](docs/SYSTEM_DESIGN.md) aur [decisions](docs/ARCHITECTURE_DECISIONS.md) bhi usi task mein update honge.

## Teaching workflow (har feature)
1. Requirement aur real-world use case
2. Architecture aur data flow
3. Naye concepts aur terms
4. Implementation plan
5. Chhote steps mein implementation
6. Important code aur decisions ki explanation
7. Test aur debug
8. Interview questions, hamesha answer ke saath
9. Practical exercise (optional; code mentor likhta hai)
10. Is tracker mein concepts learned/remaining update

Explanation simple English + Hinglish mein, PHP/Laravel/JS se comparison ke saath. Concept pehle ya code ke saath, bada code dump nahi.

## Documents
- [System design](docs/SYSTEM_DESIGN.md)
- [Architecture decisions](docs/ARCHITECTURE_DECISIONS.md)
- [Learning roadmap](docs/LEARNING_ROADMAP.md)

## Completed topics
_"Completed" tab likhenge jab aap review karke samajh lo. Abhi koi nahi._

## Pending topics

### Design topics (approved; samajh pakki hone pe tick)
- [ ] What we are building and why
- [ ] High-level architecture
- [ ] Modular monolith vs microservices
- [ ] Request flow
- [ ] Authentication
- [ ] Product catalog
- [ ] Cart
- [ ] Checkout and order processing
- [ ] Payments, including crash recovery and reconciliation
- [ ] Money, GST and rounding
- [ ] Transaction boundaries
- [ ] Inventory
- [ ] PostgreSQL concepts
- [ ] Redis
- [ ] High concurrency
- [ ] Rate limiting
- [ ] Kafka
- [ ] Docker and deployment

### Later phases
- [ ] 1: Go fundamentals + skeleton
- [ ] 2: Database design
- [ ] 3: Authentication
- [ ] 4: Catalog + search
- [ ] 5: Cart
- [ ] 6: Inventory + checkout
- [ ] 7: Payments + order lifecycle
- [ ] 8: Redis
- [ ] 9: Coupons, reviews, admin
- [ ] 10: Testing + CI
- [ ] 11: Observability + load testing
- [ ] 12: Deployment
- [ ] 13: Kafka

## Concept tracker
Concept tab tick hoga jab aap use apne words mein samjha sako ya exercise kar lo.

**Learned:** data race (do goroutines ka read-modify-write takrana). Mutex practice aur deadlocks baaki.

### Go (remaining)
- [ ] Packages, modules, imports, project structure
- [ ] Structs, interfaces, methods, pointers, composition
- [ ] Error handling, custom errors
- [ ] Goroutines, concurrency
- [ ] Channels, mutexes, WaitGroups
- [ ] Context, cancellation, timeouts
- [ ] HTTP server, handlers, middleware, routing
- [ ] Dependency injection, clean architecture
- [ ] PostgreSQL pooling, transactions
- [ ] Race conditions, deadlocks
- [ ] Worker pools, backpressure
- [ ] Unit tests, integration tests, benchmarks

### React + TypeScript (remaining)
- [ ] Components, composition
- [ ] Props, state, hooks, lifecycle
- [ ] Types, interfaces, unions, generics
- [ ] Type-safe API requests and responses
- [ ] React Router
- [ ] TanStack Query, server state
- [ ] Forms, validation
- [ ] Authentication, protected routes
- [ ] State management, Redux kab chahiye
- [ ] Errors, loading states, reusable components
- [ ] Performance, unnecessary re-renders
- [ ] Frontend testing, folder structure

## Architecture decisions
AD-01 se AD-26 **approved** (values aur limits ke saath). Detail: [ARCHITECTURE_DECISIONS.md](docs/ARCHITECTURE_DECISIONS.md).

ID type: UUIDv7 (AD-27).

Phase 2 tools: golang-migrate (Docker image), PostgreSQL 18.

## Done in Phase 0
- Design, 7 review revisions, final approval

## Next step
Phase 4 poora. Agla Phase 5: cart. Side mein: GitHub pe CI ka result dekhna baaki.
