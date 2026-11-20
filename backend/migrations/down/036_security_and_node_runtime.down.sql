DROP TABLE IF EXISTS node_migrations;
ALTER TABLE nodes
    DROP COLUMN IF EXISTS token_rotated_at,
    DROP COLUMN IF EXISTS token_issued_at,
    DROP COLUMN IF EXISTS last_ack_at,
    DROP COLUMN IF EXISTS ack_kind,
    DROP COLUMN IF EXISTS ack_ref,
    DROP COLUMN IF EXISTS ack_payload;
DROP TABLE IF EXISTS auth_sessions;
ALTER TABLE users DROP COLUMN IF EXISTS token_version;
