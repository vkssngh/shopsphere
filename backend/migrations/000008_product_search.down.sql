BEGIN;

-- Both columns are copies of other data, so nothing is lost.
DROP INDEX products_category_price_idx;
DROP INDEX products_price_idx;
DROP INDEX products_name_trgm_idx;
DROP INDEX products_search_idx;
DROP TRIGGER skus_min_price ON skus;
DROP FUNCTION skus_changed();
DROP FUNCTION refresh_product_min_price(uuid);
ALTER TABLE products DROP COLUMN min_price_paise, DROP COLUMN search_vector;
DROP EXTENSION IF EXISTS pg_trgm;

COMMIT;
