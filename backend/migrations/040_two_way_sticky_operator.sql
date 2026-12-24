ALTER TABLE two_way_conversations
    ADD COLUMN IF NOT EXISTS assigned_operator_telegram_user_id BIGINT;

UPDATE two_way_conversations c
SET assigned_operator_telegram_user_id = i.owner_telegram_user_id
FROM two_way_inboxes i
WHERE c.inbox_id = i.id
  AND c.assigned_operator_telegram_user_id IS NULL;

