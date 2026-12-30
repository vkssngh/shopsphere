BEGIN;

-- A tree: Men -> Clothing -> T-Shirts.
CREATE TABLE categories (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    parent_id  uuid        REFERENCES categories (id),
    name       text        NOT NULL CHECK (btrim(name) <> ''),
    slug       text        NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- Stops only the direct case. Longer loops (A -> B -> A) are checked in Go.
    CHECK (parent_id <> id)
);
CREATE INDEX categories_parent_id_idx ON categories (parent_id);

CREATE TABLE tax_classes (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    name       text        NOT NULL UNIQUE CHECK (btrim(name) <> ''),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE tax_rates (
    id             uuid        PRIMARY KEY DEFAULT uuidv7(),
    tax_class_id   uuid        NOT NULL REFERENCES tax_classes (id),
    -- Basis points: 1800 = 18%.
    rate_bps       integer     NOT NULL CHECK (rate_bps BETWEEN 0 AND 10000),
    effective_from timestamptz NOT NULL,
    effective_to   timestamptz,            -- NULL = still in force
    created_at     timestamptz NOT NULL DEFAULT now(),
    CHECK (effective_to > effective_from),
    -- One tax class can never have two rates for the same moment.
    -- tstzrange is [from, to): "to" of one rate may equal "from" of the next.
    CONSTRAINT tax_rates_no_overlap EXCLUDE USING gist (
        tax_class_id WITH =,
        tstzrange(effective_from, effective_to) WITH &&
    )
);

CREATE TABLE products (
    id           uuid        PRIMARY KEY DEFAULT uuidv7(),
    category_id  uuid        NOT NULL REFERENCES categories (id),
    tax_class_id uuid        NOT NULL REFERENCES tax_classes (id),
    name         text        NOT NULL CHECK (btrim(name) <> ''),
    slug         text        NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    brand        text        NOT NULL DEFAULT '',
    description  text        NOT NULL DEFAULT '',
    is_active    boolean     NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX products_category_id_idx ON products (category_id);
CREATE INDEX products_tax_class_id_idx ON products (tax_class_id);

-- What is actually sold: "Blue, M". Price lives here, stock will too.
CREATE TABLE skus (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    product_id  uuid        NOT NULL REFERENCES products (id),
    code        text        NOT NULL UNIQUE CHECK (btrim(code) <> ''),
    name        text        NOT NULL CHECK (btrim(name) <> ''),
    -- GST-inclusive, in paise. Upper bound is the hard ceiling from AD-19.
    price_paise bigint      NOT NULL CHECK (price_paise BETWEEN 1 AND 1000000000),
    is_active   boolean     NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX skus_product_id_idx ON skus (product_id);

CREATE TABLE product_images (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    product_id uuid        NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    url        text        NOT NULL CHECK (btrim(url) <> ''),
    position   integer     NOT NULL DEFAULT 0 CHECK (position >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (product_id, position)
);

COMMIT;
