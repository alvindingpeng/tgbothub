-- 008_payment_config_unique_channel.sql — ensure payment config upsert has a stable conflict target

DELETE FROM payment_configs a
USING payment_configs b
WHERE a.channel = b.channel
  AND a.ctid < b.ctid;

CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_configs_channel_unique
ON payment_configs(channel);
