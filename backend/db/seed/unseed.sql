-- Removes what seed.sql created.
\set ON_ERROR_STOP on
BEGIN;
DELETE FROM inventory WHERE sku_id IN (SELECT id FROM skus WHERE code LIKE 'seed-product-%');
DELETE FROM skus WHERE code LIKE 'seed-product-%';
DELETE FROM products WHERE slug LIKE 'seed-product-%';
DELETE FROM categories WHERE slug IN ('seed-phones', 'seed-laptops', 'seed-men', 'seed-women');
DELETE FROM categories WHERE slug IN ('seed-electronics', 'seed-fashion');
DELETE FROM tax_rates WHERE tax_class_id IN (SELECT id FROM tax_classes WHERE name = 'seed-standard');
DELETE FROM tax_classes WHERE name = 'seed-standard';
COMMIT;
