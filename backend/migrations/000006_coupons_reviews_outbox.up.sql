BEGIN;

CREATE TABLE coupons (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    code       text        NOT NULL CHECK (code = btrim(code) AND code <> ''),
    kind       text        NOT NULL CHECK (kind IN ('FLAT', 'PERCENT')),
    -- FLAT: amount in paise. PERCENT: basis points (1000 = 10%).
    value      bigint      NOT NULL CHECK (value > 0),
    max_uses   integer     NOT NULL CHECK (max_uses > 0),
    used_count integer     NOT NULL DEFAULT 0,
    valid_from timestamptz NOT NULL DEFAULT now(),
    valid_to   timestamptz,                -- NULL = no end date
    is_active  boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (value <= CASE kind WHEN 'PERCENT' THEN 10000 ELSE 1000000000 END),
    CHECK (used_count >= 0 AND used_count <= max_uses),
    CHECK (valid_to > valid_from)
);
-- SAVE10 and save10 are the same coupon.
CREATE UNIQUE INDEX coupons_code_lower_key ON coupons (lower(code));

CREATE TABLE coupon_redemptions (
    id             uuid        PRIMARY KEY DEFAULT uuidv7(),
    coupon_id      uuid        NOT NULL REFERENCES coupons (id),
    order_id       uuid        NOT NULL UNIQUE REFERENCES orders (id),  -- one coupon per order
    status         text        NOT NULL DEFAULT 'HELD' CHECK (status IN ('HELD', 'CONSUMED', 'RELEASED')),
    discount_paise bigint      NOT NULL CHECK (discount_paise > 0),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX coupon_redemptions_coupon_id_idx ON coupon_redemptions (coupon_id);

CREATE TABLE reviews (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    product_id uuid        NOT NULL REFERENCES products (id),
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    rating     smallint    NOT NULL CHECK (rating BETWEEN 1 AND 5),
    title      text        NOT NULL DEFAULT '' CHECK (char_length(title) <= 120),
    body       text        NOT NULL DEFAULT '' CHECK (char_length(body) <= 2000),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (product_id, user_id)           -- one review per user per product
);
CREATE INDEX reviews_user_id_idx ON reviews (user_id);

-- "Send this later" list. A row is written in the same transaction as the change.
CREATE TABLE outbox_events (
    id              uuid        PRIMARY KEY DEFAULT uuidv7(),
    event_type      text        NOT NULL CHECK (btrim(event_type) <> ''),
    aggregate_id    uuid        NOT NULL,  -- the order or product it is about
    payload         jsonb       NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    attempts        integer     NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error      text,
    processed_at    timestamptz,           -- done
    failed_at       timestamptz,           -- given up (dead letter)
    CHECK (processed_at IS NULL OR failed_at IS NULL)
);
-- The worker only ever looks at unfinished rows, so only those are indexed.
CREATE INDEX outbox_events_due_idx ON outbox_events (next_attempt_at)
    WHERE processed_at IS NULL AND failed_at IS NULL;

COMMIT;
