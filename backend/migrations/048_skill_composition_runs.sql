CREATE TABLE skill_composition_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    chat_id BIGINT NOT NULL,
    composition_id TEXT NOT NULL,
    before_state JSONB NOT NULL,
    after_state JSONB NOT NULL,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    reverted_at TIMESTAMPTZ,
    FOREIGN KEY (bot_id,chat_id) REFERENCES chats(bot_id,id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX skill_composition_runs_scope ON skill_composition_runs(tenant_id,bot_id,chat_id,created_at DESC);
