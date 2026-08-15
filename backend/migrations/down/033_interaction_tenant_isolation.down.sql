ALTER TABLE outbox_events DROP CONSTRAINT IF EXISTS outbox_events_tenant_id_fkey;
ALTER TABLE outbox_events ALTER COLUMN tenant_id DROP NOT NULL;
ALTER TABLE interaction_versions DROP CONSTRAINT IF EXISTS interaction_versions_tenant_bot_fkey;
ALTER TABLE interaction_configs DROP CONSTRAINT IF EXISTS interaction_configs_tenant_bot_fkey;
ALTER TABLE bots DROP CONSTRAINT IF EXISTS bots_tenant_id_id_unique;
