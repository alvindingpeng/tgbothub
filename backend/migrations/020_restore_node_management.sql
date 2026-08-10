CREATE TABLE IF NOT EXISTS nodes (
 id TEXT PRIMARY KEY, name TEXT NOT NULL, address TEXT NOT NULL DEFAULT '', token_hash TEXT NOT NULL DEFAULT '',
 status TEXT NOT NULL DEFAULT 'offline', capacity INT NOT NULL DEFAULT 50,
 cpu_percent REAL NOT NULL DEFAULT 0, mem_percent REAL NOT NULL DEFAULT 0, mem_used_mb BIGINT NOT NULL DEFAULT 0,
 mem_total_mb BIGINT NOT NULL DEFAULT 0, load1 REAL NOT NULL DEFAULT 0, worker_count INT NOT NULL DEFAULT 0,
 version TEXT NOT NULL DEFAULT '', last_heartbeat TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 wg_enabled BOOLEAN NOT NULL DEFAULT FALSE, wg_public_key TEXT NOT NULL DEFAULT '', wg_internal_ip TEXT NOT NULL DEFAULT '', wg_endpoint TEXT NOT NULL DEFAULT '',
 is_default BOOLEAN NOT NULL DEFAULT FALSE, order_index INT NOT NULL DEFAULT 0
);
ALTER TABLE bots ADD COLUMN IF NOT EXISTS node_id TEXT;
INSERT INTO nodes(id,name,address,status,capacity,last_heartbeat) VALUES('local','Local control plane','localhost','online',50,NOW()) ON CONFLICT(id) DO NOTHING;
