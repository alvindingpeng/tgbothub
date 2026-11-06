DROP TABLE IF EXISTS commerce_payment_events;
DROP TABLE IF EXISTS commerce_pickup_codes;
ALTER TABLE commerce_inventory_items DROP CONSTRAINT IF EXISTS commerce_inventory_order_fk;
DROP TABLE IF EXISTS commerce_orders;
DROP TABLE IF EXISTS commerce_inventory_items;
DROP TABLE IF EXISTS commerce_products;
DROP TABLE IF EXISTS commerce_categories;
DROP TABLE IF EXISTS commerce_stores;
