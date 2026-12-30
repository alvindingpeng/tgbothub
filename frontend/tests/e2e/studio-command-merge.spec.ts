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
  const custom = { ...legacy, menu_only: false };
  const legacyCustom = { ...legacy, skill_id: undefined };
  const { commands, added } = mergeBuiltinCommands([legacy, custom, legacyCustom], [builtin]);
  expect(added).toBe(0);
  expect(commands[0].menu_only).toBe(true);
  expect(commands[1].menu_only).toBe(false);
  expect(commands[2].menu_only).toBeUndefined();
});
