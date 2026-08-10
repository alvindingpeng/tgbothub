'use client';

import { useTranslations } from 'next-intl';
import ActionListEditor, { type Action } from '@/app/[locale]/automation/ActionListEditor';
import type { InteractionButton, InteractionBehaviorType, InteractionAction } from '@/lib/types';
import { useActionEditorCtx } from '@/lib/useActionEditorCtx';

const BEHAVIORS: { value: InteractionBehaviorType; key: string }[] = [
  { value: 'navigate', key: 'behaviorNavigate' },
  { value: 'run_actions', key: 'behaviorRunActions' },
  { value: 'command', key: 'behaviorCommand' },
  { value: 'url', key: 'behaviorUrl' },
  { value: 'web_app', key: 'behaviorWebApp' },
  { value: 'share', key: 'behaviorShare' },
  { value: 'switch_inline_current', key: 'behaviorSwitchInlineCurrent' },
  { value: 'switch_inline_chosen', key: 'behaviorSwitchInlineChosen' },
  { value: 'login_url', key: 'behaviorLoginUrl' },
];

const OPERATORS = ['contains', 'equals', 'regex', 'is_empty'];
const SOURCES = ['message', 'var'];

interface Props {
  button: InteractionButton;
  menuOptions: { value: string; label: string }[];
  commandOptions: { value: string; label: string }[];
  onChange: (b: InteractionButton) => void;
  tr: (k: string) => string;
}

