#!/usr/bin/env bash
set -euo pipefail
root="${TBH_ROOT:-/opt/telegrambothub}"
if [ ! -d "$root" ]; then
  root=/mnt/data/tbh
fi
current="$(readlink -f "$root/current")"
previous="$(cat "$current/previous-release")"
test -d "$previous"
ln -sfn "$previous" "$root/current.new"
mv -Tf "$root/current.new" "$root/current"
systemctl restart telegrambothub telegrambothub-frontend
sleep 5
curl -fsS http://127.0.0.1:8080/health >/dev/null
curl -fsS -o /dev/null http://127.0.0.1:3000/zh-CN
test "$(curl -sS -o /dev/null -w '%{http_code}' http://127.0.0.1:3000/zh-CN/admin)" != "500"
test "$(curl -sS -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/api/auth/me)" = "401"
