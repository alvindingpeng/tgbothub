DROP INDEX IF EXISTS worker_skill_event_idempotency;
DROP INDEX IF EXISTS automation_run_source_event;
ALTER TABLE automation_runs DROP COLUMN IF EXISTS source_event_id;
