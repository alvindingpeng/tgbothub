CREATE TABLE IF NOT EXISTS workspace_invites (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 email TEXT NOT NULL, role TEXT NOT NULL CHECK(role IN('admin','operator','viewer')), token_hash TEXT NOT NULL UNIQUE,
 invited_by UUID REFERENCES users(id) ON DELETE SET NULL, expires_at TIMESTAMPTZ NOT NULL, accepted_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_workspace_invites_tenant ON workspace_invites(tenant_id,created_at DESC);

CREATE TABLE IF NOT EXISTS automation_comments (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 rule_id UUID NOT NULL REFERENCES rules(id) ON DELETE CASCADE, version INT, author_id UUID REFERENCES users(id) ON DELETE SET NULL,
 body TEXT NOT NULL CHECK(length(body) BETWEEN 1 AND 4000), resolved BOOLEAN NOT NULL DEFAULT FALSE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_automation_comments_rule ON automation_comments(rule_id,created_at);

CREATE TABLE IF NOT EXISTS automation_approvals (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 rule_id UUID NOT NULL REFERENCES rules(id) ON DELETE CASCADE, version INT NOT NULL,
 status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN('pending','approved','rejected','cancelled')),
 requested_by UUID REFERENCES users(id) ON DELETE SET NULL, reviewed_by UUID REFERENCES users(id) ON DELETE SET NULL,
 note TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), reviewed_at TIMESTAMPTZ,
 UNIQUE(rule_id,version)
);

CREATE TABLE IF NOT EXISTS alert_channels (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 name TEXT NOT NULL, kind TEXT NOT NULL CHECK(kind IN('telegram','webhook','email')), config_enc TEXT NOT NULL,
 severities TEXT[] NOT NULL DEFAULT ARRAY['warning','critical'], enabled BOOLEAN NOT NULL DEFAULT TRUE,
 created_by UUID REFERENCES users(id) ON DELETE SET NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), UNIQUE(tenant_id,name)
);

CREATE TABLE IF NOT EXISTS plan_prices (
 plan TEXT NOT NULL, period TEXT NOT NULL CHECK(period IN('monthly','yearly')), currency TEXT NOT NULL DEFAULT 'CNY',
 amount NUMERIC(12,2) NOT NULL CHECK(amount>=0), active BOOLEAN NOT NULL DEFAULT TRUE, PRIMARY KEY(plan,period,currency)
);
INSERT INTO plan_prices(plan,period,currency,amount) VALUES
 ('free','monthly','CNY',0),('pro','monthly','CNY',29.90),('pro','yearly','CNY',299),
 ('enterprise','monthly','CNY',99.90),('enterprise','yearly','CNY',999)
ON CONFLICT DO NOTHING;
INSERT INTO plan_features(plan,feature_key,feature_value) VALUES
 ('free','max_automations','5'),('pro','max_automations','100'),('enterprise','max_automations','-1'),
 ('free','monthly_executions','1000'),('pro','monthly_executions','100000'),('enterprise','monthly_executions','-1')
ON CONFLICT(plan,feature_key) DO NOTHING;

ALTER TABLE orders ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES tenants(id) ON DELETE SET NULL;
UPDATE orders SET tenant_id=user_id WHERE tenant_id IS NULL;
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS billing_period TEXT NOT NULL DEFAULT 'monthly';
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS currency TEXT NOT NULL DEFAULT 'CNY';

ALTER TABLE marketplace_packages ADD COLUMN IF NOT EXISTS public_key TEXT;
ALTER TABLE marketplace_packages ADD COLUMN IF NOT EXISTS artifact_sha256 TEXT;
ALTER TABLE marketplace_packages ADD COLUMN IF NOT EXISTS scan_report JSONB;
ALTER TABLE marketplace_packages ADD COLUMN IF NOT EXISTS reviewed_by UUID REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE marketplace_packages ADD COLUMN IF NOT EXISTS reviewed_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS plugin_executions (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 package_id UUID NOT NULL REFERENCES marketplace_packages(id) ON DELETE CASCADE, status TEXT NOT NULL,
 exit_code INT, duration_ms BIGINT, error TEXT, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
