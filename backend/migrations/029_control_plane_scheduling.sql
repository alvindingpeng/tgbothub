ALTER TABLE worker_tasks
    ADD COLUMN IF NOT EXISTS lease_token BIGINT NOT NULL DEFAULT 0;

ALTER TABLE nodes
    ADD COLUMN IF NOT EXISTS region TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS labels JSONB NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS scheduling_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS drain_started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS lease_expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS fencing_token BIGINT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_nodes_scheduler
    ON nodes(status, scheduling_enabled, region, worker_count, capacity);
CREATE INDEX IF NOT EXISTS idx_nodes_labels
    ON nodes USING GIN(labels);
