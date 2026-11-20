# TelegramBotHub development memory

Last updated: 2026-11-20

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

## 2026-08-11 development ledger

This section is the authoritative end-of-day record. “Completed” means committed and tested. Deployment status is recorded separately so a future session does not mistake pushed code for production code.

### Production and repository state

- Production currently points to `/mnt/data/tbh/releases/ecde892-studio-20260811` at commit `ecde892f43ba6c471fe714a310711279350fd0f2`.
- Production tag: `production-studio-core-20260811`.
- Pre-release database backup: `/mnt/data/tbh/backups/pre-172d8a0-20260811180320.dump`.
- Migrations 028, 029 and 030 were applied successfully. Canary activation, a real rollback to a bootable previous-version snapshot, forward restoration and public health checks all passed.
- Commit `565112c` (guided UX, command palette and notification centre) is committed and pushed to `codex/production-hardening`, but was intentionally not deployed because that request only asked for development.
- Pre-existing uncommitted Worker, handler, middleware and skill changes remain in the local worktree. They are not included in the production release or the commits listed above and must be reconciled before editing the same files.

### Completed today

#### Functional integrity and production hardening

- Restored command Studio backend behaviour and filtered available commands by enabled skills.
- Added immutable release workflow, migration governance, canary checks, atomic release switching and rollback verification.
- Bound frontend and backend application ports to loopback; public traffic continues through the reverse proxy.
- Fixed TLS/locale proxy failures and verified the Chinese homepage, English redirect, Admin route and API authentication boundary.
- Added cross-platform LF/CRLF migration checksum normalization without weakening real content-change detection.

#### Commercial, collaboration, observability and marketplace baseline

- Added commercial billing workflows, price/quota foundations and production workflow hardening.
- Added team collaboration baseline: invitations, members, comments, approvals, activity and in-app notifications.
- Added Prometheus/Grafana and authenticated local metrics foundations, including P95 latency histograms.
- Added plugin/marketplace governance baseline: signatures, scan/review states, revocation/version controls and sandbox-oriented execution boundaries.
- These are platform foundations, not a declaration that real payment settlement, enterprise identity or a public marketplace is complete.

#### Studio and control-plane differentiation

- Worker acknowledgement now records applied version/checksum; Telegram synchronization failures are visible and restore the previous published version.
- Added node scheduling by health, capacity, region and labels, plus task idempotency, leases/fencing, dead-task replay and audit events.
- Added static analysis, deterministic dry-run steps, persisted debug sessions, breakpoints, step/continue and execution details.
- Added sanitized event samples, baseline/candidate regression sets and persisted regression results.
- Added version-locked subflow assets with typed input/output contracts and immutable checksums.
- Added a review-only draft/diagnostic/test assistant that cannot publish automatically.
- Added the responsive Studio validation lab UI.

#### Product and brand experience

- Rebuilt the bilingual marketing homepage and installed the modular cube favicon.
- Added guided onboarding based on real bot, group, automation, event-sample and enabled-state milestones.
- Added a keyboard command palette (`Ctrl/Cmd+K`), mobile navigation drawer, responsive top bar and in-app notification centre.
- Fixed duplicate Toast identifiers under concurrent request failures.

### Validation completed today

- Frontend production builds passed after the Studio and UX rounds.
- Studio release round: 40 E2E tests passed and 2 real-API-only tests were skipped by environment.
- UX round: 47 desktop/mobile/accessibility E2E tests passed and 3 environment-conditional tests were skipped.
- Relevant backend packages, migration validation and Linux backend/Worker artifact builds passed.
- The only local full-suite exception was the existing HTML-to-PNG test requiring `chromium-browser` on Windows; this was an environment dependency, not an application assertion failure.

### Recommended work not yet completed

#### P0: reliability and correctness

- Transactional Outbox for every database change that requires Worker or Telegram side effects.
- Durable retry and reconciliation of database, Worker, Telegram commands/menus and webhook state.
- Per-bot canary publication, real Telegram Update E2E tests and operator acknowledgement of dead publications.
- Bot-runtime ownership leases/fencing, safe drain/evacuation and node disconnect/migration race tests.
- Database-backed registration, tenant/RBAC matrix, bot/chat composite-identity and concurrent quota/idempotency tests.
- Automated backup restore exercise and an expand/migrate/contract zero-downtime migration convention.

#### P1: commercial and operational completeness

- Select and integrate a real payment provider with verified webhooks, renewals, dunning, refunds, disputes, tax and invoices.
- Independently meter runtime, messages, automation, AI tokens, webhooks and plugin calls with concurrency-safe quota reconciliation.
- Add prepaid/postpaid policies, prorations, overages, trials, health/churn indicators and channel/white-label plans.
- Complete alert grouping, suppression, acknowledgement/escalation, on-call routing and safe remediation.
- Add tenant/bot/node health scores, Telegram rate-limit/backlog metrics, weekly reliability reports and capacity forecasts.

#### P2: Studio, collaboration and product experience

- Resolve version-locked subflow calls inside the live Worker runtime after reconciling the existing local Worker changes.
- Add variable snapshots, retry from a failed node and direct comparison of execution outputs between versions.
- Add global entity search, favourites, saved filters, bulk operations and a unified background-task centre.
- Add Telegram/email notification delivery and user-configurable notification preferences.
- Split oversized Admin, Automation and Settings pages by business domain.
- Continue collaboration depth: node/version-targeted comments, stronger conflict merge UX and complete publication/edit permission journeys.

#### P3: enterprise security and public ecosystem

