BEGIN;

-- A domain is a named type with a rule, so the status list is written once.
CREATE DOMAIN order_status AS text CHECK (VALUE IN (
    'PENDING_PAYMENT', 'PAID', 'PROCESSING', 'SHIPPED', 'DELIVERED',
    'CANCELLED', 'EXPIRED', 'REFUND_PENDING', 'REFUNDED'));

CREATE TABLE addresses (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    full_name   text        NOT NULL CHECK (btrim(full_name) <> ''),
    phone       text        NOT NULL CHECK (btrim(phone) <> ''),
    line1       text        NOT NULL CHECK (btrim(line1) <> ''),
    line2       text        NOT NULL DEFAULT '',
    city        text        NOT NULL CHECK (btrim(city) <> ''),
    state       text        NOT NULL CHECK (btrim(state) <> ''),
    postal_code text        NOT NULL CHECK (postal_code ~ '^[1-9][0-9]{5}$'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX addresses_user_id_idx ON addresses (user_id);

CREATE TABLE orders (
    id               uuid         PRIMARY KEY DEFAULT uuidv7(),
    user_id          uuid         NOT NULL REFERENCES users (id),
    status           order_status NOT NULL DEFAULT 'PENDING_PAYMENT',
    currency         text         NOT NULL DEFAULT 'INR' CHECK (currency = 'INR'),
    subtotal_paise   bigint       NOT NULL CHECK (subtotal_paise BETWEEN 1 AND 1000000000),
    discount_paise   bigint       NOT NULL DEFAULT 0 CHECK (discount_paise >= 0),
    total_paise      bigint       NOT NULL CHECK (total_paise >= 100),
    tax_paise        bigint       NOT NULL CHECK (tax_paise >= 0),
    -- A copy of the address, so editing the address book never changes history.
    shipping_address jsonb        NOT NULL CHECK (jsonb_typeof(shipping_address) = 'object'),
    expires_at       timestamptz  NOT NULL,
    lease_until      timestamptz,          -- held by the expiry worker
    created_at       timestamptz  NOT NULL DEFAULT now(),
    updated_at       timestamptz  NOT NULL DEFAULT now(),
    CHECK (total_paise = subtotal_paise - discount_paise),
    CHECK (tax_paise <= total_paise),
    CHECK (expires_at > created_at),
    UNIQUE (id, user_id)                   -- target for payment_attempts
);
-- AD-20: one unpaid order per user.
CREATE UNIQUE INDEX orders_one_pending_per_user ON orders (user_id) WHERE status = 'PENDING_PAYMENT';
CREATE INDEX orders_user_history_idx ON orders (user_id, created_at DESC);
CREATE INDEX orders_due_expiry_idx ON orders (expires_at) WHERE status = 'PENDING_PAYMENT';

-- Idempotency-Key of a checkout request.
CREATE TABLE checkout_keys (
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key          uuid        NOT NULL,     -- made by the browser
    request_hash bytea       NOT NULL CHECK (octet_length(request_hash) = 32),
    order_id     uuid,                     -- filled at the end of the same transaction
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key),
    FOREIGN KEY (order_id, user_id) REFERENCES orders (id, user_id)
);
CREATE INDEX checkout_keys_order_id_idx ON checkout_keys (order_id);
CREATE INDEX checkout_keys_created_at_idx ON checkout_keys (created_at);

-- Names, prices and tax are copies taken at order time.
CREATE TABLE order_items (
    id               uuid    PRIMARY KEY DEFAULT uuidv7(),
    order_id         uuid    NOT NULL REFERENCES orders (id),
    sku_id           uuid    NOT NULL REFERENCES skus (id),
    cart_line_id     uuid    NOT NULL,     -- no foreign key: the line may be deleted
    product_name     text    NOT NULL,
    sku_name         text    NOT NULL,
    sku_code         text    NOT NULL,
    unit_price_paise bigint  NOT NULL CHECK (unit_price_paise BETWEEN 1 AND 1000000000),
    quantity         integer NOT NULL CHECK (quantity BETWEEN 1 AND 1000),
    tax_rate_bps     integer NOT NULL CHECK (tax_rate_bps BETWEEN 0 AND 10000),
    gross_paise      bigint  NOT NULL CHECK (gross_paise BETWEEN 1 AND 1000000000),
    discount_paise   bigint  NOT NULL DEFAULT 0 CHECK (discount_paise >= 0),
    net_paise        bigint  NOT NULL CHECK (net_paise >= 0),
    tax_paise        bigint  NOT NULL CHECK (tax_paise >= 0),
    taxable_paise    bigint  NOT NULL CHECK (taxable_paise >= 0),
    CHECK (gross_paise = unit_price_paise * quantity),
    CHECK (net_paise = gross_paise - discount_paise),
    CHECK (net_paise = taxable_paise + tax_paise),
    UNIQUE (order_id, sku_id)
);
CREATE INDEX order_items_sku_id_idx ON order_items (sku_id);

CREATE TABLE order_status_history (
    id          uuid         PRIMARY KEY DEFAULT uuidv7(),
    order_id    uuid         NOT NULL REFERENCES orders (id),
    from_status order_status,              -- NULL for the first row
    to_status   order_status NOT NULL,
    created_at  timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX order_status_history_order_id_idx ON order_status_history (order_id);

CREATE TABLE reservations (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    order_id   uuid        NOT NULL,
    sku_id     uuid        NOT NULL REFERENCES inventory (sku_id),
    quantity   integer     NOT NULL CHECK (quantity BETWEEN 1 AND 1000),
    status     text        NOT NULL DEFAULT 'ACTIVE'
                           CHECK (status IN ('ACTIVE', 'CONSUMED', 'RELEASED', 'EXPIRED')),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (order_id, sku_id),
    -- Only something that is in the order can be reserved for it.
    FOREIGN KEY (order_id, sku_id) REFERENCES order_items (order_id, sku_id)
);
CREATE INDEX reservations_active_sku_idx ON reservations (sku_id) WHERE status = 'ACTIVE';

ALTER TABLE stock_movements
    ADD COLUMN order_id uuid REFERENCES orders (id),
    ADD CONSTRAINT stock_movements_sale_has_order
        CHECK (reason NOT IN ('sale', 'cancel') OR order_id IS NOT NULL),
    -- One order can never consume the same stock twice.
    ADD CONSTRAINT stock_movements_once_per_order UNIQUE (order_id, sku_id, reason);

-- "id" is also the reference and idempotency key sent to the gateway.
CREATE TABLE payment_attempts (
    id              uuid        PRIMARY KEY DEFAULT uuidv7(),
    order_id        uuid        NOT NULL,
    user_id         uuid        NOT NULL,
    status          text        NOT NULL DEFAULT 'CREATED' CHECK (status IN (
                        'CREATED', 'INITIATING', 'UNKNOWN', 'AWAITING_PAYMENT',
                        'PROCESSING', 'CLOSING', 'SUCCEEDED', 'FAILED',
                        'EXPIRED', 'CANCELLED')),
    amount_paise    bigint      NOT NULL CHECK (amount_paise BETWEEN 100 AND 1000000000),
    currency        text        NOT NULL DEFAULT 'INR' CHECK (currency = 'INR'),
    not_after       timestamptz NOT NULL,
    session_id      text,
    payment_url     text,
    lease_token     uuid,
    lease_until     timestamptz,
    next_action_at  timestamptz NOT NULL DEFAULT now(),
    retry_count     integer     NOT NULL DEFAULT 0 CHECK (retry_count >= 0),
    needs_attention boolean     NOT NULL DEFAULT false,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CHECK ((lease_token IS NULL) = (lease_until IS NULL)),
    -- The attempt's user must be the order's user.
    FOREIGN KEY (order_id, user_id) REFERENCES orders (id, user_id),
    UNIQUE (id, order_id)                  -- target for payment_captures
);
-- AD-20: at most one live attempt per order and per user.
CREATE UNIQUE INDEX payment_attempts_one_live_per_order ON payment_attempts (order_id)
    WHERE status IN ('CREATED', 'INITIATING', 'UNKNOWN', 'AWAITING_PAYMENT', 'PROCESSING', 'CLOSING');
CREATE UNIQUE INDEX payment_attempts_one_live_per_user ON payment_attempts (user_id)
    WHERE status IN ('CREATED', 'INITIATING', 'UNKNOWN', 'AWAITING_PAYMENT', 'PROCESSING', 'CLOSING');
CREATE INDEX payment_attempts_order_id_idx ON payment_attempts (order_id);
CREATE INDEX payment_attempts_due_idx ON payment_attempts (next_action_at)
    WHERE status IN ('CREATED', 'INITIATING', 'UNKNOWN', 'AWAITING_PAYMENT', 'PROCESSING', 'CLOSING');

-- Money the gateway says it took. Every capture is recorded, even a wrong one.
CREATE TABLE payment_captures (
    id           uuid        PRIMARY KEY DEFAULT uuidv7(),
    provider     text        NOT NULL,
    capture_id   text        NOT NULL,     -- the gateway's ID
    attempt_id   uuid,
    order_id     uuid,
    amount_paise bigint      NOT NULL CHECK (amount_paise > 0),
    currency     text        NOT NULL,     -- may be wrong (MISMATCH), so not limited to INR
    disposition  text        NOT NULL CHECK (disposition IN (
                     'APPLIED', 'SURPLUS', 'UNFULFILLABLE', 'MISMATCH', 'ORPHAN')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, capture_id),
    UNIQUE (id, amount_paise),             -- target for refunds
    -- Only an ORPHAN capture has no attempt and no order.
    CHECK ((disposition = 'ORPHAN') = (attempt_id IS NULL)),
    CHECK ((disposition = 'ORPHAN') = (order_id IS NULL)),
    FOREIGN KEY (attempt_id, order_id) REFERENCES payment_attempts (id, order_id)
);
-- Only one capture can pay an order.
CREATE UNIQUE INDEX payment_captures_one_applied_per_order ON payment_captures (order_id)
    WHERE disposition = 'APPLIED';
CREATE INDEX payment_captures_order_id_idx ON payment_captures (order_id);
CREATE INDEX payment_captures_attempt_id_idx ON payment_captures (attempt_id);

-- "id" is also the refund key sent to the gateway.
CREATE TABLE refunds (
    id                 uuid        PRIMARY KEY DEFAULT uuidv7(),
    payment_capture_id uuid        NOT NULL,
    amount_paise       bigint      NOT NULL,
    status             text        NOT NULL DEFAULT 'REQUESTED' CHECK (status IN (
                           'REQUESTED', 'HELD', 'SUBMITTING', 'PENDING',
                           'UNKNOWN', 'SUCCEEDED', 'FAILED')),
    provider_refund_id text,
    lease_token        uuid,
    lease_until        timestamptz,
    next_action_at     timestamptz NOT NULL DEFAULT now(),
    retry_count        integer     NOT NULL DEFAULT 0 CHECK (retry_count >= 0),
    needs_attention    boolean     NOT NULL DEFAULT false,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    CHECK ((lease_token IS NULL) = (lease_until IS NULL)),
    -- Full refunds only: the amount must equal the captured amount.
    FOREIGN KEY (payment_capture_id, amount_paise) REFERENCES payment_captures (id, amount_paise)
);
-- A second refund is allowed only after the first one FAILED.
CREATE UNIQUE INDEX refunds_one_open_per_capture ON refunds (payment_capture_id) WHERE status <> 'FAILED';
CREATE INDEX refunds_capture_idx ON refunds (payment_capture_id);
CREATE INDEX refunds_due_idx ON refunds (next_action_at)
    WHERE status IN ('REQUESTED', 'SUBMITTING', 'PENDING', 'UNKNOWN');

-- No foreign keys on purpose: this row is inserted before any lock is taken.
CREATE TABLE webhook_events (
    provider    text        NOT NULL,
    event_id    text        NOT NULL,
    payload     jsonb       NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, event_id)
);

COMMIT;
