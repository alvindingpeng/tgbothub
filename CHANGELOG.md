# Changelog

All releases use semantic versions. Git tags are prefixed with `v`, for example
`v1.0.0`, and the tag must match the version in the repository root `VERSION`
file.

## 1.3.0 - 2026-12-25

- Connect five skill events to automations and allow four read-only skill commands in Studio and scheduled rules.
- Check tenant, bot, group, skill and command policies in simulation, publishing and execution. Surface dependencies and 24-hour delivery counts in skill impact previews.
- Add group-aware suggestions, four scene templates, bilingual diagnostics, failed skill action links and saved-rule plan comparisons. Fix canvas selection loops and mobile overflow.
- Give newly created workspace owners edit and publish rights. No database migration beyond 046.

## 1.2.0 - 2026-12-25

- Unify dashboard and Telegram skill validation, permission checks and command handling.
- Add configuration history, tenant templates, batch previews and side-effect-free skill previews.
- Protect AI and voice credentials at rest. Provider endpoints must use HTTPS; rotate previously exposed keys at the provider.
- Improve moderation, join verification recovery, message deduplication, order idempotency and provider metrics.
- Apply migrations 045 and 046. See [skill operations](docs/skills.md) for rollout and recovery notes.

## 1.1.0 - 2026-12-25

- Show leased worker health, Telegram menu and webhook drift and blocked skills.
- Add opt-in menu reconciliation, a workspace task center and durable alert recovery.
- Add the trusted Node Agent, capacity reservations, drain/failover and lease-fenced handoff.
- Apply migrations 043 and 044. Remote nodes require separate provisioning.

## 1.0.1 - 2026-12-25

- Use a navigation drawer below 1024px and a compact mobile toolbar.
- Adapt Studio, skills, plans, and admin grids to available space.
- Keep wide tables scrollable and dialogs within smaller screens.

## 1.0.0 - 2026-12-24

- Established the first stable TelegramBotHub platform release.
- Includes multi-tenant bots, skills, command menus, Studio automation, commerce,
  team collaboration, billing, operations, and marketplace foundations.
- Includes the production reliability, security, delivery, and frontend fixes
  validated in the 2026-12-24 audit release.
