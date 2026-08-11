DROP INDEX IF EXISTS idx_nodes_labels;
DROP INDEX IF EXISTS idx_nodes_scheduler;

ALTER TABLE nodes
    DROP COLUMN IF EXISTS fencing_token,
    DROP COLUMN IF EXISTS lease_expires_at,
    DROP COLUMN IF EXISTS drain_started_at,
    DROP COLUMN IF EXISTS scheduling_enabled,
    DROP COLUMN IF EXISTS labels,
    DROP COLUMN IF EXISTS region;

ALTER TABLE worker_tasks
    DROP COLUMN IF EXISTS lease_token;
