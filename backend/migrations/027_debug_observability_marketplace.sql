ALTER TABLE automation_versions ADD COLUMN IF NOT EXISTS schema_version INT NOT NULL DEFAULT 1;
ALTER TABLE automation_runs ADD COLUMN IF NOT EXISTS request_id TEXT;
CREATE TABLE IF NOT EXISTS automation_run_steps (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), run_id UUID NOT NULL REFERENCES automation_runs(id) ON DELETE CASCADE,
 node_id TEXT NOT NULL, position INT NOT NULL, action_type TEXT NOT NULL, status TEXT NOT NULL,
 input JSONB NOT NULL DEFAULT '{}', output JSONB, duration_ms BIGINT NOT NULL DEFAULT 0, error TEXT,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), UNIQUE(run_id,position)
);
CREATE INDEX IF NOT EXISTS idx_run_steps_run ON automation_run_steps(run_id,position);

ALTER TABLE marketplace_packages ADD COLUMN IF NOT EXISTS revoked_at TIMESTAMPTZ;
ALTER TABLE marketplace_packages ADD COLUMN IF NOT EXISTS revoke_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE marketplace_packages ADD COLUMN IF NOT EXISTS compatible_core TEXT NOT NULL DEFAULT '*';
ALTER TABLE marketplace_packages ADD COLUMN IF NOT EXISTS price NUMERIC(12,2) NOT NULL DEFAULT 0;
ALTER TABLE marketplace_installs ADD COLUMN IF NOT EXISTS locked_version TEXT;
ALTER TABLE marketplace_installs ADD COLUMN IF NOT EXISTS auto_update BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE IF NOT EXISTS marketplace_ratings (
 tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE, package_id UUID NOT NULL REFERENCES marketplace_packages(id) ON DELETE CASCADE,
 rating INT NOT NULL CHECK(rating BETWEEN 1 AND 5), review TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 PRIMARY KEY(tenant_id,package_id)
);
CREATE TABLE IF NOT EXISTS marketplace_revenue (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),package_id UUID NOT NULL REFERENCES marketplace_packages(id),tenant_id UUID NOT NULL REFERENCES tenants(id),
 gross NUMERIC(12,2) NOT NULL,publisher_share NUMERIC(12,2) NOT NULL,platform_share NUMERIC(12,2) NOT NULL,currency TEXT NOT NULL DEFAULT 'CNY',
 provider TEXT NOT NULL,provider_transaction_id TEXT NOT NULL UNIQUE,created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),UNIQUE(package_id,tenant_id)
);
