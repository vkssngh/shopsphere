BEGIN;

-- All order and payment history is lost. "up" brings the tables back, not the rows.
DROP TABLE webhook_events;
DROP TABLE refunds;
DROP TABLE payment_captures;
DROP TABLE payment_attempts;
ALTER TABLE stock_movements
    DROP CONSTRAINT stock_movements_once_per_order,
    DROP CONSTRAINT stock_movements_sale_has_order,
    DROP COLUMN order_id;
DROP TABLE reservations;
DROP TABLE order_status_history;
DROP TABLE order_items;
DROP TABLE checkout_keys;
DROP TABLE orders;
DROP TABLE addresses;
DROP DOMAIN order_status;

COMMIT;
