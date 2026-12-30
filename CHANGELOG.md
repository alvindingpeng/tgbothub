# Changelog

All releases use semantic versions. Git tags are prefixed with `v`, for example
`v1.0.0`, and the tag must match the version in the repository root `VERSION`
file.

## 1.4.0 - 2026-12-28

- Preview and apply Community safety, Member onboarding or Community engagement as one change. Check prerequisites, customize verification timeouts for new instances and undo from history unless settings have changed. Menu synchronization is queued with the change.
- Add trigger-specific event variables to Studio and automation, including JSON-safe webhook templates. Keep the runtime identity and group binding authoritative.

- Save new and edited rules as inactive drafts. Review, reject with a reason, resubmit, publish and restore versions in the automation editor. Only approved versions can be published.
- Persist scheduled automation runs, checkpoint confirmed actions and branch decisions, and charge each run once. Retry known failures up to five attempts. Uncertain outcomes require explicit confirmation in the task center.
- Queue store payment events in the order transaction, including out-of-stock payments. Restocking does not replay the payment. Templates never receive pickup codes or inventory contents. Private redemption is not a group trigger.
- Apply migrations 047–049 before starting workers. Keep them in place on an application rollback. A schema downgrade discards schedule metadata, combination history and event keys; back up and drain work first.
- Exercise the approval lifecycle against an isolated API on desktop and mobile; include PostgreSQL and Redis integration checks on development and release branches.

## 1.4.1 - 2026-12-30

- Sequence group onboarding through CAPTCHA, rules confirmation and the configured welcome message. The onboarding composition enables rules display and confirmation. Reverting a composition restores the prior rules settings.
- Track pickup-code delivery attempts and ambiguous Telegram outcomes. Authorized workspace editors can reopen a completed order for buyer retry, with a confirmation warning and a guard against reopening a recent in-flight send.
- Apply migration 050 before starting workers. Keep it during an application rollback. A schema downgrade converts unresolved sends to failed and removes delivery diagnostics.

## 1.4.2 - 2026-12-30

- Show the field path and reason returned by interaction publish validation in Studio. Keep the draft in place and avoid an unhandled browser rejection when publish is blocked.

## 1.4.3 - 2026-12-30

- Show the first server-side validation path and reason in the Studio publish error banner, including quick-button action issues. Add the missing bilingual behavior labels used by the button preview.

## 1.4.4 - 2026-12-30

- Restore menu-only handling for previously imported built-in commands when saved Studio configs lack the flag, without changing explicit custom commands.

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
