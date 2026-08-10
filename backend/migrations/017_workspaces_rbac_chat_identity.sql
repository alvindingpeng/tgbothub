-- Workspaces, memberships, RBAC foundation, tenant-scoped chats and audit logs.

INSERT INTO tenants (id, name, plan, created_at)
SELECT id, COALESCE(NULLIF(name, ''), split_part(email, '@', 1)), plan, created_at
FROM users
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS workspace_members (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL DEFAULT 'viewer'
        CHECK (role IN ('owner', 'admin', 'operator', 'viewer')),
    invited_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, user_id)
);

INSERT INTO workspace_members (tenant_id, user_id, role)
SELECT id, id, 'owner' FROM users
ON CONFLICT (tenant_id, user_id) DO NOTHING;

ALTER TABLE bots ADD COLUMN IF NOT EXISTS tenant_id UUID;
UPDATE bots SET tenant_id = user_id WHERE tenant_id IS NULL;
ALTER TABLE bots ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE bots DROP CONSTRAINT IF EXISTS bots_tenant_id_fkey;
ALTER TABLE bots ADD CONSTRAINT bots_tenant_id_fkey
    FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_bots_tenant_id ON bots(tenant_id);

ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS tenant_id UUID;
UPDATE audit_logs al SET tenant_id = b.tenant_id
FROM bots b WHERE al.tenant_id IS NULL AND al.target_type = 'bot' AND al.target_id = b.id::text;
CREATE INDEX IF NOT EXISTS idx_audit_logs_tenant_created
    ON audit_logs(tenant_id, created_at DESC);

-- Telegram chat IDs are unique only within one bot, not globally.
ALTER TABLE skill_instances DROP CONSTRAINT IF EXISTS skill_instances_chat_id_fkey;
ALTER TABLE message_logs DROP CONSTRAINT IF EXISTS message_logs_chat_id_fkey;
ALTER TABLE command_settings DROP CONSTRAINT IF EXISTS command_settings_chat_id_fkey;
ALTER TABLE button_panels DROP CONSTRAINT IF EXISTS button_panels_chat_id_fkey;
ALTER TABLE chats DROP CONSTRAINT IF EXISTS chats_pkey;
ALTER TABLE chats ADD PRIMARY KEY (bot_id, id);

ALTER TABLE skill_instances ADD CONSTRAINT skill_instances_bot_chat_fkey
    FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE message_logs ADD CONSTRAINT message_logs_bot_chat_fkey
    FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE command_settings ADD CONSTRAINT command_settings_bot_chat_fkey
    FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE button_panels ADD CONSTRAINT button_panels_bot_chat_fkey
    FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON UPDATE CASCADE ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS worker_tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'dead')),
    attempts INT NOT NULL DEFAULT 0,
    max_attempts INT NOT NULL DEFAULT 5,
    available_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    locked_at TIMESTAMPTZ,
    locked_by TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_worker_tasks_claim
    ON worker_tasks(bot_id, status, available_at, created_at);