- MFA/passkeys, OIDC/SAML SSO, SCIM, custom scoped roles, temporary access and high-risk reauthentication.
- Credential rotation, tenant keys/BYOK, retention/export/deletion and tamper-resistant audit archives.
- Plugin CLI/SDK, local debugger, publisher provenance/SBOM, dynamic sandbox tests and explicit permission enforcement.
- Emergency revocation drills, compatibility matrix, paid-plugin settlement, certified listings and private marketplaces.

### Recommended next sequence

1. Finish the remote execution plane: add a standalone node agent that can claim node-scoped assignments, start/stop Bot Workers with fenced leases, report node health independent of Bot processes, and give operators a real, artifact-backed installation path.
2. Reconcile the uncommitted Worker changes, then implement live subflow execution.
3. Build the Transactional Outbox and full control-plane reconciliation loop.
4. Complete database-backed isolation, race and idempotency test suites.
5. Deploy and verify the current security/node-runtime changes through the immutable canary/rollback workflow.
6. Integrate one real payment provider and complete metering/quota reconciliation.
7. Finish operational alerting and enterprise identity before opening the public plugin marketplace.

## 2026-11-20 security and node handoff checkpoint

This checkpoint records local implementation and validation. It is not a production deployment record.

### Implemented in the working tree

- Revocable JWT sessions with server-side `sid`/`jti` state, `users.token_version`, logout revocation and password-change global session invalidation.
- User/IP API rate limiting with a process-local fallback when Redis is unavailable.
- One-time node Bootstrap Tokens, node token rotation, a single SHA-256 token representation and no control-plane database/Redis/encryption-secret disclosure during registration.
- Trusted-proxy restriction to loopback, node registration restricted to loopback/WG source addresses, and bot-worker node heartbeats.
- One node runtime status derivation for heartbeat + lease + WireGuard handshake, exposed as `online`, `degraded`, `wg_connected_only`, `offline` or `draining`.
- Bot-runtime leases/fencing, `node_migrations`, target fencing and source/target handoff orchestration.
- Migration ownership now changes only after the target holds a live lease, with a transaction that checks migration expiry, target fencing, source assignment and lease ownership.
- Real PostgreSQL integration tests cover source lease blocking, target acquisition, atomic ownership transfer and stale fencing behavior.

### Verified locally

- `go build ./...`, `go vet ./internal/botengine ./internal/handlers ./internal/middleware`.
- `go test ./internal/botengine ./internal/handlers ./internal/middleware` passed.
- `npx tsc --noEmit` and `npm run build` passed in the frontend.
- Real PostgreSQL migration upgrade/down/upgrade and outbox/lease/migration tests passed.
- The known full-suite exception remains `TestRenderHTMLToPNG`, which requires a Chromium runtime that is absent from this Windows environment.

### Remaining node/control-plane work

- [ ] Implement a standalone node agent binary and package it into immutable release artifacts.
- [ ] Add a real `/setup-node.sh` installer that downloads a signed/versioned node agent, configures database/Redis/encryption access safely, installs systemd and completes WireGuard enrollment.
- [ ] Implement node-scoped work claiming so a remote node can start a bot during migration before any other bot on that node exists.
- [ ] Test a real two-node migration, drain/evacuation, target crash, source crash, lease expiry and fencing-token rotation.
- [ ] Confirm reverse-proxy behavior for WG `10.66.*` source addresses in production.
- [ ] Resume the source bot after migration expiry unless the target has already become authoritative.
- [ ] Treat WG-enabled nodes with expired handshakes as unschedulable if operational testing confirms that policy.
- [ ] Complete pending security release work: rotate exposed credentials/tokens, disable simulated-payment upgrades by default, expose no public 3000/8080 ports and create an immutable production release/tag after canary validation.
- [x] Extend release and rollback gates to verify the Chinese public homepage, a non-5xx Admin page response and the unauthenticated API boundary, not only backend `/health`.

## 2026-11-20 production release checkpoint

- Production is `/opt/telegrambothub/releases/18f78a0-20261120`, pointing at code commit `18f78a0`. The previous release for rollback is `/opt/telegrambothub/releases/c2963fc-20261106`.
- Added a public pre-enrollment Bootstrap path guarded by a one-time 15-minute token and per-IP rate limit; WireGuard is no longer a chicken-and-egg prerequisite for a new node.
- Expired migration handoffs now invalidate the unacknowledged target runtime lease so a remote worker cannot keep running after the source retains ownership.
- Added reproducible frontend and migration packaging, release preparation, canary, activation, and production verification scripts under `scripts/`.
- Production migrations `035_two_way_inbox.sql` and `036_security_and_node_runtime.sql` are applied. The only active Bot remains `active`.
- Public Chinese/English pages and Admin return 200; unauthenticated `/api/auth/me` returns 401. Ports 3000 and 8080 remain loopback-only.
- The activation gate demonstrated automatic rollback twice while the release layout, cache permissions, and immutable Next manifests were repaired. The final activation passed.
- Frontend installation reported 6 dependency audit findings (1 moderate, 4 high, 1 critical); no automatic `npm audit fix` was applied during the production window. Review and pin the affected packages separately.
- The standalone Node Agent and artifact-backed `/setup-node.sh` installer remain incomplete. Do not present the node installation wizard as functional until a signed Agent artifact, node-scoped credentials, WireGuard enrollment, and a real two-node migration drill are delivered.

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
- [x] Bot-runtime leases and fencing tokens prevent two nodes from owning the same Bot.
- [x] Node migration state remains source-owned until the target acquires a fenced runtime lease.
- [ ] Standalone node agent and node-scoped assignment delivery before a target has any Bot process.
- [x] Node drain/maintenance mode and safe bot reassignment.
- [ ] Resume the source Bot when migration times out and safely stop the target if it had acquired a lease before the cutover.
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
