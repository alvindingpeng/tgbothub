ALTER TABLE commerce_orders ADD COLUMN telegram_request_id TEXT;
CREATE UNIQUE INDEX commerce_order_request ON commerce_orders (bot_id,chat_id,telegram_user_id,telegram_request_id)
    WHERE telegram_request_id IS NOT NULL;
