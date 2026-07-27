-- 010_usage_records_unique.sql — make daily usage counters upsertable

CREATE UNIQUE INDEX IF NOT EXISTS idx_usage_records_tenant_metric_period_unique
ON usage_records(tenant_id, metric, period);
