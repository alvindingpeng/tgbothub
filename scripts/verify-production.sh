#!/usr/bin/env bash
set -euo pipefail
. /opt/telegrambothub/shared/.env
export PGPASSWORD="$DB_PASSWORD"
psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -At <<'SQL'
SELECT filename FROM schema_migrations ORDER BY filename DESC LIMIT 3;
SELECT COUNT(*) FROM bots;
SELECT status, COUNT(*) FROM bots GROUP BY status;
SQL
curl -fsS http://127.0.0.1:8080/health >/dev/null
curl -fsS http://127.0.0.1:3000/zh-CN >/dev/null
test "$(curl -sS -o /dev/null -w '%{http_code}' http://127.0.0.1:3000/zh-CN/admin)" != "500"
test "$(curl -sS -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/api/auth/me)" = "401"
ss -ltn | awk '$4 ~ /:3000$/ && $4 !~ /127\.0\.0\.1:3000$/ { exit 1 }'
ss -ltn | awk '$4 ~ /:8080$/ && $4 !~ /127\.0\.0\.1:8080$/ { exit 1 }'
echo verification_ok
