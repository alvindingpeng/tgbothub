#!/usr/bin/env bash
set -euo pipefail
root="${TBH_ROOT:-/opt/telegrambothub}"
release_id="${1:?usage: $0 <release-id>}"
release="$root/releases/$release_id"
previous="$(readlink -f "$root/current")"
test -x "$release/opt/server"
test -x "$release/opt/bot-worker"
test -s "$release/www/.next/BUILD_ID"
ln -sfn "$release" "$root/current.new"
mv -Tf "$root/current.new" "$root/current"
systemctl restart telegrambothub telegrambothub-frontend
sleep 6
if ! curl -fsS http://127.0.0.1:8080/health >/dev/null ||
   ! curl -fsS -o /dev/null http://127.0.0.1:3000/zh-CN ||
   test "$(curl -sS -o /dev/null -w '%{http_code}' http://127.0.0.1:3000/zh-CN/admin)" = "500" ||
   test "$(curl -sS -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/api/auth/me)" != "401"; then
  ln -sfn "$previous" "$root/current.new"
  mv -Tf "$root/current.new" "$root/current"
  systemctl restart telegrambothub telegrambothub-frontend
  echo "activation failed; restored $previous" >&2
  exit 1
fi
echo "$previous" > "$release/previous-release"
echo "$release"
