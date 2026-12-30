BEGIN;

-- btree_gist lets one GiST index handle "=" and "range overlap" together.
-- AD-19 needs it: two tax rates of the same tax class must not overlap in time.
CREATE EXTENSION IF NOT EXISTS btree_gist;

COMMIT;
