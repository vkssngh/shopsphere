-- Checks that the database rejects bad order and payment data. Everything is rolled back.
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

\set U  '''00000000-0000-0000-0000-000000000501'''
\set S  '''00000000-0000-0000-0000-000000000502'''
\set O1 '''00000000-0000-0000-0000-000000000503'''
\set O2 '''00000000-0000-0000-0000-000000000504'''
\set A1 '''00000000-0000-0000-0000-000000000505'''
\set C1 '''00000000-0000-0000-0000-000000000506'''

INSERT INTO users (id, email, password_hash) VALUES (:U, 'order-test@example.com', 'x');
INSERT INTO categories (id, name, slug) VALUES ('00000000-0000-0000-0000-0000000005c1', 'T', 'order-test');
INSERT INTO tax_classes (id, name) VALUES ('00000000-0000-0000-0000-0000000005a1', 'order-test');
INSERT INTO products (id, category_id, tax_class_id, name, slug)
VALUES ('00000000-0000-0000-0000-0000000005b1', '00000000-0000-0000-0000-0000000005c1',
        '00000000-0000-0000-0000-0000000005a1', 'T', 'order-test');
INSERT INTO skus (id, product_id, code, name, price_paise)
VALUES (:S, '00000000-0000-0000-0000-0000000005b1', 'ORDER-TEST', 'M', 11800);
INSERT INTO inventory (sku_id, on_hand) VALUES (:S, 5);

INSERT INTO orders (id, user_id, subtotal_paise, total_paise, tax_paise, shipping_address, expires_at)
VALUES (:O1, :U, 11800, 11800, 1800, '{}', now() + interval '15 minutes');
INSERT INTO order_items (order_id, sku_id, cart_line_id, product_name, sku_name, sku_code,
    unit_price_paise, quantity, tax_rate_bps, gross_paise, net_paise, tax_paise, taxable_paise)
VALUES (:O1, :S, uuidv7(), 'T', 'M', 'ORDER-TEST', 11800, 1, 1800, 11800, 11800, 1800, 10000);
INSERT INTO payment_attempts (id, order_id, user_id, amount_paise, not_after)
VALUES (:A1, :O1, :U, 11800, now() + interval '14 minutes');

SELECT pg_temp.must_fail('second pending order (P3)', '23505', format(
  $q$INSERT INTO orders (user_id, subtotal_paise, total_paise, tax_paise, shipping_address, expires_at)
     VALUES (%L, 100, 100, 0, '{}', now() + interval '1 minute')$q$, :U));
SELECT pg_temp.must_fail('total that does not add up', '23514',
  $q$UPDATE orders SET total_paise = 11000$q$);
SELECT pg_temp.must_fail('unknown order status', '23514',
  $q$UPDATE orders SET status = 'DONE'$q$);
SELECT pg_temp.must_fail('item tax that does not add up', '23514',
  $q$UPDATE order_items SET tax_paise = 1799$q$);

-- A cancelled order may still have a live attempt; the user may still not get another.
INSERT INTO orders (id, user_id, status, subtotal_paise, total_paise, tax_paise, shipping_address, expires_at)
VALUES (:O2, :U, 'CANCELLED', 100, 100, 0, '{}', now() + interval '1 minute');
SELECT pg_temp.must_fail('second live attempt for one user (P9)', '23505', format(
  $q$INSERT INTO payment_attempts (order_id, user_id, amount_paise, not_after)
     VALUES (%L, %L, 100, now())$q$, :O2, :U));
SELECT pg_temp.must_fail('attempt for someone else''s order', '23503', format(
  $q$INSERT INTO payment_attempts (order_id, user_id, status, amount_paise, not_after)
     VALUES (%L, uuidv7(), 'FAILED', 100, now())$q$, :O2));

INSERT INTO reservations (order_id, sku_id, quantity, expires_at) VALUES (:O1, :S, 1, now());
SELECT pg_temp.must_fail('reserve something not in the order', '23503', format(
  $q$INSERT INTO reservations (order_id, sku_id, quantity, expires_at) VALUES (%L, %L, 1, now())$q$, :O2, :S));

INSERT INTO stock_movements (sku_id, order_id, delta, reason) VALUES (:S, :O1, -1, 'sale');
SELECT pg_temp.must_fail('same order consumes stock twice', '23505', format(
  $q$INSERT INTO stock_movements (sku_id, order_id, delta, reason) VALUES (%L, %L, -1, 'sale')$q$, :S, :O1));
SELECT pg_temp.must_fail('sale without an order', '23514', format(
  $q$INSERT INTO stock_movements (sku_id, delta, reason) VALUES (%L, -1, 'sale')$q$, :S));

INSERT INTO payment_captures (id, provider, capture_id, attempt_id, order_id, amount_paise, currency, disposition)
VALUES (:C1, 'fake', 'cap_1', :A1, :O1, 11800, 'INR', 'APPLIED');
SELECT pg_temp.must_fail('same gateway capture twice (L17)', '23505', format(
  $q$INSERT INTO payment_captures (provider, capture_id, attempt_id, order_id, amount_paise, currency, disposition)
     VALUES ('fake', 'cap_1', %L, %L, 11800, 'INR', 'SURPLUS')$q$, :A1, :O1));
SELECT pg_temp.must_fail('two captures paying one order', '23505', format(
  $q$INSERT INTO payment_captures (provider, capture_id, attempt_id, order_id, amount_paise, currency, disposition)
     VALUES ('fake', 'cap_2', %L, %L, 11800, 'INR', 'APPLIED')$q$, :A1, :O1));
SELECT pg_temp.must_fail('orphan capture that names an order', '23514', format(
  $q$INSERT INTO payment_captures (provider, capture_id, order_id, amount_paise, currency, disposition)
     VALUES ('fake', 'cap_3', %L, 100, 'INR', 'ORPHAN')$q$, :O1));

SELECT pg_temp.must_fail('partial refund', '23503', format(
  $q$INSERT INTO refunds (payment_capture_id, amount_paise) VALUES (%L, 100)$q$, :C1));
INSERT INTO refunds (payment_capture_id, amount_paise) VALUES (:C1, 11800);
SELECT pg_temp.must_fail('second open refund', '23505', format(
  $q$INSERT INTO refunds (payment_capture_id, amount_paise) VALUES (%L, 11800)$q$, :C1));
UPDATE refunds SET status = 'FAILED';
INSERT INTO refunds (payment_capture_id, amount_paise) VALUES (:C1, 11800);
DO $$ BEGIN RAISE NOTICE 'ok   new refund after a FAILED one'; END $$;

ROLLBACK;
