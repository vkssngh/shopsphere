-- Checks that the database rejects bad coupon, review and outbox data. Everything is rolled back.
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

\set U '''00000000-0000-0000-0000-000000000601'''
\set P '''00000000-0000-0000-0000-000000000602'''
\set O '''00000000-0000-0000-0000-000000000603'''
\set C '''00000000-0000-0000-0000-000000000604'''

INSERT INTO users (id, email, password_hash) VALUES (:U, 'coupon-test@example.com', 'x');
INSERT INTO categories (id, name, slug) VALUES ('00000000-0000-0000-0000-0000000006c1', 'T', 'coupon-test');
INSERT INTO tax_classes (id, name) VALUES ('00000000-0000-0000-0000-0000000006a1', 'coupon-test');
INSERT INTO products (id, category_id, tax_class_id, name, slug)
VALUES (:P, '00000000-0000-0000-0000-0000000006c1', '00000000-0000-0000-0000-0000000006a1', 'T', 'coupon-test');
INSERT INTO orders (id, user_id, subtotal_paise, discount_paise, total_paise, tax_paise, shipping_address, expires_at)
VALUES (:O, :U, 20000, 10000, 10000, 0, '{}', now() + interval '1 minute');
INSERT INTO coupons (id, code, kind, value, max_uses) VALUES (:C, 'TEST100', 'FLAT', 10000, 1);
INSERT INTO coupon_redemptions (coupon_id, order_id, discount_paise) VALUES (:C, :O, 10000);
INSERT INTO reviews (product_id, user_id, rating) VALUES (:P, :U, 5);

SELECT pg_temp.must_fail('same code in another case', '23505',
  $q$INSERT INTO coupons (code, kind, value, max_uses) VALUES ('test100', 'FLAT', 1, 1)$q$);
SELECT pg_temp.must_fail('percent above 100', '23514',
  $q$INSERT INTO coupons (code, kind, value, max_uses) VALUES ('TEST-BIG', 'PERCENT', 10001, 1)$q$);
UPDATE coupons SET used_count = used_count + 1 WHERE id = :C;
SELECT pg_temp.must_fail('coupon used more than max_uses', '23514',
  $q$UPDATE coupons SET used_count = used_count + 1$q$);
SELECT pg_temp.must_fail('second coupon on one order', '23505', format(
  $q$INSERT INTO coupon_redemptions (coupon_id, order_id, discount_paise) VALUES (%L, %L, 1)$q$, :C, :O));
SELECT pg_temp.must_fail('second review of a product', '23505', format(
  $q$INSERT INTO reviews (product_id, user_id, rating) VALUES (%L, %L, 1)$q$, :P, :U));
SELECT pg_temp.must_fail('six star rating', '23514',
  $q$UPDATE reviews SET rating = 6$q$);
SELECT pg_temp.must_fail('event both done and failed', '23514',
  $q$INSERT INTO outbox_events (event_type, aggregate_id, payload, processed_at, failed_at)
     VALUES ('OrderCreated', uuidv7(), '{}', now(), now())$q$);

ROLLBACK;
