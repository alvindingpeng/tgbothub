-- 006: 定时任务持久化 (P0)
-- 将定时消息与提醒从纯 Redis 存储迁移为 PostgreSQL 持久化 + Redis 缓存。
-- 服务/Redis 重启后可从数据库恢复，数据不再丢失。

-- 定时消息 (scheduled-messages 技能)
CREATE TABLE IF NOT EXISTS scheduled_messages (
    id          TEXT PRIMARY KEY,
    bot_id      TEXT NOT NULL,
    chat_id     BIGINT NOT NULL,
    text        TEXT NOT NULL,
    time_type   TEXT NOT NULL,               -- once / daily / weekly
    time_value  TEXT NOT NULL,               -- 原始时间描述
    next_run    BIGINT NOT NULL,             -- unix timestamp
    created_by  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sched_msgs_bot_chat ON scheduled_messages (bot_id, chat_id);
CREATE INDEX IF NOT EXISTS idx_sched_msgs_next_run ON scheduled_messages (next_run);

-- 个人提醒 (reminder 技能)
CREATE TABLE IF NOT EXISTS reminders (
    id          BIGSERIAL PRIMARY KEY,
    bot_id      TEXT NOT NULL,
    chat_id     BIGINT NOT NULL,
    user_id     BIGINT NOT NULL,
    username    TEXT NOT NULL DEFAULT '',
    text        TEXT NOT NULL,
    remind_at   BIGINT NOT NULL,             -- unix timestamp
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_reminders_bot_chat ON reminders (bot_id, chat_id);
CREATE INDEX IF NOT EXISTS idx_reminders_remind_at ON reminders (remind_at);
