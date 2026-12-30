UPDATE commerce_orders SET delivery_status='failed' WHERE delivery_status IN ('sending','unknown');
ALTER TABLE commerce_orders
  DROP CONSTRAINT commerce_orders_delivery_status_check,
  ADD CONSTRAINT commerce_orders_delivery_status_check
    CHECK (delivery_status IN ('pending','reserved','delivered','claimed','failed'));
ALTER TABLE commerce_pickup_codes
  DROP COLUMN delivery_last_error,
  DROP COLUMN delivery_attempts;
