-- Rules every table must follow. Fails if a new migration breaks one.
\set ON_ERROR_STOP on

DO $$
DECLARE bad text;
BEGIN
    SELECT string_agg(c.relname, ', ') INTO bad
    FROM pg_class c
    WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r'
      AND NOT EXISTS (SELECT 1 FROM pg_constraint p WHERE p.conrelid = c.oid AND p.contype = 'p')
      AND c.relname <> 'schema_migrations';
    IF bad IS NOT NULL THEN RAISE EXCEPTION 'FAIL tables without a primary key: %', bad; END IF;
    RAISE NOTICE 'ok   every table has a primary key';

    SELECT string_agg(table_name || '.' || column_name, ', ') INTO bad
    FROM information_schema.columns
    WHERE table_schema = 'public' AND data_type = 'timestamp without time zone';
    IF bad IS NOT NULL THEN RAISE EXCEPTION 'FAIL time without time zone: %', bad; END IF;
    RAISE NOTICE 'ok   all times are timestamptz';

    SELECT string_agg(table_name || '.' || column_name, ', ') INTO bad
    FROM information_schema.columns
    WHERE table_schema = 'public' AND column_name LIKE '%\_paise' AND data_type <> 'bigint';
    IF bad IS NOT NULL THEN RAISE EXCEPTION 'FAIL money that is not bigint: %', bad; END IF;
    RAISE NOTICE 'ok   all money is bigint';

    -- A foreign key needs a full (not partial) index that starts with one of its columns.
    -- Allowed exception: reservations.sku_id, because inventory rows are never deleted
    -- and lookups only want ACTIVE rows, which the partial index serves.
    SELECT string_agg(f.conrelid::regclass || ' (' || f.conname || ')', ', ') INTO bad
    FROM pg_constraint f
    WHERE f.contype = 'f' AND f.connamespace = 'public'::regnamespace
      AND f.conname <> 'reservations_sku_id_fkey'
      AND NOT EXISTS (
          SELECT 1 FROM pg_index i
          WHERE i.indrelid = f.conrelid AND i.indpred IS NULL AND i.indkey[0] = ANY (f.conkey));
    IF bad IS NOT NULL THEN RAISE EXCEPTION 'FAIL foreign keys without an index: %', bad; END IF;
    RAISE NOTICE 'ok   foreign keys are indexed';
END $$;
