-- Registration consistency and operational control-plane durability.

UPDATE users SET email=LOWER(TRIM(email));
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_lower_unique ON users(LOWER(email));

-- Repair historical personal workspaces created before transactional registration.
INSERT INTO tenants(id,name,plan,created_at)
SELECT u.id,COALESCE(NULLIF(u.name,''),split_part(u.email,'@',1)),u.plan,u.created_at
FROM users u LEFT JOIN tenants t ON t.id=u.id WHERE t.id IS NULL
ON CONFLICT(id) DO NOTHING;
INSERT INTO workspace_members(tenant_id,user_id,role)
SELECT u.id,u.id,'owner' FROM users u JOIN tenants t ON t.id=u.id
LEFT JOIN workspace_members wm ON wm.tenant_id=u.id AND wm.user_id=u.id
WHERE wm.user_id IS NULL ON CONFLICT DO NOTHING;

ALTER TABLE worker_tasks ADD COLUMN IF NOT EXISTS idempotency_key TEXT NOT NULL DEFAULT '';
ALTER TABLE worker_tasks ADD COLUMN IF NOT EXISTS completed_at TIMESTAMPTZ;
CREATE UNIQUE INDEX IF NOT EXISTS idx_worker_tasks_active_idempotency
ON worker_tasks(bot_id,kind,idempotency_key)
WHERE idempotency_key<>'' AND status IN ('pending','running');

CREATE TABLE IF NOT EXISTS bot_migrations (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
 source_node_id TEXT REFERENCES nodes(id), target_node_id TEXT NOT NULL REFERENCES nodes(id),
 status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','stopping_source','starting_target','verifying','succeeded','rolling_back','failed')),
 error TEXT NOT NULL DEFAULT '', created_by UUID REFERENCES users(id) ON DELETE SET NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), completed_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_bot_migrations_active ON bot_migrations(bot_id)
WHERE status NOT IN ('succeeded','failed');

ALTER TABLE ops_alerts ADD COLUMN IF NOT EXISTS dedupe_key TEXT NOT NULL DEFAULT '';
ALTER TABLE ops_alerts ADD COLUMN IF NOT EXISTS occurrence_count BIGINT NOT NULL DEFAULT 1;
ALTER TABLE ops_alerts ADD COLUMN IF NOT EXISTS last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE ops_alerts ADD COLUMN IF NOT EXISTS muted_until TIMESTAMPTZ;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ops_alerts_active_dedupe ON ops_alerts(tenant_id,dedupe_key)
WHERE dedupe_key<>'' AND status IN ('open','acknowledged');

CREATE TABLE IF NOT EXISTS alert_deliveries (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), alert_id UUID REFERENCES ops_alerts(id) ON DELETE CASCADE,
 tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 channel_id UUID REFERENCES alert_channels(id) ON DELETE SET NULL, status TEXT NOT NULL DEFAULT 'pending',
 attempts INT NOT NULL DEFAULT 0, max_attempts INT NOT NULL DEFAULT 5, available_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 last_error TEXT NOT NULL DEFAULT '', delivered_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_alert_deliveries_claim ON alert_deliveries(status,available_at,created_at);
