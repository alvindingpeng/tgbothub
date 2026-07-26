-- 002_rules.sql — 规则引擎 + API Keys + 报表
-- Phase 2 扩展迁移

-- ============ 规则引擎 ============

CREATE TABLE IF NOT EXISTS rules (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL,
    bot_id      UUID,
    chat_id     BIGINT,
    name        TEXT NOT NULL,
    description TEXT DEFAULT '',
    trigger     JSONB NOT NULL DEFAULT '{}',     -- 触发器定义
    conditions  JSONB NOT NULL DEFAULT '[]',     -- 条件列表 (AND/OR 组合)
    actions     JSONB NOT NULL DEFAULT '[]',     -- 动作列表
    priority    INT DEFAULT 0,
    enabled     BOOLEAN DEFAULT true,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_rules_tenant ON rules(tenant_id);
CREATE INDEX IF NOT EXISTS idx_rules_bot ON rules(bot_id);
CREATE INDEX IF NOT EXISTS idx_rules_enabled ON rules(enabled);

-- ============ 规则执行日志 ============

CREATE TABLE IF NOT EXISTS rule_logs (
    id          BIGSERIAL PRIMARY KEY,
    rule_id     UUID REFERENCES rules(id) ON DELETE SET NULL,
    bot_id      UUID,
    chat_id     BIGINT,
    user_id     BIGINT,
    username    TEXT,
    trigger_type TEXT NOT NULL,
    matched     BOOLEAN DEFAULT false,
    action_taken TEXT,
    detail      TEXT,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_rule_logs_rule ON rule_logs(rule_id);
CREATE INDEX IF NOT EXISTS idx_rule_logs_created ON rule_logs(created_at);

-- ============ API Keys ============

CREATE TABLE IF NOT EXISTS api_keys (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL,
    name        TEXT NOT NULL,
    key_hash    TEXT NOT NULL UNIQUE,
    key_prefix  TEXT NOT NULL,          -- 前8位用于展示: "tbh_sk_xxxx..."
    permissions JSONB DEFAULT '[]',     -- ["read:bots","write:skills",...]
    rate_limit  INT DEFAULT 60,         -- 每分钟请求数
    last_used_at TIMESTAMPTZ,
    expires_at  TIMESTAMPTZ,
    enabled     BOOLEAN DEFAULT true,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_api_keys_tenant ON api_keys(tenant_id);

-- ============ 用量统计 ============

CREATE TABLE IF NOT EXISTS usage_records (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL,
    metric      TEXT NOT NULL,            -- messages_processed / api_calls / ai_tokens
    value       BIGINT DEFAULT 0,
    period      DATE NOT NULL,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_usage_tenant_period ON usage_records(tenant_id, period);

-- ============ 订阅与计费 ============

CREATE TABLE IF NOT EXISTS subscriptions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL UNIQUE,
    plan            TEXT DEFAULT 'free',   -- free / pro / business / enterprise
    status          TEXT DEFAULT 'active',
    stripe_sub_id   TEXT,
    stripe_customer_id TEXT,
    current_period_start TIMESTAMPTZ,
    current_period_end   TIMESTAMPTZ,
    cancel_at_period_end BOOLEAN DEFAULT false,
    created_at      TIMESTAMPTZ DEFAULT NOW(),
    updated_at      TIMESTAMPTZ DEFAULT NOW()
);

-- ============ 租户表 ============

CREATE TABLE IF NOT EXISTS tenants (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    plan        TEXT DEFAULT 'free',
    created_at  TIMESTAMPTZ DEFAULT NOW()
);
