-- 005_payment_plans.sql — 支付配置 + 订单 + 等级功能

-- 支付渠道配置
CREATE TABLE IF NOT EXISTS payment_configs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel     TEXT NOT NULL,
    enabled     BOOLEAN DEFAULT false,
    config      JSONB DEFAULT '{}',
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

-- 订单记录
CREATE TABLE IF NOT EXISTS orders (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id),
    plan            TEXT NOT NULL,
    amount          DECIMAL(10,2) NOT NULL,
    currency        TEXT DEFAULT 'CNY',
    channel         TEXT NOT NULL,
    status          TEXT DEFAULT 'pending',
    paid_at         TIMESTAMPTZ,
    created_at      TIMESTAMPTZ DEFAULT NOW()
);

-- 等级功能权限配置
CREATE TABLE IF NOT EXISTS plan_features (
    plan          TEXT NOT NULL,
    feature_key   TEXT NOT NULL,
    feature_value TEXT NOT NULL,
    PRIMARY KEY (plan, feature_key)
);

INSERT INTO plan_features (plan, feature_key, feature_value) VALUES
    ('trial','max_bots','2'), ('trial','max_chats','5'), ('trial','ai_assistant','false'),
    ('trial','price_monthly','0'), ('trial','price_yearly','0'),
    ('silver','max_bots','10'), ('silver','max_chats','50'), ('silver','ai_assistant','false'),
    ('silver','price_monthly','29.9'), ('silver','price_yearly','299'),
    ('gold','max_bots','-1'), ('gold','max_chats','-1'), ('gold','ai_assistant','true'),
    ('gold','price_monthly','99.9'), ('gold','price_yearly','999')
ON CONFLICT (plan, feature_key) DO NOTHING;
