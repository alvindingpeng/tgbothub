ALTER TABLE bots
    ADD CONSTRAINT bots_tenant_id_id_unique UNIQUE (tenant_id, id);

ALTER TABLE interaction_configs
    ADD CONSTRAINT interaction_configs_tenant_bot_fkey
    FOREIGN KEY (tenant_id, bot_id) REFERENCES bots(tenant_id, id) ON DELETE CASCADE;

ALTER TABLE interaction_versions
    ADD CONSTRAINT interaction_versions_tenant_bot_fkey
    FOREIGN KEY (tenant_id, bot_id) REFERENCES bots(tenant_id, id) ON DELETE CASCADE;

ALTER TABLE outbox_events ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE outbox_events
    ADD CONSTRAINT outbox_events_tenant_id_fkey
    FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE;
