CREATE TABLE skill_config_versions (
    instance_id UUID NOT NULL REFERENCES skill_instances(id) ON DELETE CASCADE,
    revision BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    schema_version INTEGER NOT NULL DEFAULT 1,
    config JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX skill_config_history ON skill_config_versions (instance_id,revision DESC);

-- Record both dashboard and Telegram command changes, never the credential payload.
CREATE FUNCTION record_skill_config() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE snapshot JSONB := COALESCE(NEW.config,'{}'::jsonb) - 'api_key';
BEGIN
    IF TG_OP='UPDATE' AND snapshot=(COALESCE(OLD.config,'{}'::jsonb) - 'api_key') THEN RETURN NEW; END IF;
    INSERT INTO skill_config_versions(instance_id,config) VALUES (NEW.id,snapshot);
    DELETE FROM skill_config_versions WHERE instance_id=NEW.id AND revision IN
      (SELECT revision FROM skill_config_versions WHERE instance_id=NEW.id ORDER BY revision DESC OFFSET 30);
    RETURN NEW;
END $$;
CREATE TRIGGER track_skill_config AFTER INSERT OR UPDATE OF config ON skill_instances
    FOR EACH ROW EXECUTE FUNCTION record_skill_config();
INSERT INTO skill_config_versions(instance_id,schema_version,config)
    SELECT id,0,COALESCE(config,'{}'::jsonb) - 'api_key' FROM skill_instances;

CREATE TABLE skill_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    skill_id TEXT NOT NULL,
    name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    schema_version INTEGER NOT NULL DEFAULT 1,
    config JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(tenant_id,skill_id,name)
);
