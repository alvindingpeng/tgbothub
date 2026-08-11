# TelegramBotHub development memory

Last updated: 2026-08-11

This file is the durable product and engineering backlog for future sessions. It records decisions and remaining work; completed items should be marked instead of deleted.

## Historical repository and production context

The following was recorded on 2026-08-10 and is retained for continuity. Production versions must be re-verified before a future deployment.

- Repository: `https://github.com/alvindingpeng/tgbothub`
- Working branch: `codex/production-hardening`
- Production host: `telegrambothub.com` / `194.59.204.87`
- The 2026-08-10 record identified `f9671c914999dae71c548e6ca7be74535435bbd1` (`production-2026-08-10-rbac`) as the then-current release.
- Historical production backup: `/mnt/data/tbh/backups/20260810-161458`.
- Release only through backup, migrate-only, canary, atomic symlink switch and health-check rollback.
- Never store server passwords, GitHub PATs, Bot tokens, payment secrets or SMTP credentials in this file or Git.

### Historical implementation/deployment notes

- `8b2237c81297f35e29df11770f6a1d308edcbc0c`: versioned automation control plane, templates, variables, encrypted credentials, durable webhook retries, usage/alert/marketplace data boundaries (migration 018).
- `ac6bae4b5262fc0f9f0f2201685ba5d7efb87ee2`: workspace invitations, automation comments/approvals, alert channels, tenant billing/quotas, signed plugin quarantine/scanning, Bubblewrap executor, editor collaboration and plugin review UI (migration 019).
- Node-management restoration after `ac6bae4`: node schema, local-node refresh, remote registration/heartbeat compatibility and admin node routes (migration 020).
- Before treating any historical item as awaiting deployment, compare it with the active production symlink and current Git production tag.

### External configuration still required

- Select and configure the first real payment provider; never paste merchant credentials into source or chat.
- Select Email delivery through SMTP, AWS SES or another provider.
- Install and verify `bubblewrap` on every execution node before enabling third-party plugin execution.
- Configure GitHub production environment secrets: `PRODUCTION_SSH_HOST`, `PRODUCTION_SSH_USER`, `PRODUCTION_SSH_KEY`, `PRODUCTION_KNOWN_HOSTS`.
- Revoke previously exposed PATs and rotate exposed server/Bot credentials.

### Safety invariants

- Tenant ownership checks and audit logging are mandatory for every write API.
- Credentials are write-only through APIs and encrypted with AES-256-GCM at rest.
- Published automation versions are immutable; rollback publishes a new version.
- A draft requires approval before publication.
- Webhook delivery remains durable with bounded exponential backoff.
- Third-party packages must pass SHA-256, Ed25519 signature verification and static scanning before review; never execute them in the supervisor or Bot Worker process.
- Keep ports 3000 and 8080 private and keep simulated-payment upgrades disabled.

## Current product direction

TelegramBotHub is a multi-tenant Telegram bot control plane: workspace/RBAC, bot and group management, modular skills, Trigger–Condition–Action automation, Studio command/menu publishing, worker isolation, node management, billing, observability, and a governed plugin marketplace.

## Highest-priority work

### Trusted production activation

- [x] Record Studio publication deployment status.
- [x] Require Worker acknowledgement of version and checksum.
- [x] Treat Telegram command synchronization failures as failures.
- [x] Restore the previous published version when synchronization fails.
- [x] Show Worker/Telegram activation state and failure details in Studio.
- [ ] Persist offline publication work in a reliable outbox and retry it.
- [ ] Add dead-letter replay and operator acknowledgement.
- [ ] Add per-bot canary publication and end-to-end Telegram Update tests.
- [ ] Reconcile database, Worker, Telegram command/menu and webhook state periodically.

### Test system

- [x] Add Worker acknowledgement and Studio failure-state tests.
- [x] Cover authenticated menus on desktop and mobile.
- [ ] Add database-backed registration transaction tests.
- [ ] Add tenant/workspace/member authorization matrix tests.
- [ ] Add bot/chat composite-identity isolation tests.
- [ ] Add concurrent quota and payment webhook idempotency tests.
- [ ] Add node disconnect/recovery/migration race tests.
- [ ] Add plugin timeout, resource exhaustion and data-boundary tests.

## Platform architecture

### Control plane and execution plane

