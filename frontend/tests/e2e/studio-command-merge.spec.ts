import { expect, test } from '@playwright/test';
import { commandFromBuiltin, mergeBuiltinCommands, syncBuiltinMeta } from '../../src/lib/interactionModel';

test('Studio preserves overrides and imports the live menu scope for new commands', () => {
  const builtin = { skill_id: 'checkin', command_name: 'checkin', description: 'Sign', admin_only: false, visible: true, in_menu: true, skill_enabled: true };
  const existing = { ...commandFromBuiltin(builtin, 0), name: '/CHECKIN', enabled: false };
  const catalog = [builtin, { ...builtin, command_name: 'rank' }, { ...builtin, command_name: 'reset', admin_only: true, in_menu: false }, { ...builtin, command_name: 'off', skill_enabled: false }];
  const { commands, added } = mergeBuiltinCommands([existing], catalog);
  expect(added).toBe(2);
  expect(commands[0]).toBe(existing);
  expect(commands[1].scope).toMatchObject({ visibility: 'all', in_menu: true });
  expect(commands[2].scope).toMatchObject({ visibility: 'admin', in_menu: false });
  const custom = { ...existing, menu_only: false, enabled: true };
  const [updated] = syncBuiltinMeta([custom], [{ ...builtin, skill_enabled: false }]);
  expect(updated.skill_enabled).toBeUndefined();
  expect(updated.enabled).toBe(true);
});

test('Studio restores menu-only mode for legacy builtin commands without changing custom commands', () => {
  const builtin = { skill_id: 'checkin', command_name: 'checkin', description: 'Sign', admin_only: false, visible: true, in_menu: true, skill_enabled: true };
  const legacy = { ...commandFromBuiltin(builtin, 0), menu_only: undefined };
  const custom = { ...legacy, menu_only: false, actions: [{ type: 'reply', config: { text: 'Custom' } }] };
  const legacyCustom = { ...legacy, skill_id: undefined };
  const { commands, added } = mergeBuiltinCommands([legacy, custom, legacyCustom], [builtin]);
  expect(added).toBe(0);
  expect(commands[0].menu_only).toBe(true);
  // Legacy command snapshots can explicitly carry false; exact skill identity plus an empty action list
  // is sufficient to recover menu-only semantics before metadata refresh clears the stale skill fields.
  expect(commands[1].menu_only).toBe(false);
  expect(commands[2].menu_only).toBeUndefined();
  const refreshed = syncBuiltinMeta(commands, [{ ...builtin, skill_enabled: false }]);
  expect(refreshed[0].menu_only).toBe(true);
  expect(refreshed[0].skill_enabled).toBe(false);
  expect(refreshed[1].menu_only).toBe(false);
  expect(refreshed[2].menu_only).toBeUndefined();
});

test('legacy menu-only command with explicit false is recovered before Studio publish', async ({ page }) => {
  const builtin = { skill_id: 'checkin', command_name: 'checkin', description: 'Sign', admin_only: false, visible: true, in_menu: true, skill_enabled: true };
  const legacy = { ...commandFromBuiltin(builtin, 0), menu_only: false };
  const config = {
    schema_version: 1,
    bot_id: 'e2e-bot',
    chat_id: 1,
    meta: {},
    commands: [legacy],
    menus: [],
    settings: {
      menu_button: { type: 'commands', text: '', web_app_url: '' },
      callback_ttl_hours: 24,
      fallback: { enabled: false, text: '' },
    },
  };
  let publishedConfig: Record<string, unknown> | null = null;

  await page.route('**/api/**', async route => {
    const url = route.request().url();
    if (url.includes('/auth/me')) {
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ id: 'e2e-user', email: 'e2e@example.com', name: 'E2E', role: 'admin', plan: 'pro' }) });
    }
    if (url.includes('/interaction/versions')) return route.fulfill({ status: 200, contentType: 'application/json', body: '[]' });
    if (url.endsWith('/interaction/publish')) {
      publishedConfig = route.request().postDataJSON().config;
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ status: 'pending' }) });
    }
    if (url.endsWith('/interaction')) return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(config) });
    if (url.endsWith('/commands')) return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify([builtin]) });
    return route.fulfill({ status: 200, contentType: 'application/json', body: '[]' });
  });

  await page.goto('/CN/studio/e2e-bot/1');
  await page.getByRole('button', { name: /发布|Publish/ }).click();
  await expect.poll(() => (publishedConfig?.commands as Array<{ menu_only?: boolean }> | undefined)?.[0]?.menu_only).toBe(true);
});
