-- 007: RSS 订阅持久化（闭合 P1-4 的 RSSFeed 独立调度）
-- 将 RSS 订阅从纯 Redis 迁移到 PostgreSQL 作为数据源；Redis 仅作读缓存。
-- 这样 Redis 重启/丢失后，订阅不会丢失，且调度器可从 DB 扫描到期订阅主动推送。

CREATE TABLE IF NOT EXISTS rss_feeds (
    id BIGSERIAL PRIMARY KEY,
    bot_id TEXT NOT NULL,
    chat_id BIGINT NOT NULL,
    url TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    last_entry_guid TEXT NOT NULL DEFAULT '',
    last_checked BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (bot_id, chat_id, url)
);

CREATE INDEX IF NOT EXISTS idx_rss_feeds_bot_chat ON rss_feeds (bot_id, chat_id);
