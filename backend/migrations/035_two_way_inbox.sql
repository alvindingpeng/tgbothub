CREATE TABLE IF NOT EXISTS two_way_inboxes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    owner_telegram_user_id BIGINT NOT NULL CHECK (owner_telegram_user_id > 0),
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    welcome_message TEXT NOT NULL DEFAULT '',
    rate_limit_per_minute INT NOT NULL DEFAULT 10 CHECK (rate_limit_per_minute BETWEEN 1 AND 60),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, bot_id)
);

CREATE TABLE IF NOT EXISTS two_way_conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    inbox_id UUID NOT NULL REFERENCES two_way_inboxes(id) ON DELETE CASCADE,
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    telegram_user_id BIGINT NOT NULL,
    telegram_chat_id BIGINT NOT NULL,
    username TEXT NOT NULL DEFAULT '',
    display_name TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    last_message_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (inbox_id, telegram_user_id)
);

CREATE TABLE IF NOT EXISTS two_way_message_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    conversation_id UUID NOT NULL REFERENCES two_way_conversations(id) ON DELETE CASCADE,
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    direction TEXT NOT NULL CHECK (direction IN ('customer_to_operator', 'operator_to_customer')),
    source_chat_id BIGINT NOT NULL,
    source_message_id INT NOT NULL,
    target_chat_id BIGINT,
    target_message_id INT,
    delivery_status TEXT NOT NULL DEFAULT 'pending' CHECK (delivery_status IN ('pending', 'delivered', 'failed')),
    error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    delivered_at TIMESTAMPTZ,
    UNIQUE (bot_id, source_chat_id, source_message_id)
);

CREATE INDEX IF NOT EXISTS idx_two_way_reply_lookup
    ON two_way_message_links(bot_id, target_chat_id, target_message_id);
CREATE INDEX IF NOT EXISTS idx_two_way_conversation_recent
    ON two_way_conversations(inbox_id, last_message_at DESC);

CREATE TABLE IF NOT EXISTS two_way_blocked_users (
    inbox_id UUID NOT NULL REFERENCES two_way_inboxes(id) ON DELETE CASCADE,
    telegram_user_id BIGINT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (inbox_id, telegram_user_id)
);
