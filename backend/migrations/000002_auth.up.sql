BEGIN;

CREATE TABLE users (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    email         text        NOT NULL CHECK (email = btrim(email) AND char_length(email) BETWEEN 3 AND 254),
    password_hash text        NOT NULL,
    role          text        NOT NULL DEFAULT 'customer' CHECK (role IN ('customer', 'admin')),
    disabled_at   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

-- "Vik@x.com" and "vik@x.com" are the same account.
CREATE UNIQUE INDEX users_email_lower_key ON users (lower(email));

-- One row per login (device). Revoking it logs that device out.
CREATE TABLE token_families (
    id                  uuid        PRIMARY KEY DEFAULT uuidv7(),
    user_id             uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    absolute_expires_at timestamptz NOT NULL,
    revoked_at          timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now()
);

-- Postgres does not index foreign key columns by itself.
CREATE INDEX token_families_user_id_idx ON token_families (user_id);

CREATE TABLE refresh_tokens (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    family_id  uuid        NOT NULL REFERENCES token_families (id) ON DELETE CASCADE,
    token_hash bytea       NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    parent_id  uuid        UNIQUE CHECK (parent_id <> id),
    status     text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'rotated')),
    rotated_at timestamptz,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    -- rotated_at is filled exactly when the token is rotated.
    CHECK ((status = 'rotated') = (rotated_at IS NOT NULL)),

    -- A parent must belong to the same family. The UNIQUE is the target of
    -- that foreign key, and also serves as the index on family_id.
    UNIQUE (family_id, id),
    FOREIGN KEY (family_id, parent_id) REFERENCES refresh_tokens (family_id, id)
);

-- At most one live token per family.
CREATE UNIQUE INDEX refresh_tokens_one_active_key ON refresh_tokens (family_id) WHERE status = 'active';

COMMIT;
