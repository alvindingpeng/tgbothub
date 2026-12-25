ALTER TABLE nodes ADD COLUMN agent_ready BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE chat_health ADD COLUMN auto_repair BOOLEAN NOT NULL DEFAULT false,
 ADD COLUMN last_repair_at TIMESTAMPTZ;
CREATE TABLE agent_requests (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
 owner_id TEXT NOT NULL, method TEXT NOT NULL CHECK(method IN ('sync-commands','chat-by-id','restart')),
 request JSONB NOT NULL, response JSONB, claimed BOOLEAN NOT NULL DEFAULT false,
 expires_at TIMESTAMPTZ NOT NULL DEFAULT now()+interval '15 seconds'
);
CREATE INDEX idx_agent_pending ON agent_requests(owner_id,expires_at) WHERE NOT claimed;
