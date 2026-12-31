BEGIN;

-- Dropping a column also drops its constraint and index.
ALTER TABLE stock_movements
    DROP COLUMN request_id,
    DROP COLUMN actor_id;

COMMIT;
