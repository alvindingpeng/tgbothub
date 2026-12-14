ALTER TABLE outbox_events ADD COLUMN IF NOT EXISTS locked_by TEXT;
ALTER TABLE outbox_events ADD COLUMN IF NOT EXISTS lease_token BIGINT NOT NULL DEFAULT 0;
ALTER TABLE two_way_inboxes ADD COLUMN IF NOT EXISTS operator_telegram_user_ids BIGINT[] NOT NULL DEFAULT '{}';
ALTER TABLE two_way_inboxes ADD COLUMN IF NOT EXISTS operator_cursor BIGINT NOT NULL DEFAULT 0;
UPDATE two_way_inboxes SET operator_telegram_user_ids=ARRAY[owner_telegram_user_id] WHERE cardinality(operator_telegram_user_ids)=0;
