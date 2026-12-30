BEGIN;

-- One row per SKU. available = on_hand - reserved.
CREATE TABLE inventory (
    sku_id     uuid        PRIMARY KEY REFERENCES skus (id),
    on_hand    integer     NOT NULL CHECK (on_hand >= 0),
    reserved   integer     NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- Last safety net against overselling.
    CHECK (reserved >= 0 AND reserved <= on_hand)
);

-- History of every change to on_hand.
CREATE TABLE stock_movements (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    sku_id     uuid        NOT NULL REFERENCES inventory (sku_id),
    delta      integer     NOT NULL CHECK (delta <> 0),
    reason     text        NOT NULL CHECK (reason IN ('restock', 'sale', 'cancel', 'adjustment')),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX stock_movements_sku_id_idx ON stock_movements (sku_id, created_at);

-- One cart per user. "version" goes up on every change (AD-21).
CREATE TABLE carts (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    user_id    uuid        NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    version    bigint      NOT NULL DEFAULT 0 CHECK (version >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- "id" is the line_id: remove a SKU and add it again, and you get a new one.
CREATE TABLE cart_items (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    cart_id    uuid        NOT NULL REFERENCES carts (id) ON DELETE CASCADE,
    sku_id     uuid        NOT NULL REFERENCES skus (id),
    -- 1000 is the hard ceiling. The configured limit (10) is checked in Go.
    quantity   integer     NOT NULL CHECK (quantity BETWEEN 1 AND 1000),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (cart_id, sku_id)
);
CREATE INDEX cart_items_sku_id_idx ON cart_items (sku_id);

-- Guest-cart merges already applied, so that a retry does nothing.
CREATE TABLE cart_merges (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    merge_id   uuid        NOT NULL,          -- made by the browser
    items_hash bytea       NOT NULL CHECK (octet_length(items_hash) = 32),
    applied_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, merge_id)
);
-- For deleting records older than 90 days.
CREATE INDEX cart_merges_applied_at_idx ON cart_merges (applied_at);

COMMIT;
