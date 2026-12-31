-- 100,000 sample products for local development. Everything it creates has a
-- slug or name starting with "seed-". Remove it with unseed.sql.
--   docker compose exec -T postgres psql -U shopsphere -d shopsphere < backend/db/seed/seed.sql
\set ON_ERROR_STOP on
BEGIN;

INSERT INTO categories (name, slug) VALUES
    ('Electronics', 'seed-electronics'), ('Fashion', 'seed-fashion');
INSERT INTO categories (name, slug, parent_id)
SELECT v.name, v.slug, p.id
FROM (VALUES ('Phones', 'seed-phones', 'seed-electronics'), ('Laptops', 'seed-laptops', 'seed-electronics'),
             ('Men', 'seed-men', 'seed-fashion'), ('Women', 'seed-women', 'seed-fashion')) AS v(name, slug, parent)
JOIN categories p ON p.slug = v.parent;

INSERT INTO tax_classes (name) VALUES ('seed-standard');
-- An illustrative rate, not tax advice.
INSERT INTO tax_rates (tax_class_id, rate_bps, effective_from)
SELECT id, 1800, '2020-01-01Z' FROM tax_classes WHERE name = 'seed-standard';

WITH leaf AS (
    SELECT id, name, row_number() OVER (ORDER BY slug) - 1 AS n
    FROM categories WHERE slug IN ('seed-phones', 'seed-laptops', 'seed-men', 'seed-women')
)
INSERT INTO products (category_id, tax_class_id, name, slug, brand, description, created_at)
SELECT leaf.id, t.id,
       (ARRAY['Classic', 'Smart', 'Ultra', 'Eco', 'Prime', 'Urban', 'Pro'])[1 + g % 7] || ' ' || leaf.name || ' ' || g,
       'seed-product-' || g,
       (ARRAY['Acme', 'Zenith', 'Nova', 'Orbit', 'Vertex'])[1 + g % 5],
       'A sample product for trying out lists and search.',
       now() - g * interval '1 minute'
FROM generate_series(1, 100000) AS g
JOIN leaf ON leaf.n = g % 4
CROSS JOIN (SELECT id FROM tax_classes WHERE name = 'seed-standard') AS t;

INSERT INTO skus (product_id, code, name, price_paise)
SELECT p.id, p.slug || '-' || v.name, v.name,
       10000 + (substr(p.slug, 14)::int * 7919 % 500000) + v.extra
FROM products p CROSS JOIN (VALUES ('S', 0), ('L', 5000)) AS v(name, extra)
WHERE p.slug LIKE 'seed-product-%';

INSERT INTO inventory (sku_id, on_hand)
SELECT id, price_paise % 20 FROM skus WHERE code LIKE 'seed-product-%';

COMMIT;
ANALYZE;
