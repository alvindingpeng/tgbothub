-- 014: 技能命令级配置覆盖（管理后台可配置每个命令的说明/用法/示例/富文本开关）
-- description/usage/examples 为 NULL 时表示使用代码内置默认值。

CREATE TABLE IF NOT EXISTS skill_command_overrides (
    skill_id     TEXT NOT NULL,
    command_name TEXT NOT NULL,
    description  TEXT,
    usage        TEXT,
    examples     JSONB,
    rich_text    BOOLEAN NOT NULL DEFAULT FALSE,
    updated_by   UUID,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (skill_id, command_name)
);

COMMENT ON TABLE skill_command_overrides IS '管理后台的命令级配置覆盖：文案（说明/用法/示例）与文本类命令的富文本模式开关';
