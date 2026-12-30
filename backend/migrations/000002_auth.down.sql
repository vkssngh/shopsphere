BEGIN;

-- Children first, because of the foreign keys. All rows are lost.
DROP TABLE refresh_tokens;
DROP TABLE token_families;
DROP TABLE users;

COMMIT;
