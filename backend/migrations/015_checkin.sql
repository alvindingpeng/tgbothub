-- 015: 签到系统技能（checkin）
-- 签到记录表：每用户每群每天一条
CREATE TABLE IF NOT EXISTS checkin_records (
    id BIGSERIAL PRIMARY KEY,
    bot_id TEXT NOT NULL,
    chat_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    user_name TEXT NOT NULL DEFAULT '',
    checkin_date DATE NOT NULL,
    points INT NOT NULL DEFAULT 0,
    streak INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (bot_id, chat_id, user_id, checkin_date)
);
CREATE INDEX IF NOT EXISTS idx_checkin_records_chat_date ON checkin_records (bot_id, chat_id, checkin_date);

-- 用户积分累计表：每用户每群一条
CREATE TABLE IF NOT EXISTS user_points (
    bot_id TEXT NOT NULL,
    chat_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    user_name TEXT NOT NULL DEFAULT '',
    points BIGINT NOT NULL DEFAULT 0,
    total_checkins INT NOT NULL DEFAULT 0,
    current_streak INT NOT NULL DEFAULT 0,
    best_streak INT NOT NULL DEFAULT 0,
    last_checkin DATE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (bot_id, chat_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_user_points_rank ON user_points (bot_id, chat_id, points DESC);

COMMENT ON TABLE checkin_records IS '签到技能：每日签到流水';
COMMENT ON TABLE user_points IS '签到技能：用户积分累计';
