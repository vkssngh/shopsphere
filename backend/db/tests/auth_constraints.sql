-- Checks that the database rejects bad auth data. Everything is rolled back.
\set ON_ERROR_STOP on
BEGIN;

-- Runs a statement that must fail with the given error code.
CREATE FUNCTION pg_temp.must_fail(label text, code text, stmt text) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    BEGIN
        EXECUTE stmt;
    EXCEPTION WHEN OTHERS THEN
        IF SQLSTATE <> code THEN
            RAISE EXCEPTION 'FAIL %: expected %, got % (%)', label, code, SQLSTATE, SQLERRM;
        END IF;
        RAISE NOTICE 'ok   %', label;
        RETURN;
    END;
    RAISE EXCEPTION 'FAIL %: statement was accepted', label;
END $$;

INSERT INTO users (id, email, password_hash)
VALUES ('00000000-0000-0000-0000-000000000001', 'a@example.com', 'x');

INSERT INTO token_families (id, user_id, absolute_expires_at) VALUES
  ('00000000-0000-0000-0000-00000000000a', '00000000-0000-0000-0000-000000000001', now() + interval '30 days'),
  ('00000000-0000-0000-0000-00000000000b', '00000000-0000-0000-0000-000000000001', now() + interval '30 days');

INSERT INTO refresh_tokens (id, family_id, token_hash, expires_at)
VALUES ('00000000-0000-0000-0000-0000000000f1', '00000000-0000-0000-0000-00000000000a',
        sha256('one'), now() + interval '7 days');

-- 23505 unique, 23514 check, 23503 foreign key
SELECT pg_temp.must_fail('same email in another case', '23505',
  $q$INSERT INTO users (email, password_hash) VALUES ('A@Example.com', 'x')$q$);

SELECT pg_temp.must_fail('unknown role', '23514',
  $q$INSERT INTO users (email, password_hash, role) VALUES ('b@example.com', 'x', 'root')$q$);

SELECT pg_temp.must_fail('second active token in a family', '23505',
  $q$INSERT INTO refresh_tokens (family_id, token_hash, expires_at)
     VALUES ('00000000-0000-0000-0000-00000000000a', sha256('two'), now())$q$);

SELECT pg_temp.must_fail('rotated without rotated_at', '23514',
  $q$UPDATE refresh_tokens SET status = 'rotated'$q$);

SELECT pg_temp.must_fail('raw token instead of 32 byte hash', '23514',
  $q$INSERT INTO refresh_tokens (family_id, token_hash, expires_at)
     VALUES ('00000000-0000-0000-0000-00000000000b', 'plain-token'::bytea, now())$q$);

SELECT pg_temp.must_fail('parent from another family', '23503',
  $q$INSERT INTO refresh_tokens (family_id, token_hash, parent_id, expires_at)
     VALUES ('00000000-0000-0000-0000-00000000000b', sha256('three'),
             '00000000-0000-0000-0000-0000000000f1', now())$q$);

-- A normal rotation: retire the old token FIRST, then insert the child.
UPDATE refresh_tokens SET status = 'rotated', rotated_at = now()
WHERE id = '00000000-0000-0000-0000-0000000000f1';

INSERT INTO refresh_tokens (family_id, token_hash, parent_id, expires_at)
VALUES ('00000000-0000-0000-0000-00000000000a', sha256('four'),
        '00000000-0000-0000-0000-0000000000f1', now() + interval '7 days');

SELECT pg_temp.must_fail('second child of one parent', '23505',
  $q$INSERT INTO refresh_tokens (family_id, token_hash, parent_id, status, rotated_at, expires_at)
     VALUES ('00000000-0000-0000-0000-00000000000a', sha256('five'),
             '00000000-0000-0000-0000-0000000000f1', 'rotated', now(), now())$q$);

-- Deleting the user removes the sessions too.
DELETE FROM users WHERE id = '00000000-0000-0000-0000-000000000001';
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM token_families) OR EXISTS (SELECT 1 FROM refresh_tokens) THEN
        RAISE EXCEPTION 'FAIL cascade delete';
    END IF;
    RAISE NOTICE 'ok   cascade delete';
END $$;

ROLLBACK;
