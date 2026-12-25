ALTER TABLE bot_runtime_leases ADD COLUMN worker_seen_at TIMESTAMPTZ,
 ADD COLUMN checked_at TIMESTAMPTZ, ADD COLUMN webhook_state TEXT NOT NULL DEFAULT 'unknown',
 ADD COLUMN pending_updates INTEGER, ADD COLUMN check_requested BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE chat_health (
 bot_id UUID NOT NULL, chat_id BIGINT NOT NULL, owner_id TEXT NOT NULL, checked_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 version INTEGER NOT NULL, user_menu TEXT NOT NULL, admin_menu TEXT NOT NULL, blocked_skills TEXT[] NOT NULL,
 PRIMARY KEY(bot_id,chat_id), FOREIGN KEY(bot_id,chat_id) REFERENCES chats(bot_id,id) ON DELETE CASCADE ON UPDATE CASCADE
);
