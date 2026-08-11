ALTER TABLE interaction_versions
    ADD COLUMN IF NOT EXISTS deployment_status TEXT NOT NULL DEFAULT 'applied',
    ADD COLUMN IF NOT EXISTS worker_applied_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS telegram_synced_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS sync_error TEXT NOT NULL DEFAULT '';

UPDATE interaction_versions
SET worker_applied_at = COALESCE(worker_applied_at, published_at),
    telegram_synced_at = COALESCE(telegram_synced_at, published_at)
WHERE deployment_status = 'applied';

ALTER TABLE interaction_versions
    ALTER COLUMN deployment_status SET DEFAULT 'pending';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'interaction_versions_deployment_status_check'
    ) THEN
        ALTER TABLE interaction_versions
            ADD CONSTRAINT interaction_versions_deployment_status_check
            CHECK (deployment_status IN ('pending', 'applied', 'failed'));
    END IF;
END $$;
