ALTER TABLE commerce_orders
  DROP CONSTRAINT commerce_orders_delivery_status_check,
  ADD CONSTRAINT commerce_orders_delivery_status_check
    CHECK (delivery_status IN ('pending','reserved','delivered','claimed','failed','sending','unknown'));

ALTER TABLE commerce_pickup_codes
  ADD COLUMN delivery_attempts INTEGER NOT NULL DEFAULT 0,
  ADD COLUMN delivery_last_error TEXT NOT NULL DEFAULT '';
