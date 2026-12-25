DROP TABLE agent_requests;
ALTER TABLE chat_health DROP COLUMN auto_repair, DROP COLUMN last_repair_at;
ALTER TABLE nodes DROP COLUMN agent_ready;
