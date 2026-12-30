#!/usr/bin/env bash
# Two buyers, one item. Run from the repository root:
#   bash backend/db/tests/oversell_demo.sh
# It commits a few demo rows and removes them at the end.
set -euo pipefail

sql() { docker compose exec -T postgres psql -U shopsphere -d shopsphere -v ON_ERROR_STOP=1 "$@"; }

SKU=00000000-0000-0000-0000-00000000de01
cleanup() {
  sql -q <<SQL
DELETE FROM inventory WHERE sku_id = '$SKU';
DELETE FROM skus WHERE id = '$SKU';
DELETE FROM products WHERE slug = 'oversell-demo';
DELETE FROM categories WHERE slug = 'oversell-demo';
DELETE FROM tax_classes WHERE name = 'oversell-demo';
SQL
}
trap cleanup EXIT

sql -q <<SQL
INSERT INTO categories (name, slug) VALUES ('Demo', 'oversell-demo');
INSERT INTO tax_classes (name) VALUES ('oversell-demo');
INSERT INTO products (category_id, tax_class_id, name, slug)
SELECT c.id, t.id, 'Demo', 'oversell-demo' FROM categories c, tax_classes t
WHERE c.slug = 'oversell-demo' AND t.name = 'oversell-demo';
INSERT INTO skus (id, product_id, code, name, price_paise)
SELECT '$SKU', id, 'OVERSELL-DEMO', 'M', 100 FROM products WHERE slug = 'oversell-demo';
INSERT INTO inventory (sku_id, on_hand) VALUES ('$SKU', 1);
SQL

RESERVE="UPDATE inventory SET reserved = reserved + 1 WHERE sku_id = '$SKU' AND on_hand - reserved >= 1;"

# Buyer A reserves, then holds the row lock for 3 seconds before COMMIT.
(printf '%s\n' "BEGIN;" "$RESERVE" "SELECT pg_sleep(3);" "COMMIT;" | sql -o /dev/null) &
sleep 1

echo "Buyer B tries while A has not committed yet..."
start=$(date +%s%N)
b=$(sql -c "$RESERVE")
ms=$(( ($(date +%s%N) - start) / 1000000 ))
wait

echo "Buyer B got: $b after ${ms} ms"
echo "reserved = $(sql -Atc "SELECT reserved FROM inventory WHERE sku_id = '$SKU'")"
[ "$b" = "UPDATE 0" ] || { echo "FAIL: oversold"; exit 1; }
echo "ok   only one buyer got the last item"
