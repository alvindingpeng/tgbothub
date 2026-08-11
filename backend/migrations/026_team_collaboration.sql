ALTER TABLE automation_comments ADD COLUMN IF NOT EXISTS node_id TEXT;
ALTER TABLE automation_approvals ADD COLUMN IF NOT EXISTS rejection_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE automation_approvals ADD COLUMN IF NOT EXISTS submission_count INT NOT NULL DEFAULT 1;

CREATE TABLE IF NOT EXISTS automation_draft_locks (
 rule_id UUID PRIMARY KEY REFERENCES rules(id) ON DELETE CASCADE,
 tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 version INT NOT NULL, lock_token TEXT NOT NULL UNIQUE,
 base_checksum TEXT NOT NULL DEFAULT '', expires_at TIMESTAMPTZ NOT NULL,
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_draft_locks_expiry ON automation_draft_locks(expires_at);

CREATE TABLE IF NOT EXISTS workspace_notifications (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 user_id UUID REFERENCES users(id) ON DELETE CASCADE, kind TEXT NOT NULL, title TEXT NOT NULL, body TEXT NOT NULL DEFAULT '',
 resource_type TEXT, resource_id TEXT, read_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_notifications_user ON workspace_notifications(tenant_id,user_id,created_at DESC);

ALTER TABLE workspace_members ADD COLUMN IF NOT EXISTS can_edit BOOLEAN;
ALTER TABLE workspace_members ADD COLUMN IF NOT EXISTS can_publish BOOLEAN;
UPDATE workspace_members SET can_edit=role IN('owner','admin','operator'),can_publish=role IN('owner','admin')
WHERE can_edit IS NULL OR can_publish IS NULL;
ALTER TABLE workspace_members ALTER COLUMN can_edit SET DEFAULT FALSE;
ALTER TABLE workspace_members ALTER COLUMN can_publish SET DEFAULT FALSE;
