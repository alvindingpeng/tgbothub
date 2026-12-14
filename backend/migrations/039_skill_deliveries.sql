CREATE TABLE skill_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bot_id UUID NOT NULL,
    chat_id BIGINT NOT NULL,
    skill_id TEXT NOT NULL,
    source_id TEXT NOT NULL,
    due_at BIGINT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('sending','retry','failed','sent','unknown')),
    attempts INTEGER NOT NULL DEFAULT 1,
    generation BIGINT NOT NULL DEFAULT 1,
    next_attempt TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON UPDATE CASCADE ON DELETE CASCADE,
    UNIQUE (bot_id, chat_id, skill_id, source_id, due_at)
);
