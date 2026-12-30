-- Checks that the database rejects bad catalog data. Everything is rolled back.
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

INSERT INTO categories (id, name, slug)
VALUES ('00000000-0000-0000-0000-0000000000c1', 'Test Men', 'test-men');
INSERT INTO tax_classes (id, name)
VALUES ('00000000-0000-0000-0000-0000000000a1', 'test-apparel');
INSERT INTO products (id, category_id, tax_class_id, name, slug)
VALUES ('00000000-0000-0000-0000-0000000000b1', '00000000-0000-0000-0000-0000000000c1',
        '00000000-0000-0000-0000-0000000000a1', 'Test Shirt', 'test-shirt');
INSERT INTO tax_rates (tax_class_id, rate_bps, effective_from, effective_to)
VALUES ('00000000-0000-0000-0000-0000000000a1', 500, '2026-01-01Z', '2027-01-01Z');

-- G14: adjacent periods are fine, overlapping ones are not (23P01).
INSERT INTO tax_rates (tax_class_id, rate_bps, effective_from)
VALUES ('00000000-0000-0000-0000-0000000000a1', 1200, '2027-01-01Z');
DO $$ BEGIN RAISE NOTICE 'ok   adjacent tax periods accepted'; END $$;

SELECT pg_temp.must_fail('overlapping tax period', '23P01',
  $q$INSERT INTO tax_rates (tax_class_id, rate_bps, effective_from, effective_to)
     VALUES ('00000000-0000-0000-0000-0000000000a1', 1800, '2026-06-01Z', '2026-07-01Z')$q$);

SELECT pg_temp.must_fail('tax period that ends before it starts', '23514',
  $q$INSERT INTO tax_rates (tax_class_id, rate_bps, effective_from, effective_to)
     VALUES ('00000000-0000-0000-0000-0000000000a1', 500, '2025-02-01Z', '2025-01-01Z')$q$);

SELECT pg_temp.must_fail('rate above 100%', '23514',
  $q$INSERT INTO tax_rates (tax_class_id, rate_bps, effective_from, effective_to)
     VALUES ('00000000-0000-0000-0000-0000000000a1', 10001, '2024-01-01Z', '2025-01-01Z')$q$);

-- G7: price limits.
INSERT INTO skus (product_id, code, name, price_paise) VALUES
  ('00000000-0000-0000-0000-0000000000b1', 'TEST-MIN', 'S', 1),
  ('00000000-0000-0000-0000-0000000000b1', 'TEST-MAX', 'M', 1000000000);
DO $$ BEGIN RAISE NOTICE 'ok   price 1 and ceiling accepted'; END $$;

SELECT pg_temp.must_fail('price zero', '23514',
  $q$INSERT INTO skus (product_id, code, name, price_paise)
     VALUES ('00000000-0000-0000-0000-0000000000b1', 'TEST-ZERO', 'L', 0)$q$);

SELECT pg_temp.must_fail('price above ceiling', '23514',
  $q$INSERT INTO skus (product_id, code, name, price_paise)
     VALUES ('00000000-0000-0000-0000-0000000000b1', 'TEST-BIG', 'L', 1000000001)$q$);

SELECT pg_temp.must_fail('duplicate SKU code', '23505',
  $q$INSERT INTO skus (product_id, code, name, price_paise)
     VALUES ('00000000-0000-0000-0000-0000000000b1', 'TEST-MIN', 'XL', 100)$q$);

SELECT pg_temp.must_fail('slug with spaces', '23514',
  $q$INSERT INTO categories (name, slug) VALUES ('Bad', 'Bad Slug')$q$);

SELECT pg_temp.must_fail('category as its own parent', '23514',
  $q$UPDATE categories SET parent_id = id WHERE id = '00000000-0000-0000-0000-0000000000c1'$q$);

SELECT pg_temp.must_fail('delete category that has products', '23503',
  $q$DELETE FROM categories WHERE id = '00000000-0000-0000-0000-0000000000c1'$q$);

ROLLBACK;
