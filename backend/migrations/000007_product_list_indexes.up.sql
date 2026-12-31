BEGIN;

-- For "newest first" lists. The columns and their order match ORDER BY, so
-- Postgres reads only the rows of one page. Hidden products are left out.
-- On a large live table, use CREATE INDEX CONCURRENTLY (it cannot be in BEGIN).
CREATE INDEX products_newest_idx ON products (created_at DESC, id DESC) WHERE is_active;
CREATE INDEX products_category_newest_idx ON products (category_id, created_at DESC, id DESC) WHERE is_active;

COMMIT;
