# TelegramBotHub development memory

Last updated: 2026-08-10 (Asia/Bangkok)

## Repository and production

- Repository: `https://github.com/alvindingpeng/tgbothub`
- Working branch: `codex/production-hardening`
- Production host: `telegrambothub.com` / `194.59.204.87`
- Production currently runs commit `f9671c914999dae71c548e6ca7be74535435bbd1` (`production-2026-08-10-rbac`).
- Commits after that tag have been pushed but are not yet deployed. Deploy them only through backup, migrate-only, canary, atomic symlink switch and health-check rollback.
- Production backup from the RBAC release: `/mnt/data/tbh/backups/20260810-161458`.
- Never store server passwords, GitHub PATs, Bot tokens, payment secrets or SMTP credentials in this file or in Git.

## Implemented but awaiting production deployment

- `8b2237c81297f35e29df11770f6a1d308edcbc0c`: versioned automation control plane, templates, variables, encrypted credentials, durable webhook retries, usage/alert/marketplace data boundaries (migrations 018).
- `ac6bae4b5262fc0f9f0f2201685ba5d7efb87ee2`: workspace invitations, automation comments/approvals, alert channels, tenant billing/quotas, signed plugin quarantine/scanning, Bubblewrap executor, editor collaboration and plugin review UI (migration 019).
- Node-management restoration commit following `ac6bae4`: node schema, local-node refresh, remote registration/heartbeat compatibility and admin node list routes (migration 020).

## Next development work

1. Complete node-management parity: delete/revoke, default-node selection, ordering, Bot migration, WireGuard peer APIs, monitoring/failover endpoints and node-agent contract tests.
2. Add dedicated team UI: invite creation/list/revoke, pending invitations, member role changes, approval inbox and resolved comments.
3. Add dedicated operations UI: alert channel list/test/delete, alert filters, acknowledge/resolve actions and delivery history.
4. Complete billing UI and provider adapter: checkout URL/session creation, idempotency keys, refunds, invoice history, subscription cancellation and renewal reconciliation.
5. Add Email alerts after an SMTP/SES provider is selected and credentials are stored in the encrypted credential store.
6. Finish marketplace lifecycle: approved-package install API, declared-permission consent, safe extraction, sandbox execution audit, uninstall/disable, publisher revocation and package signing documentation.
7. Add quota reservation/locking for highly concurrent automation execution and scheduled reconciliation of usage aggregates.
8. Internationalize the new automation collaboration and plugin review interface strings.

## External configuration still required

- Select the first real payment provider: Stripe, Alipay or WeChat Pay. Required merchant credentials must be configured on the server, never pasted into source or chat.
- Select Email delivery: SMTP, AWS SES or another provider.
- Install and verify `bubblewrap` on every execution node before enabling third-party plugin execution. Plugin submission/review may run without execution enabled.
- Configure GitHub production environment secrets: `PRODUCTION_SSH_HOST`, `PRODUCTION_SSH_USER`, `PRODUCTION_SSH_KEY`, `PRODUCTION_KNOWN_HOSTS`.
- Revoke any previously exposed GitHub PAT and rotate exposed server/Bot credentials.

## Safety invariants

- Tenant ownership checks and audit logging are mandatory for every write API.
- Credentials are write-only through APIs and encrypted with AES-256-GCM at rest.
- Published automation versions are immutable; rollback publishes a new version.
- A draft requires approval before publication.
- Webhook delivery must remain durable and retry with bounded exponential backoff.
- Third-party packages must pass SHA-256, Ed25519 signature verification and static scanning before review; never execute them in the supervisor or Bot worker process.
- Keep ports 3000 and 8080 blocked from the public network and keep simulated payment upgrades disabled.
