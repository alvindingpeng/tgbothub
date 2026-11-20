-- Security boundaries and node runtime state. Expand-only migration.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS token_version BIGINT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS auth_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    user_agent TEXT NOT NULL DEFAULT '',
    client_ip TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_user_active
    ON auth_sessions(user_id, expires_at) WHERE revoked_at IS NULL;

ALTER TABLE nodes
    ADD COLUMN IF NOT EXISTS token_rotated_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS token_issued_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_ack_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS ack_kind TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ack_ref TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ack_payload JSONB NOT NULL DEFAULT '{}';

UPDATE nodes SET last_ack_at = last_heartbeat WHERE last_ack_at IS NULL;

CREATE TABLE IF NOT EXISTS node_migrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    source_node_id TEXT NOT NULL,
    target_node_id TEXT NOT NULL,
    target_fencing_token BIGINT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'pending',
    error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT NOW() + INTERVAL '2 minutes',
    completed_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_node_migrations_one_active
    ON node_migrations(bot_id) WHERE status IN ('pending', 'starting_target', 'running');
CREATE INDEX IF NOT EXISTS idx_node_migrations_status_expiry
    ON node_migrations(status, expires_at);
