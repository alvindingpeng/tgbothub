DROP TABLE IF EXISTS chat_health;
ALTER TABLE bot_runtime_leases DROP COLUMN worker_seen_at, DROP COLUMN checked_at, DROP COLUMN webhook_state, DROP COLUMN pending_updates, DROP COLUMN check_requested;
