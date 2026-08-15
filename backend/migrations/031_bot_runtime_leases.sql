CREATE TABLE IF NOT EXISTS bot_runtime_leases (
    bot_id UUID PRIMARY KEY REFERENCES bots(id) ON DELETE CASCADE,
    node_id TEXT NOT NULL,
    owner_id TEXT NOT NULL,
    fencing_token BIGINT NOT NULL DEFAULT 1,
    expires_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_bot_runtime_leases_expiry
    ON bot_runtime_leases(expires_at);
