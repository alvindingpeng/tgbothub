-- 004_user_system.sql — 用户角色、会员等级、系统设置

-- ============ 用户角色 & 会员等级 ============
ALTER TABLE users ADD COLUMN IF NOT EXISTS role TEXT DEFAULT 'user';
ALTER TABLE users ADD COLUMN IF NOT EXISTS plan TEXT DEFAULT 'trial';
ALTER TABLE users ADD COLUMN IF NOT EXISTS plan_expires_at TIMESTAMPTZ;

-- 设置 klarns@gmail.com 为管理员
UPDATE users SET role = 'admin' WHERE email = 'klarns@gmail.com';

-- ============ 系统设置（键值对） ============
CREATE TABLE IF NOT EXISTS system_settings (
    key         TEXT PRIMARY KEY,
    value       TEXT NOT NULL DEFAULT '',
    updated_by  UUID REFERENCES users(id),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

-- 初始化默认设置
INSERT INTO system_settings (key, value) VALUES
    ('system_name', 'TelegramBotHub'),
    ('system_description', '智能 Telegram 群组管理平台'),
    ('default_plan', 'trial'),
    ('maintenance_mode', 'false'),
    ('plan_trial_max_bots', '2'),
    ('plan_trial_max_chats', '5'),
    ('plan_silver_max_bots', '10'),
    ('plan_silver_max_chats', '50'),
    ('plan_gold_max_bots', '-1'),
    ('plan_gold_max_chats', '-1')
ON CONFLICT (key) DO NOTHING;