export default function ButtonInspector({ button, menuOptions, commandOptions, onChange, tr }: Props) {
  const trA = useTranslations('automation');
  const { ctx } = useActionEditorCtx(trA);

  const inputCls =
    'w-full rounded border border-zinc-200 px-2 py-1 text-xs outline-none focus:border-indigo-400 dark:border-zinc-700 dark:bg-zinc-900';
  const labelCls = 'block text-[11px] font-medium text-zinc-500 dark:text-zinc-400 mb-1';

  const set = (patch: Partial<InteractionButton>) => onChange({ ...button, ...patch });

  const setBehaviorType = (t: InteractionBehaviorType) => {
    const b: InteractionButton = { ...button, behavior: { type: t } };
    if (t === 'navigate') b.behavior.navigate = button.behavior.navigate ?? { target_menu_id: '', mode: 'edit' };
    if (t === 'run_actions')
      b.behavior.run_actions =
        button.behavior.run_actions ?? { actions: [], answer_callback: { text: '', show_alert: false } };
    if (t === 'command')
      b.behavior.command =
        button.behavior.command ?? {
          command_id: '',
          command_name: '',
          args: '',
          answer_callback: { text: '', show_alert: false },
        };
    if (t === 'url') b.behavior.url = button.behavior.url ?? { href: '' };
    if (t === 'web_app') b.behavior.web_app = button.behavior.web_app ?? { href: '' };
    if (t === 'share') b.behavior.share = button.behavior.share ?? { query: '' };
    if (t === 'switch_inline_current')
      b.behavior.switch_inline_current = button.behavior.switch_inline_current ?? {
        query: '',
        allow_user_chats: false,
        allow_bot_chats: false,
        allow_group_chats: false,
        allow_channel_chats: false,
      };
    if (t === 'switch_inline_chosen')
      b.behavior.switch_inline_chosen = button.behavior.switch_inline_chosen ?? {
        query: '',
        allow_user_chats: false,
        allow_bot_chats: false,
        allow_group_chats: false,
        allow_channel_chats: false,
      };
    if (t === 'login_url')
      b.behavior.login_url = button.behavior.login_url ?? { url: '', forward_text: '', bot_username: '', request_write_access: false };
    onChange(b);
  };

  const beh = button.behavior;

  const setCondition = (patch: Partial<NonNullable<InteractionButton['condition']>>) => {
    const base = button.condition && button.condition.enabled
      ? button.condition
      : { enabled: true, if: { source: 'message', key: 'text', operator: 'contains', value: '' } };
    set({ condition: { ...base, ...patch } });
  };

  return (
    <div className="space-y-3 rounded-lg border border-zinc-200 p-3 dark:border-zinc-800">
      <div className="grid grid-cols-2 gap-2">
        <div>
          <label className={labelCls}>{tr('buttonText')}</label>
          <input value={button.text} onChange={(e) => set({ text: e.target.value })} className={inputCls} />
        </div>
        <div>
          <label className={labelCls}>{tr('buttonTextEn')}</label>
          <input value={button.text_en} onChange={(e) => set({ text_en: e.target.value })} className={inputCls} />
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <label className="flex items-center gap-1 text-xs text-zinc-500">
          <input type="checkbox" checked={button.enabled} onChange={(e) => set({ enabled: e.target.checked })} />
          {tr('menuEnabled')}
        </label>
        <div className="flex items-center gap-1">
          <label className="text-[11px] text-zinc-500">{tr('buttonRow')}</label>
          <input
            type="number"
            value={button.row}
            onChange={(e) => set({ row: Number(e.target.value) })}
            className={`${inputCls} w-16`}
          />
        </div>
        <div className="flex items-center gap-1">
          <label className="text-[11px] text-zinc-500">{tr('buttonCol')}</label>
          <input
            type="number"
            value={button.col}
            onChange={(e) => set({ col: Number(e.target.value) })}
            className={`${inputCls} w-16`}
          />
        </div>
      </div>

      <div>
        <label className={labelCls}>{tr('behavior')}</label>
        <select
          value={beh.type}
          onChange={(e) => setBehaviorType(e.target.value as InteractionBehaviorType)}
          className={inputCls}
        >
          {BEHAVIORS.map((b) => (
            <option key={b.value} value={b.value}>
              {tr(b.key)}
            </option>
          ))}
        </select>
      </div>

      {/* 行为子配置 */}
      {beh.type === 'navigate' && (
        <div className="space-y-2 rounded border border-zinc-100 p-2 dark:border-zinc-800">
          <div>
            <label className={labelCls}>{tr('targetMenu')}</label>
            <select
              value={beh.navigate?.target_menu_id ?? ''}
              onChange={(e) =>
                set({ behavior: { ...beh, navigate: { target_menu_id: e.target.value, mode: beh.navigate?.mode ?? 'edit' } } })
              }
              className={inputCls}
            >
              <option value="">—</option>
              {menuOptions.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className={labelCls}>{tr('mode')}</label>
            <select
              value={beh.navigate?.mode ?? 'edit'}
              onChange={(e) =>
                set({ behavior: { ...beh, navigate: { target_menu_id: beh.navigate?.target_menu_id ?? '', mode: e.target.value } } })
              }
              className={inputCls}
            >
              <option value="edit">{tr('modeEdit')}</option>
              <option value="send">{tr('modeSend')}</option>
            </select>
          </div>
        </div>
      )}

      {beh.type === 'url' && (
        <div>
          <label className={labelCls}>URL</label>
          <input value={beh.url?.href ?? ''} onChange={(e) => set({ behavior: { ...beh, url: { href: e.target.value } } })} className={inputCls} />
        </div>
      )}

      {beh.type === 'web_app' && (
        <div>
          <label className={labelCls}>Web App URL</label>
          <input value={beh.web_app?.href ?? ''} onChange={(e) => set({ behavior: { ...beh, web_app: { href: e.target.value } } })} className={inputCls} />
        </div>
      )}

      {beh.type === 'share' && (
        <div>
          <label className={labelCls}>{tr('shareQuery')}</label>
          <input value={beh.share?.query ?? ''} onChange={(e) => set({ behavior: { ...beh, share: { query: e.target.value } } })} className={inputCls} />
        </div>
      )}

      {beh.type === 'switch_inline_current' && (
        <div>
          <label className={labelCls}>{tr('switchInlineQuery')}</label>
          <input
            value={beh.switch_inline_current?.query ?? ''}
            onChange={(e) => set({ behavior: { ...beh, switch_inline_current: { ...(beh.switch_inline_current ?? { allow_user_chats: false, allow_bot_chats: false, allow_group_chats: false, allow_channel_chats: false }), query: e.target.value } } })}
            className={inputCls}
          />
          <p className="mt-1 text-[11px] text-zinc-400">{tr('switchInlineCurrentHint')}</p>
        </div>
      )}

      {beh.type === 'switch_inline_chosen' && (
        <div className="space-y-2 rounded border border-zinc-100 p-2 dark:border-zinc-800">
          <div>
            <label className={labelCls}>{tr('switchInlineQuery')}</label>
            <input
              value={beh.switch_inline_chosen?.query ?? ''}
              onChange={(e) => set({ behavior: { ...beh, switch_inline_chosen: { ...(beh.switch_inline_chosen ?? { allow_user_chats: false, allow_bot_chats: false, allow_group_chats: false, allow_channel_chats: false }), query: e.target.value } } })}
              className={inputCls}
            />
          </div>
          <div className="grid grid-cols-2 gap-x-3 gap-y-1">
            <label className="flex items-center gap-1 text-[11px] text-zinc-500">
              <input
                type="checkbox"
                checked={beh.switch_inline_chosen?.allow_user_chats ?? false}
                onChange={(e) => set({ behavior: { ...beh, switch_inline_chosen: { ...(beh.switch_inline_chosen ?? { query: '', allow_user_chats: false, allow_bot_chats: false, allow_group_chats: false, allow_channel_chats: false }), allow_user_chats: e.target.checked } } })}
              />
              {tr('allowUserChats')}
            </label>
            <label className="flex items-center gap-1 text-[11px] text-zinc-500">
              <input
                type="checkbox"
                checked={beh.switch_inline_chosen?.allow_bot_chats ?? false}
                onChange={(e) => set({ behavior: { ...beh, switch_inline_chosen: { ...(beh.switch_inline_chosen ?? { query: '', allow_user_chats: false, allow_bot_chats: false, allow_group_chats: false, allow_channel_chats: false }), allow_bot_chats: e.target.checked } } })}
              />
              {tr('allowBotChats')}
            </label>
            <label className="flex items-center gap-1 text-[11px] text-zinc-500">
              <input
                type="checkbox"
                checked={beh.switch_inline_chosen?.allow_group_chats ?? false}
                onChange={(e) => set({ behavior: { ...beh, switch_inline_chosen: { ...(beh.switch_inline_chosen ?? { query: '', allow_user_chats: false, allow_bot_chats: false, allow_group_chats: false, allow_channel_chats: false }), allow_group_chats: e.target.checked } } })}
              />
              {tr('allowGroupChats')}
            </label>
            <label className="flex items-center gap-1 text-[11px] text-zinc-500">
              <input
                type="checkbox"
                checked={beh.switch_inline_chosen?.allow_channel_chats ?? false}
                onChange={(e) => set({ behavior: { ...beh, switch_inline_chosen: { ...(beh.switch_inline_chosen ?? { query: '', allow_user_chats: false, allow_bot_chats: false, allow_group_chats: false, allow_channel_chats: false }), allow_channel_chats: e.target.checked } } })}
              />
              {tr('allowChannelChats')}
            </label>
          </div>
        </div>
      )}

      {beh.type === 'login_url' && (
        <div className="space-y-2 rounded border border-zinc-100 p-2 dark:border-zinc-800">
          <div>
            <label className={labelCls}>URL</label>
            <input
              value={beh.login_url?.url ?? ''}
              onChange={(e) => set({ behavior: { ...beh, login_url: { ...(beh.login_url ?? { forward_text: '', bot_username: '', request_write_access: false }), url: e.target.value } } })}
              placeholder="https://example.com/login"
              className={inputCls}
            />
          </div>
          <div>
            <label className={labelCls}>{tr('loginForwardText')}</label>
            <input
              value={beh.login_url?.forward_text ?? ''}
              onChange={(e) => set({ behavior: { ...beh, login_url: { ...(beh.login_url ?? { url: '', bot_username: '', request_write_access: false }), forward_text: e.target.value } } })}
              className={inputCls}
            />
          </div>
          <div>
            <label className={labelCls}>{tr('loginBotUsername')}</label>
            <input
              value={beh.login_url?.bot_username ?? ''}
              onChange={(e) => set({ behavior: { ...beh, login_url: { ...(beh.login_url ?? { url: '', forward_text: '', request_write_access: false }), bot_username: e.target.value } } })}
              className={inputCls}
            />
          </div>
          <label className="flex items-center gap-1 text-[11px] text-zinc-500">
            <input
              type="checkbox"
              checked={beh.login_url?.request_write_access ?? false}
              onChange={(e) => set({ behavior: { ...beh, login_url: { ...(beh.login_url ?? { url: '', forward_text: '', bot_username: '' }), request_write_access: e.target.checked } } })}
            />
            {tr('loginRequestWriteAccess')}
          </label>
        </div>
      )}

      {beh.type === 'command' && (
        <div className="space-y-2 rounded border border-zinc-100 p-2 dark:border-zinc-800">
          <div>
            <label className={labelCls}>{tr('commandPick')}</label>
            <select
              value={beh.command?.command_id ?? ''}
              onChange={(e) => {
                const opt = commandOptions.find((o) => o.value === e.target.value);
                set({
                  behavior: {
                    ...beh,
                    command: {
                      command_id: e.target.value,
                      command_name: opt?.label ?? '',
                      args: beh.command?.args ?? '',
                      answer_callback: beh.command?.answer_callback ?? { text: '', show_alert: false },
                      after: beh.command?.after,
                    },
                  },
                });
              }}
              className={inputCls}
            >
              <option value="">—</option>
              {commandOptions.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className={labelCls}>{tr('commandArgs')}</label>
            <input
              value={beh.command?.args ?? ''}
              onChange={(e) =>
                set({
                  behavior: {
                    ...beh,
                    command: {
                      command_id: beh.command?.command_id ?? '',
                      command_name: beh.command?.command_name ?? '',
                      args: e.target.value,
                      answer_callback: beh.command?.answer_callback ?? { text: '', show_alert: false },
                      after: beh.command?.after,
                    },
                  },
                })
              }
              placeholder={tr('commandArgsHint')}
              className={inputCls}
            />
          </div>
          <div className="grid grid-cols-2 gap-2">
            <div>
              <label className={labelCls}>{tr('answerCallbackText')}</label>
              <input
                value={beh.command?.answer_callback?.text ?? ''}
                onChange={(e) =>
                  set({
                    behavior: {
                      ...beh,
                      command: {
                        command_id: beh.command?.command_id ?? '',
                        command_name: beh.command?.command_name ?? '',
                        args: beh.command?.args ?? '',
                        answer_callback: { text: e.target.value, show_alert: beh.command?.answer_callback?.show_alert ?? false },
                        after: beh.command?.after,
                      },
                    },
                  })
                }
                className={inputCls}
              />
            </div>
            <div className="flex items-end">
              <label className="flex items-center gap-1 text-xs text-zinc-500">
                <input
                  type="checkbox"
                  checked={beh.command?.answer_callback?.show_alert ?? false}
                  onChange={(e) =>
                    set({
                      behavior: {
                        ...beh,
                        command: {
                          command_id: beh.command?.command_id ?? '',
                          command_name: beh.command?.command_name ?? '',
                          args: beh.command?.args ?? '',
                          answer_callback: {
                            text: beh.command?.answer_callback?.text ?? '',
                            show_alert: e.target.checked,
                          },
                          after: beh.command?.after,
                        },
                      },
                    })
                  }
                />
                {tr('showAlert')}
              </label>
            </div>
          </div>
          <div>
            <label className={labelCls}>{tr('afterAction')}</label>
            <div className="flex gap-2">
              <select
                value={beh.command?.after?.type ?? 'stay'}
                onChange={(e) =>
                  set({
                    behavior: {
                      ...beh,
                      command: {
                        command_id: beh.command?.command_id ?? '',
                        command_name: beh.command?.command_name ?? '',
                        args: beh.command?.args ?? '',
                        answer_callback: beh.command?.answer_callback ?? { text: '', show_alert: false },
                        after: {
                          type: e.target.value,
                          target_menu_id: beh.command?.after?.target_menu_id ?? '',
                        },
                      },
                    },
                  })
                }
                className={inputCls}
              >
                <option value="stay">{tr('afterStay')}</option>
                <option value="navigate">{tr('afterNavigate')}</option>
                <option value="close">{tr('afterClose')}</option>
              </select>
              {beh.command?.after?.type === 'navigate' && (
                <select
                  value={beh.command?.after?.target_menu_id ?? ''}
                  onChange={(e) =>
                    set({
                      behavior: {
                        ...beh,
                        command: {
                          command_id: beh.command?.command_id ?? '',
                          command_name: beh.command?.command_name ?? '',
                          args: beh.command?.args ?? '',
                          answer_callback: beh.command?.answer_callback ?? { text: '', show_alert: false },
                          after: { type: 'navigate', target_menu_id: e.target.value },
                        },
                      },
                    })
                  }
                  className={inputCls}
                >
                  <option value="">—</option>
                  {menuOptions.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              )}
            </div>
          </div>
        </div>
      )}

      {beh.type === 'run_actions' && (
        <div className="space-y-2 rounded border border-zinc-100 p-2 dark:border-zinc-800">
          <ActionListEditor
            ctx={ctx}
            actions={(beh.run_actions?.actions ?? []) as Action[]}
            onChange={(next) =>
              set({
                behavior: {
                  ...beh,
                  run_actions: {
                    actions: next as InteractionAction[],
                    answer_callback: beh.run_actions?.answer_callback ?? { text: '', show_alert: false },
                    after: beh.run_actions?.after,
                  },
                },
              })
            }
            emptyHint={trA('m4.noActionYet')}
          />
          <div className="grid grid-cols-2 gap-2">
            <div>
              <label className={labelCls}>{tr('answerCallbackText')}</label>
              <input
                value={beh.run_actions?.answer_callback?.text ?? ''}
                onChange={(e) =>
                  set({
                    behavior: {
                      ...beh,
                      run_actions: {
                        actions: beh.run_actions?.actions ?? [],
                        answer_callback: { text: e.target.value, show_alert: beh.run_actions?.answer_callback?.show_alert ?? false },
                        after: beh.run_actions?.after,
                      },
                    },
                  })
                }
                className={inputCls}
              />
            </div>
            <div className="flex items-end">
              <label className="flex items-center gap-1 text-xs text-zinc-500">
                <input
                  type="checkbox"
                  checked={beh.run_actions?.answer_callback?.show_alert ?? false}
                  onChange={(e) =>
                    set({
                      behavior: {
                        ...beh,
                        run_actions: {
                          actions: beh.run_actions?.actions ?? [],
                          answer_callback: {
                            text: beh.run_actions?.answer_callback?.text ?? '',
                            show_alert: e.target.checked,
                          },
                          after: beh.run_actions?.after,
                        },
                      },
                    })
                  }
                />
                {tr('showAlert')}
              </label>
            </div>
          </div>
          <div>
            <label className={labelCls}>{tr('afterAction')}</label>
            <div className="flex gap-2">
              <select
                value={beh.run_actions?.after?.type ?? 'stay'}
                onChange={(e) =>
                  set({
                    behavior: {
                      ...beh,
                      run_actions: {
                        actions: beh.run_actions?.actions ?? [],
                        answer_callback: beh.run_actions?.answer_callback ?? { text: '', show_alert: false },
                        after: {
                          type: e.target.value,
                          target_menu_id: beh.run_actions?.after?.target_menu_id ?? '',
                        },
                      },
                    },
                  })
                }
                className={inputCls}
              >
                <option value="stay">{tr('afterStay')}</option>
                <option value="navigate">{tr('afterNavigate')}</option>
                <option value="close">{tr('afterClose')}</option>
              </select>
              {beh.run_actions?.after?.type === 'navigate' && (
                <select
                  value={beh.run_actions?.after?.target_menu_id ?? ''}
                  onChange={(e) =>
                    set({
                      behavior: {
                        ...beh,
                        run_actions: {
                          actions: beh.run_actions?.actions ?? [],
                          answer_callback: beh.run_actions?.answer_callback ?? { text: '', show_alert: false },
                          after: { type: 'navigate', target_menu_id: e.target.value },
                        },
                      },
                    })
                  }
                  className={inputCls}
                >
                  <option value="">—</option>
                  {menuOptions.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              )}
            </div>
          </div>
        </div>
      )}

      {/* 条件渲染 */}
      <div className="rounded border border-zinc-100 p-2 dark:border-zinc-800">
        <label className="flex items-center gap-1 text-xs font-medium text-zinc-600 dark:text-zinc-300">
          <input
            type="checkbox"
            checked={!!button.condition?.enabled}
            onChange={(e) => {
              if (e.target.checked) setCondition({ enabled: true });
              else set({ condition: { enabled: false, if: button.condition?.if ?? { source: 'message', key: 'text', operator: 'contains', value: '' } } });
            }}
          />
          {tr('condition')}
        </label>
        {button.condition?.enabled && (
          <div className="mt-2 grid grid-cols-2 gap-2">
            <div>
              <label className={labelCls}>{tr('conditionSource')}</label>
              <select
                value={button.condition.if.source}
                onChange={(e) => setCondition({ if: { ...button.condition!.if, source: e.target.value } })}
                className={inputCls}
              >
                {SOURCES.map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className={labelCls}>{tr('conditionKey')}</label>
              <input
                value={button.condition.if.key}
                onChange={(e) => setCondition({ if: { ...button.condition!.if, key: e.target.value } })}
                className={inputCls}
              />
            </div>
            <div>
              <label className={labelCls}>{tr('conditionOperator')}</label>
              <select
                value={button.condition.if.operator}
                onChange={(e) => setCondition({ if: { ...button.condition!.if, operator: e.target.value } })}
                className={inputCls}
              >
                {OPERATORS.map((o) => (
                  <option key={o} value={o}>
                    {o}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className={labelCls}>{tr('conditionValue')}</label>
              <input
                value={button.condition.if.value}
                onChange={(e) => setCondition({ if: { ...button.condition!.if, value: e.target.value } })}
                className={inputCls}
              />
            </div>
            <label className="col-span-2 flex items-center gap-1 text-xs text-zinc-500">
              <input
                type="checkbox"
                checked={!!button.condition.if.negate}
                onChange={(e) => setCondition({ if: { ...button.condition!.if, negate: e.target.checked } })}
              />
              {tr('conditionNegate')}
            </label>
          </div>
        )}
      </div>
    </div>
  );
}
