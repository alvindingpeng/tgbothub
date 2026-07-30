-- 015_rule_schedule_state.sql — 定时规则上次触发时间记录
-- 用于调度器幂等：避免同一「定时触发」规则在调度间隔内被重复执行。

CREATE TABLE IF NOT EXISTS rule_schedule_state (
    rule_id    UUID PRIMARY KEY REFERENCES rules(id) ON DELETE CASCADE,
    last_run   TIMESTAMPTZ,
    updated_at TIMESTAMPTZ DEFAULT NOW()
);
