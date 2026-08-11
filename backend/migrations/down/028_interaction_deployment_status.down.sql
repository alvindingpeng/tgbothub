ALTER TABLE interaction_versions
    DROP CONSTRAINT IF EXISTS interaction_versions_deployment_status_check,
    DROP COLUMN IF EXISTS sync_error,
    DROP COLUMN IF EXISTS telegram_synced_at,
    DROP COLUMN IF EXISTS worker_applied_at,
    DROP COLUMN IF EXISTS deployment_status;
