DROP INDEX IF EXISTS automation_usage_source;
DROP INDEX IF EXISTS automation_pending_runs;
DROP INDEX IF EXISTS automation_schedule_slot;
ALTER TABLE automation_runs DROP COLUMN touched_at, DROP COLUMN next_attempt, DROP COLUMN due_at, DROP COLUMN chat_id, DROP COLUMN bot_id;
