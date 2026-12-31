BEGIN;

-- request_id makes a manual stock change safe to retry: the same ID is applied
-- once. actor_id records which admin did it. Both stay NULL for changes that
-- come from orders, which have their own unique constraint.
ALTER TABLE stock_movements
    ADD COLUMN request_id uuid,
    ADD COLUMN actor_id   uuid REFERENCES users (id),
    ADD CONSTRAINT stock_movements_request_id_key UNIQUE (request_id);
CREATE INDEX stock_movements_actor_id_idx ON stock_movements (actor_id);

COMMIT;
