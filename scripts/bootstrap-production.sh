#!/usr/bin/env bash
set -euo pipefail
root=/mnt/data/tbh
install -d "$root/releases"
install -m 0644 infra/systemd/telegrambothub.service /etc/systemd/system/
install -m 0644 infra/systemd/telegrambothub-frontend.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable telegrambothub telegrambothub-frontend
echo "Bootstrap complete. Run the Production release workflow before starting services."
