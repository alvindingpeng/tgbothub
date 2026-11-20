#!/usr/bin/env bash
set -euo pipefail
release="${1:?usage: $0 <release>}"
env_file="${2:-/opt/telegrambothub/shared/.env}"
cd "$release/opt"
set -a
. "$env_file"
set +a
PORT=18080 TBH_SKIP_WORKERS=1 ./server >/tmp/tbh-canary.log 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
ready=0
for _ in $(seq 1 20); do
  if curl -fsS http://127.0.0.1:18080/health >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 1
done
if [ "$ready" -ne 1 ]; then
  cat /tmp/tbh-canary.log >&2
  exit 1
fi
curl -fsS http://127.0.0.1:18080/health
