# Production release

The `Production release` GitHub Actions workflow builds immutable backend and frontend artifacts, runs checksum-protected migrations, probes a backend canary on port 18080, atomically switches `/mnt/data/tbh/current`, and rolls back the symlink if the production health check fails.

## One-time bootstrap

On the server, from a checkout of this repository:

```bash
sudo bash scripts/bootstrap-production.sh
```

Configure the protected GitHub `production` environment with `PRODUCTION_SSH_HOST`, `PRODUCTION_SSH_USER`, `PRODUCTION_SSH_KEY`, and `PRODUCTION_KNOWN_HOSTS`. Strict host-key checking is intentionally enabled.

The existing production environment remains at `/mnt/data/tbh/opt/.env`. The deploy user needs permission to create releases and restart the two systemd services.

## Release and rollback

Run the `Production release` workflow manually and select an immutable commit SHA or tag. To roll back manually:

```bash
sudo bash scripts/rollback-production.sh /mnt/data/tbh/releases/<release-id>
```

Database migrations are forward-only. Application rollback is automatic, but any migration must remain backward compatible with the previous application release. Destructive schema cleanup belongs in a later release after the rollback window closes.
