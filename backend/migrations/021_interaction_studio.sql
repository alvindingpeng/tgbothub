CREATE TABLE IF NOT EXISTS interaction_configs (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    chat_id BIGINT NOT NULL,
    config JSONB NOT NULL,
    checksum TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 0,
    updated_by UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (bot_id, chat_id),
    FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS interaction_versions (
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    chat_id BIGINT NOT NULL,
    version INTEGER NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('published', 'superseded')),
    config JSONB NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    checksum TEXT NOT NULL,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    PRIMARY KEY (bot_id, chat_id, version),
    FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_interaction_versions_scope
    ON interaction_versions(bot_id, chat_id, version DESC);
