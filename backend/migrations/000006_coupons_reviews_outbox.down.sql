BEGIN;

-- All rows are lost, including events that were never sent.
DROP TABLE outbox_events;
DROP TABLE reviews;
DROP TABLE coupon_redemptions;
DROP TABLE coupons;

COMMIT;
