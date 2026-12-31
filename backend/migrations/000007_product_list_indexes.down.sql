BEGIN;

-- No data is lost: an index can always be built again.
DROP INDEX products_category_newest_idx;
DROP INDEX products_newest_idx;

COMMIT;
