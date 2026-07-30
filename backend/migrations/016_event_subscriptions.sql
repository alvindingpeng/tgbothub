-- 016_event_subscriptions.sql — R7 开放 API：事件订阅（webhook 推送）
-- 将群事件（成员加入/离开、规则命中、消息）推送到租户配置的外部 URL。
-- secret 用于 HMAC-SHA256 签名（X-Signature），命名含 secret 以命中 isSensitiveKey 脱敏纪律。

CREATE TABLE IF NOT EXISTS event_subscriptions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    bot_id        UUID REFERENCES bots(id) ON DELETE CASCADE, -- NULL = 该租户全部 bot
    name          TEXT NOT NULL DEFAULT '',
    url           TEXT NOT NULL,
    secret        TEXT NOT NULL DEFAULT '',                   -- HMAC-SHA256 签名密钥（可空=不签名）
    events        TEXT[] NOT NULL DEFAULT '{}',               -- 订阅事件: member_join/member_leave/rule_matched/message
    enabled       BOOLEAN NOT NULL DEFAULT TRUE,
    fail_count    INTEGER NOT NULL DEFAULT 0,                 -- 连续失败次数（连续失败过多自动停用）
    last_pushed_at TIMESTAMPTZ,
    last_error    TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_event_subs_tenant ON event_subscriptions(tenant_id);
CREATE INDEX IF NOT EXISTS idx_event_subs_bot ON event_subscriptions(bot_id) WHERE bot_id IS NOT NULL;
