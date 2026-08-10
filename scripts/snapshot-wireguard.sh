#!/usr/bin/env bash
set -euo pipefail
install -d -m 0750 -o root -g telegrambothub /run/telegrambothub
tmp="$(mktemp /run/telegrambothub/wg0.dump.XXXXXX)"
trap 'rm -f "$tmp"' EXIT
wg show wg0 dump | awk 'NR == 1 {$1 = "(hidden)"} {print}' > "$tmp"
chown root:telegrambothub "$tmp"
chmod 0640 "$tmp"
mv -f "$tmp" /run/telegrambothub/wg0.dump
trap - EXIT
