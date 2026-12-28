ALTER TABLE automation_runs ADD COLUMN source_event_id TEXT;
CREATE UNIQUE INDEX automation_run_source_event
  ON automation_runs(rule_id,source_event_id)
  WHERE rule_id IS NOT NULL AND source_event_id IS NOT NULL;

-- Preserve historical task rows while keeping one permanent idempotency key per event.
WITH ranked AS (
  SELECT id,row_number() OVER (
    PARTITION BY bot_id,kind,idempotency_key
    ORDER BY CASE status WHEN 'running' THEN 0 WHEN 'pending' THEN 1 WHEN 'succeeded' THEN 2 ELSE 3 END,created_at,id
  ) AS duplicate_number
  FROM worker_tasks WHERE kind='skill_event' AND idempotency_key<>''
)
UPDATE worker_tasks task SET idempotency_key=''
FROM ranked WHERE task.id=ranked.id AND ranked.duplicate_number>1;

CREATE UNIQUE INDEX worker_skill_event_idempotency
  ON worker_tasks(bot_id,kind,idempotency_key)
  WHERE kind='skill_event' AND idempotency_key<>'';
