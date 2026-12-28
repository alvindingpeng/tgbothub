ALTER TABLE automation_runs
  ADD COLUMN bot_id UUID,
  ADD COLUMN chat_id BIGINT,
  ADD COLUMN due_at TIMESTAMPTZ,
  ADD COLUMN next_attempt TIMESTAMPTZ NOT NULL DEFAULT now(),
  ADD COLUMN touched_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE UNIQUE INDEX automation_schedule_slot ON automation_runs(rule_id,coalesce(version,0),bot_id,chat_id,due_at)
  WHERE due_at IS NOT NULL;
CREATE INDEX automation_pending_runs ON automation_runs(bot_id,rule_id,next_attempt)
  WHERE status IN ('queued','running');
CREATE INDEX automation_usage_source ON usage_events(tenant_id,source_id) WHERE metric='automation_execution';
