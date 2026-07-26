-- 003_commands.sql: 命令权限管理 + 按钮面板

-- 命令可见性/权限设置（每个 bot + chat 粒度）
CREATE TABLE IF NOT EXISTS command_settings (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bot_id       UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    chat_id      BIGINT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    skill_id     TEXT NOT NULL,
    command_name TEXT NOT NULL,
    admin_only   BOOLEAN DEFAULT false,
    visible      BOOLEAN DEFAULT true,
    in_menu      BOOLEAN DEFAULT true,
    created_at   TIMESTAMPTZ DEFAULT NOW(),
    updated_at   TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (bot_id, chat_id, command_name)
);
CREATE INDEX IF NOT EXISTS idx_command_settings_bot_chat ON command_settings(bot_id, chat_id);

-- 按钮面板配置（每个 bot + chat 一条）
CREATE TABLE IF NOT EXISTS button_panels (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bot_id     UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    chat_id    BIGINT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    enabled    BOOLEAN DEFAULT false,
    buttons    JSONB DEFAULT '[]',
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (bot_id, chat_id)
);