- [ ] Transactional Outbox for state changes that require asynchronous execution.
- [x] Stable idempotency keys for retryable Worker tasks.
- [x] Retry policy, dead-letter state, replay API and audit events for Worker tasks.
- [x] Task leases/fencing tokens prevent an expired Worker from completing a reclaimed task.
- [ ] Bot-runtime leases and fencing tokens prevent two nodes from owning the same Bot.
- [ ] Node drain/maintenance mode and safe bot reassignment.
- [x] Scheduling by region, node capacity and required labels.
- [ ] Add tenant service-tier scheduling weights and affinity preferences.
- [ ] Workers retain and report their last known applied configuration when the control plane is unavailable.

### Node scheduling

- [x] CPU, memory, bot count and heartbeat-aware placement.
- [x] Node labels, regions and required selectors.
- [ ] Preferred affinity and anti-affinity.
- [x] Expired node leases are excluded from new placements.
- [ ] Add background evacuation of unhealthy nodes after a safe grace period.
- [ ] One-click drain, migration and controlled node upgrade.
- [ ] Cross-region primary/standby after real multi-node failure testing.
- [ ] Capacity forecasting after sufficient production metrics exist.

### Migration governance

- [x] Enforce unique monotonic versions for migrations 025 and later while retaining legacy compatibility.
- [x] Require upgrade and downgrade scripts for migrations 025 and later.
- [x] Immutable migration checksum validation.
- [x] CI/runtime failure on edited production migrations or missing down scripts.
- [ ] Expand/migrate/contract zero-downtime migration convention.
- [ ] Automated backup restore test and scheduled recovery exercise.

## Studio differentiation

- [x] Reusable, version-locked subflow assets with typed input/output contracts and immutable checksums.
- [x] Sanitized production-event recording and dry-run replay inputs.
- [x] Regression event sets comparing baseline and candidate definitions with persisted results.
- [x] Server-persisted breakpoints, step/continue cursor and execution steps (variable snapshots remain to be added).
- [ ] Retry from a failed node and compare version execution results.
- [x] Review-only workflow draft, diagnostic and test assistant; API explicitly forbids automatic publishing.
- [ ] Resolve version-locked subflow calls inside the live Worker runtime after reconciling the existing local Worker changes.

## Commercialization

- [ ] Independently meter bot runtime, messages, automation, AI tokens, webhooks and plugin calls.
- [ ] Concurrency-safe quota enforcement, corrections and reconciliation.
- [ ] Prepaid packages, postpaid billing, prorations and overage policies.
- [ ] Verified provider webhooks, renewals, dunning, refunds, disputes, tax and invoices.
- [ ] Trial funnel, tenant health, churn warning, upgrades, channels and white-label plans.

## Enterprise security and collaboration

- [ ] MFA/passkeys, OIDC, SAML SSO and SCIM.
- [ ] Custom roles, scoped permissions, temporary access and expiry.
- [ ] IP/session policy, remote logout and high-risk reauthentication.
- [ ] Credential rotation, tenant keys/BYOK and sensitive-field approvals.
- [ ] Data export/deletion/retention and tamper-resistant audit archives.

## Plugin and skill ecosystem

- [ ] Plugin CLI/SDK, local debugger, schema validation and example packages.
- [ ] Publisher verification, provenance, SBOM and dependency scanning.
- [ ] Dynamic sandbox tests and explicit network/file/credential/data permissions.
- [ ] Emergency revocation, permission-diff approval and compatibility matrix.
- [ ] Trials, paid plugins, settlement, certified listings and private marketplaces.

## Product experience and operations

- [x] Guided onboarding driven by real bot, group, automation, event-sample and enabled-state milestones.
- [ ] Global search, command palette, favourites, bulk operations and saved filters (keyboard command palette shipped; global entity search and saved items remain).
- [ ] Background task centre and unified in-app/Telegram/email notifications (responsive in-app notification centre shipped; task aggregation and external channels remain).
- [x] Responsive authenticated shell with a mobile navigation drawer and compact top-bar actions.
- [ ] Split oversized admin, automation and settings pages by business domain.
- [ ] Per-tenant/bot/node health score, Telegram rate-limit metrics and backlog latency.
- [ ] Alert grouping, suppression, escalation, on-call rotation and safe remediation.
- [ ] Weekly reliability report, capacity forecast and recurring failure exercises.

## Recommended sequence

1. Trusted activation, outbox, idempotency and recovery.
2. Node drain, leases, scheduling and migration governance.
3. Reusable Studio subflows, event replay and advanced debugging.
4. Complete billing, enterprise identity and operational analytics.
5. Developer SDK and fully governed plugin marketplace.
