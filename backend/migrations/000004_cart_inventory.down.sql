BEGIN;

-- Children first, because of the foreign keys. All rows are lost.
DROP TABLE cart_merges;
DROP TABLE cart_items;
DROP TABLE carts;
DROP TABLE stock_movements;
DROP TABLE inventory;

COMMIT;
