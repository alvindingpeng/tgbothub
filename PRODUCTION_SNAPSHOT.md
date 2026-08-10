# Production snapshot

Snapshot date: 2026-08-10 (Asia/Bangkok)

This repository snapshot combines the latest recoverable backend source from the
repository history with the frontend source copied from the running production
host. The deployed backend binaries were built from an unavailable, modified Git
revision, so exact backend binary reproduction is not yet possible from source.

## Deployed artifacts

| Artifact | SHA-256 |
| --- | --- |
| Supervisor `/mnt/data/tbh/opt/server` | `7aa6789c76af5fb93bee125f107b0d987d0a391b6720803b0f9c661193012653` |
| Worker `/mnt/data/tbh/opt/bot-worker` | `28e2568c43ca8661f9300c7f197b2d3f6c9cc79fd9a529ba5742fb8e37599fc5` |
| Frontend source archive | `e633d1745399458c20b355c28a54ad5bf9cba7912104e4e877710ac65f6a34bd` |

The Supervisor reports Git revision
`aec60c89bcd58b958189929941298ee787302069` with `vcs.modified=true`. That object
is not available from the GitHub remote. Do not claim byte-for-byte backend
reproducibility until the matching source is recovered or production is rebuilt
from this repository.

## Production hardening applied

- `/api/orders` is blocked at Nginx until payment callbacks are production-ready.
- Direct public access to ports 3000 and 8080 is blocked for IPv4 and IPv6.
- Journald is limited to 128 MB and historic journals were rotated.
- Root Go and npm build caches were moved to `/mnt/data/tbh/cache`.

The production Nginx and systemd files are stored under `infra/`.
