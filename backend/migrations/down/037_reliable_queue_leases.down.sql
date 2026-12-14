ALTER TABLE outbox_events DROP COLUMN IF EXISTS lease_token;
ALTER TABLE outbox_events DROP COLUMN IF EXISTS locked_by;
ALTER TABLE two_way_inboxes DROP COLUMN IF EXISTS operator_telegram_user_ids;
ALTER TABLE two_way_inboxes DROP COLUMN IF EXISTS operator_cursor;
