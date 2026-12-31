#!/usr/bin/env bash
# Checks all migrations on a throwaway database. Run from the repository root:
#   bash backend/db/check.sh
# It uses its own Compose project, so your development data is not touched.
set -euo pipefail

export COMPOSE_PROJECT_NAME=shopsphere-check
export DB_PORT="${CHECK_DB_PORT:-15433}"

migrate() { docker compose run --rm migrate "$@"; }
psql_db() { docker compose exec -T postgres psql -U shopsphere -d shopsphere "$@"; }
# pg_dump adds a random \restrict line each time, so it is removed.
schema()  { docker compose exec -T postgres pg_dump -U shopsphere --schema-only shopsphere | grep -v 'restrict '; }

run_tests() {
    for file in backend/db/tests/*.sql; do
        echo "== $(basename "$file")"
        psql_db -q -o /dev/null < "$file"
    done
    echo "== oversell_demo.sh"
    bash backend/db/tests/oversell_demo.sh
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"; docker compose down -v >/dev/null 2>&1' EXIT

docker compose up -d --wait postgres

migrate up
run_tests
echo "== Go database tests"
(cd backend && TEST_DATABASE_URL="postgres://shopsphere:${POSTGRES_PASSWORD:-shopsphere_dev}@127.0.0.1:$DB_PORT/shopsphere?sslmode=disable" \
    go test -race -count=1 -p 1 ./internal/database ./internal/auth ./internal/catalog ./internal/inventory)
schema > "$tmp/first.sql"

migrate down -all
left=$(psql_db -Atc "SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'")
[ "$left" = 0 ] || { echo "FAIL: down left $left tables behind"; exit 1; }

migrate up
schema > "$tmp/second.sql"
diff "$tmp/first.sql" "$tmp/second.sql" || { echo "FAIL: schema differs after down and up"; exit 1; }

echo "ALL DATABASE CHECKS PASSED"
