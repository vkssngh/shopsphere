-- Checks that the database rejects bad cart and stock data. Everything is rolled back.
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
VALUES ('00000000-0000-0000-0000-0000000000d1', 'cart-test@example.com', 'x');
INSERT INTO categories (id, name, slug) VALUES ('00000000-0000-0000-0000-0000000000c1', 'T', 'cart-test');
INSERT INTO tax_classes (id, name) VALUES ('00000000-0000-0000-0000-0000000000a1', 'cart-test');
INSERT INTO products (id, category_id, tax_class_id, name, slug)
VALUES ('00000000-0000-0000-0000-0000000000b1', '00000000-0000-0000-0000-0000000000c1',
        '00000000-0000-0000-0000-0000000000a1', 'T', 'cart-test');
INSERT INTO skus (id, product_id, code, name, price_paise)
VALUES ('00000000-0000-0000-0000-0000000000e1', '00000000-0000-0000-0000-0000000000b1', 'CART-TEST', 'M', 100);
INSERT INTO inventory (sku_id, on_hand, reserved) VALUES ('00000000-0000-0000-0000-0000000000e1', 5, 5);
INSERT INTO carts (id, user_id)
VALUES ('00000000-0000-0000-0000-0000000000f1', '00000000-0000-0000-0000-0000000000d1');
INSERT INTO cart_items (cart_id, sku_id, quantity)
VALUES ('00000000-0000-0000-0000-0000000000f1', '00000000-0000-0000-0000-0000000000e1', 2);
INSERT INTO cart_merges (user_id, merge_id, items_hash)
VALUES ('00000000-0000-0000-0000-0000000000d1', '00000000-0000-0000-0000-0000000000f9', sha256('items'));

SELECT pg_temp.must_fail('reserve more than on_hand', '23514',
  $q$UPDATE inventory SET reserved = reserved + 1$q$);
SELECT pg_temp.must_fail('negative reserved', '23514',
  $q$UPDATE inventory SET reserved = -1$q$);
SELECT pg_temp.must_fail('on_hand lowered below reserved', '23514',
  $q$UPDATE inventory SET on_hand = 4$q$);
SELECT pg_temp.must_fail('stock movement of zero', '23514',
  $q$INSERT INTO stock_movements (sku_id, delta, reason)
     VALUES ('00000000-0000-0000-0000-0000000000e1', 0, 'restock')$q$);
SELECT pg_temp.must_fail('second cart for one user', '23505',
  $q$INSERT INTO carts (user_id) VALUES ('00000000-0000-0000-0000-0000000000d1')$q$);
SELECT pg_temp.must_fail('same SKU on two lines', '23505',
  $q$INSERT INTO cart_items (cart_id, sku_id, quantity)
     VALUES ('00000000-0000-0000-0000-0000000000f1', '00000000-0000-0000-0000-0000000000e1', 1)$q$);
SELECT pg_temp.must_fail('quantity zero', '23514',
  $q$UPDATE cart_items SET quantity = 0$q$);
SELECT pg_temp.must_fail('same merge_id twice', '23505',
  $q$INSERT INTO cart_merges (user_id, merge_id, items_hash)
     VALUES ('00000000-0000-0000-0000-0000000000d1', '00000000-0000-0000-0000-0000000000f9', sha256('other'))$q$);

ROLLBACK;
