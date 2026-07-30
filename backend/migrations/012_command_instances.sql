-- 012: 命令多实例表 (Request 4 方案A)
-- 统一存储"一个命令多份配置"的实例（首个使用者：scheduled-messages/sched_send）。
-- 同时为会员计划补充定期发送配额：
--   max_scheduled_messages   每个群组的定期消息条数上限 (-1 = 不限)
--   max_daily_scheduled_sends 每机器人每日发送次数上限 (-1 = 不限)

BEGIN;

-- 1. 多实例表
CREATE TABLE IF NOT EXISTS command_instances (
    id          TEXT PRIMARY KEY,
    bot_id      TEXT NOT NULL,
    chat_id     BIGINT NOT NULL,
    skill_id    TEXT NOT NULL,
    command     TEXT NOT NULL,
    config      JSONB NOT NULL DEFAULT '{}',
    next_run    BIGINT NOT NULL DEFAULT 0,
    enabled     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_cmd_inst_bot_chat_cmd
    ON command_instances (bot_id, chat_id, skill_id, command);
CREATE INDEX IF NOT EXISTS idx_cmd_inst_next_run
    ON command_instances (next_run) WHERE enabled;

-- 2. 会员计划配额默认值
INSERT INTO plan_features (plan, feature_key, feature_value) VALUES
    ('free',       'max_scheduled_messages',    '0'),
    ('free',       'max_daily_scheduled_sends', '0'),
    ('pro',        'max_scheduled_messages',    '5'),
    ('pro',        'max_daily_scheduled_sends', '20'),
    ('enterprise', 'max_scheduled_messages',    '-1'),
    ('enterprise', 'max_daily_scheduled_sends', '-1')
ON CONFLICT (plan, feature_key) DO NOTHING;

-- 3. 从旧表 scheduled_messages 回填（幂等：以 id 冲突跳过）
INSERT INTO command_instances (id, bot_id, chat_id, skill_id, command, config, next_run, enabled, created_at, updated_at)
SELECT
    sm.id,
    sm.bot_id,
    sm.chat_id,
    'scheduled-messages',
    'sched_send',
    jsonb_build_object(
        'text',       sm.text,
        'time_type',  sm.time_type,
        'time_value', sm.time_value,
        'created_by', sm.created_by
    ),
    sm.next_run,
    TRUE,
    sm.created_at,
    NOW()
FROM scheduled_messages sm
ON CONFLICT (id) DO NOTHING;

-- 旧表暂保留作为备份，验证无误后可手动 DROP TABLE scheduled_messages;

COMMIT;
