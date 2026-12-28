#!/usr/bin/env bash
set -euo pipefail
release_id="${1:?usage: $0 <release-id> <artifact-dir>}"
artifact_dir="${2:?usage: $0 <release-id> <artifact-dir>}"
root="${TBH_ROOT:-/opt/telegrambothub}"
if [ ! -d "$root" ]; then
  root=/mnt/data/tbh
fi
if [ -r /opt/telegrambothub/shared/.env ]; then
  env_file=/opt/telegrambothub/shared/.env
else
  env_file="$root/opt/.env"
fi
release="$root/releases/$release_id"
previous="$(readlink -f "$root/current" 2>/dev/null || true)"
version="$(cat "$artifact_dir/VERSION" 2>/dev/null || echo unknown)"
test ! -e "$release"
install -d "$release/opt" "$release/www"
install -m 0755 "$artifact_dir/server" "$release/opt/server"
install -m 0755 "$artifact_dir/bot-worker" "$release/opt/bot-worker"
install -m 0755 "$artifact_dir/node-agent" "$release/opt/node-agent"
test "$("$release/opt/node-agent" --version)" = "$version"
cp -a "$artifact_dir/migrations" "$release/opt/"
cp -a "$artifact_dir/frontend/." "$release/www/"
install -d -o telegrambothub -g telegrambothub "$release/www/.next/cache"
printf '%s\n' "$version" > "$release/VERSION"
printf 'version=%s\nrelease=%s\n' "$version" "$release_id" > "$release/RELEASE"
if [ ! -d "$release/www/node_modules" ]; then
  if [ -n "$previous" ] && [ -d "$previous/www/node_modules" ] && node - "$previous/www/package-lock.json" "$release/www/package-lock.json" <<'NODE'
const fs = require('fs')
const oldLock = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'))
const nextLock = JSON.parse(fs.readFileSync(process.argv[3], 'utf8'))
oldLock.version = nextLock.version
if (oldLock.packages?.['']) oldLock.packages[''].version = nextLock.packages?.['']?.version
process.exit(JSON.stringify(oldLock) === JSON.stringify(nextLock) ? 0 : 1)
NODE
  then
    cp -al "$previous/www/node_modules" "$release/www/node_modules"
  else
    echo "artifact does not contain production node_modules and no lock-identical previous runtime exists" >&2
    exit 1
  fi
fi
find "$release/www/node_modules/.bin" -type f -exec chmod 0755 {} +
test "$("$release/opt/server" --version)" = "$version"
test ! -e /app/migrations || test "$release/opt/migrations" -ef /app/migrations
if curl -s --max-time 2 http://127.0.0.1:18080/health >/dev/null; then
  echo "Canary port already in use" >&2
  exit 1
fi
(cd "$release/opt" && set -a && . "$env_file" && set +a && TBH_SKIP_WORKERS=1 ./server --migrate-only)
(cd "$release/opt" && set -a && . "$env_file" && set +a && exec env TBH_BIND_ADDRESS=127.0.0.1 PORT=18080 TBH_SKIP_WORKERS=1 timeout 30 ./server >"$release/canary.log" 2>&1) &
canary_pid=$!
ready=0
for _ in $(seq 1 20); do
  if kill -0 "$canary_pid" 2>/dev/null && curl -fsS --max-time 2 http://127.0.0.1:18080/health | grep -Fq "\"version\":\"$version\""; then
    ready=1
    break
  fi
  sleep 1
done
kill "$canary_pid" 2>/dev/null || true
wait "$canary_pid" 2>/dev/null || true
test "$ready" = 1
rollback() {
  if [ -n "$previous" ]; then
    ln -sfn "$previous" "$root/current.new"
    mv -Tf "$root/current.new" "$root/current"
    systemctl restart telegrambothub telegrambothub-frontend
  fi
}
trap rollback ERR
ln -sfn "$release" "$root/current.new"
mv -Tf "$root/current.new" "$root/current"
install -d /etc/systemd/system/telegrambothub-frontend.service.d
cat >/etc/systemd/system/telegrambothub-frontend.service.d/listen.conf <<'EOF'
[Service]
Environment=HOSTNAME=
ExecStart=
ExecStart=/usr/bin/npm start -- --hostname 127.0.0.1
EOF
systemctl daemon-reload
systemctl restart telegrambothub telegrambothub-frontend
sleep 5
health_failed=1
if curl -fsS http://127.0.0.1:8080/health >/dev/null &&
   test "$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' http://127.0.0.1:3000/CN)" = "200" &&
   test "$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' http://127.0.0.1:3000/CN/admin)" = "200" &&
   test "$(curl -sS -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/api/auth/me)" = "401" &&
   curl -fsS http://127.0.0.1:8080/health | grep -Fq "\"version\":\"$version\""; then
  health_failed=0
fi
if [ "$health_failed" = 1 ]; then
  trap - ERR
  rollback
  exit 1
fi
trap - ERR
echo "$previous" > "$release/previous-release"
