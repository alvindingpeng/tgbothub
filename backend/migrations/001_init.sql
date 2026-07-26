-- 001_init.sql — TelegramBotHub 初始化 Schema

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- ============ 用户 ============
CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    name          TEXT,
    created_at    TIMESTAMPTZ DEFAULT NOW(),
    updated_at    TIMESTAMPTZ DEFAULT NOW()
);

-- ============ 机器人 ============
CREATE TABLE IF NOT EXISTS bots (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_enc     TEXT NOT NULL,
    username      TEXT,
    first_name    TEXT,
    status        TEXT DEFAULT 'active',  -- active / paused / error
    created_at    TIMESTAMPTZ DEFAULT NOW(),
    updated_at    TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_bots_user_id ON bots(user_id);

-- ============ 群组 ============
CREATE TABLE IF NOT EXISTS chats (
    id            BIGINT PRIMARY KEY,       -- Telegram chat_id
    bot_id        UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    title         TEXT,
    type          TEXT,                      -- group / supergroup / channel
    member_count  INT DEFAULT 0,
    created_at    TIMESTAMPTZ DEFAULT NOW(),
    updated_at    TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_chats_bot_id ON chats(bot_id);

-- ============ 技能实例 ============
CREATE TABLE IF NOT EXISTS skill_instances (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bot_id      UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    chat_id     BIGINT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    skill_id    TEXT NOT NULL,
    config      JSONB DEFAULT '{}',
    enabled     BOOLEAN DEFAULT false,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (bot_id, chat_id, skill_id)
);

CREATE INDEX IF NOT EXISTS idx_skill_instances_bot_chat ON skill_instances(bot_id, chat_id);

-- ============ 消息日志 ============
CREATE TABLE IF NOT EXISTS message_logs (
    id          BIGSERIAL PRIMARY KEY,
    bot_id      UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    chat_id     BIGINT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    user_id     BIGINT,
    username    TEXT,
    text        TEXT,
    action      TEXT,       -- deleted / banned / muted / passed / replied
    skill       TEXT,       -- 触发处理的技能 ID
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_message_logs_bot_id ON message_logs(bot_id);
CREATE INDEX IF NOT EXISTS idx_message_logs_chat_id ON message_logs(chat_id);
CREATE INDEX IF NOT EXISTS idx_message_logs_created_at ON message_logs(created_at);

-- ============ updated_at 触发器 ============
CREATE OR REPLACE FUNCTION update_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS update_users_updated_at   ON users;
DROP TRIGGER IF EXISTS update_bots_updated_at    ON bots;
DROP TRIGGER IF EXISTS update_chats_updated_at   ON chats;
DROP TRIGGER IF EXISTS update_skills_updated_at  ON skill_instances;

CREATE TRIGGER update_users_updated_at   BEFORE UPDATE ON users           FOR EACH ROW EXECUTE FUNCTION update_updated_at();
CREATE TRIGGER update_bots_updated_at    BEFORE UPDATE ON bots            FOR EACH ROW EXECUTE FUNCTION update_updated_at();
CREATE TRIGGER update_chats_updated_at   BEFORE UPDATE ON chats           FOR EACH ROW EXECUTE FUNCTION update_updated_at();
CREATE TRIGGER update_skills_updated_at  BEFORE UPDATE ON skill_instances FOR EACH ROW EXECUTE FUNCTION update_updated_at();
