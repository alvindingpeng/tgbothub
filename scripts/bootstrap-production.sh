#!/usr/bin/env bash
set -euo pipefail
root=/mnt/data/tbh
install -d "$root/releases"
install -m 0644 infra/systemd/telegrambothub.service /etc/systemd/system/
install -m 0644 infra/systemd/telegrambothub-frontend.service /etc/systemd/system/
install -d /usr/local/lib/telegrambothub
install -m 0755 scripts/snapshot-wireguard.sh /usr/local/lib/telegrambothub/
install -m 0644 infra/systemd/telegrambothub-wireguard-snapshot.service /etc/systemd/system/
install -m 0644 infra/systemd/telegrambothub-wireguard-snapshot.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable telegrambothub telegrambothub-frontend telegrambothub-wireguard-snapshot.timer
echo "Bootstrap complete. Run the Production release workflow before starting services."
