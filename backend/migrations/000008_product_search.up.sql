BEGIN;

-- pg_trgm compares text by groups of three letters, so it tolerates typos.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- A generated column: Postgres keeps it up to date by itself.
-- 'english' reduces words to their stem, so "phones" also finds "phone".
ALTER TABLE products ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('english', name), 'A') ||
    setweight(to_tsvector('english', brand), 'B') ||
    setweight(to_tsvector('english', description), 'C')
) STORED;

CREATE INDEX products_search_idx ON products USING gin (search_vector);
CREATE INDEX products_name_trgm_idx ON products USING gin (name gin_trgm_ops);

-- A copy of the cheapest active SKU price. Computing it for every request was
-- too slow to sort by. NULL = nothing to sell.
ALTER TABLE products ADD COLUMN min_price_paise bigint;

CREATE FUNCTION refresh_product_min_price(target uuid) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    -- Lock the product first. Without this, two changes to its SKUs at the same
    -- time would not see each other, and one could save an old minimum.
    PERFORM 1 FROM products WHERE id = target FOR NO KEY UPDATE;
    UPDATE products SET min_price_paise =
        (SELECT min(price_paise) FROM skus WHERE product_id = target AND is_active)
    WHERE id = target;
END $$;

CREATE FUNCTION skus_changed() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP <> 'INSERT' THEN
        PERFORM refresh_product_min_price(OLD.product_id);
    END IF;
    IF TG_OP <> 'DELETE' AND (TG_OP = 'INSERT' OR NEW.product_id <> OLD.product_id) THEN
        PERFORM refresh_product_min_price(NEW.product_id);
    END IF;
    RETURN NULL;
END $$;

CREATE TRIGGER skus_min_price
AFTER INSERT OR DELETE OR UPDATE OF price_paise, is_active, product_id ON skus
FOR EACH ROW EXECUTE FUNCTION skus_changed();

-- Fill the column for the rows that already exist.
UPDATE products p SET min_price_paise = s.m
FROM (SELECT product_id, min(price_paise) AS m FROM skus WHERE is_active GROUP BY product_id) s
WHERE s.product_id = p.id;

CREATE INDEX products_price_idx ON products (min_price_paise, id) WHERE is_active;
CREATE INDEX products_category_price_idx ON products (category_id, min_price_paise, id) WHERE is_active;

COMMIT;
