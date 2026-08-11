'use client';

import { useMemo, useState } from 'react';
import { useTranslations } from 'next-intl';
import { Plus, Trash2, ChevronDown, ChevronRight, ArrowUp, ArrowDown } from 'lucide-react';
import ActionListEditor, { type Action } from '@/app/[locale]/automation/ActionListEditor';
import type { InteractionMenu, InteractionButton, InteractionAction, InteractionBehaviorType, InteractionCommand } from '@/lib/types';
import { useActionEditorCtx } from '@/lib/useActionEditorCtx';
import { defaultButton, genId } from '@/lib/interactionModel';
import ButtonInspector from './ButtonInspector';
import KeyboardPreview from './KeyboardPreview';
import RichTextArea from './RichTextArea';

const BEHAVIOR_LABEL_KEY: Record<InteractionBehaviorType, string> = {
  navigate: 'behaviorNavigate',
  run_actions: 'behaviorRunActions',
  command: 'behaviorCommand',
  url: 'behaviorUrl',
  web_app: 'behaviorWebApp',
  share: 'behaviorShare',
  switch_inline_current: 'behaviorSwitchInlineCurrent',
  switch_inline_chosen: 'behaviorSwitchInlineChosen',
  login_url: 'behaviorLoginUrl',
};

const HEADER_MODES = [
  { value: 'text', key: 'headerModeText' },
  { value: 'richtext', key: 'headerModeRichtext' },
  { value: 'media', key: 'headerModeMedia' },
  { value: 'none', key: 'headerModeNone' },
];
const PARSE_MODES = [
  { value: '', key: 'parseModeNone' },
  { value: 'HTML', key: 'parseModeHtml' },
  { value: 'Markdown', key: 'parseModeMarkdown' },
  { value: 'MarkdownV2', key: 'parseModeMarkdownV2' },
];
const VIS_OPTIONS = [
  { value: 'all', key: 'visAll' },
  { value: 'admin', key: 'visAdmin' },
  { value: 'member', key: 'visMember' },
  { value: 'whitelist', key: 'visWhitelist' },
];

interface Props {
  menu: InteractionMenu;
  menus: InteractionMenu[];
  commands: InteractionCommand[];
  onChange: (m: InteractionMenu) => void;
  tr: (k: string) => string;
}

export default function MenuNodeEditor({ menu, menus, commands, onChange, tr }: Props) {
  const trA = useTranslations('automation');
  const { ctx } = useActionEditorCtx(trA);
  const [expandedBtn, setExpandedBtn] = useState<string | null>(null);

  const inputCls =
    'w-full rounded border border-zinc-200 px-2 py-1 text-xs outline-none focus:border-indigo-400 dark:border-zinc-700 dark:bg-zinc-900';
  const labelCls = 'block text-[11px] font-medium text-zinc-500 dark:text-zinc-400 mb-1';
  const cardCls = 'rounded-lg border border-zinc-200 p-3 dark:border-zinc-800 space-y-3';

  const set = (patch: Partial<InteractionMenu>) => onChange({ ...menu, ...patch });

  /**
   * 切换头部消息模式时联动 parse_mode：
   * richtext 必须走 HTML 解析，纯文本则清空，避免用户漏配导致标签原样发出。
   */
  const setHeaderMode = (mode: string) => {
    const header = { ...menu.header, mode };
    if (mode === 'richtext' && !header.parse_mode) header.parse_mode = 'HTML';
    if (mode === 'text' || mode === 'none') header.parse_mode = '';
    set({ header });
  };

  const menuOptions = useMemo(
    () =>
      menus
        .filter((m) => m.id !== menu.id)
        .map((m) => ({ value: m.id, label: m.title || m.title_en || m.id })),
    [menus, menu.id],
  );

  // 命令选择器：优先展示「已加入 Telegram 命令菜单」的自定义命令（可被按钮调用），
  // 其余命令排在后面，便于把按钮行为与命令连接起来。
  const commandOptions = useMemo(() => {
    const inMenu = commands
      .filter((c) => c.enabled && c.skill_enabled !== false && c.scope.in_menu)
      .sort((a, b) => a.order - b.order)
      .map((c) => ({ value: c.id, label: `/${c.name}` }));
    const others = commands
      .filter((c) => c.enabled && c.skill_enabled !== false && !c.scope.in_menu)
      .sort((a, b) => a.order - b.order)
      .map((c) => ({ value: c.id, label: `/${c.name}` }));
    return [...inMenu, ...others];
  }, [commands]);

  const setBtn = (id: string, patch: Partial<InteractionButton>) =>
    set({ buttons: (menu.buttons ?? []).map((b) => (b.id === id ? { ...b, ...patch } : b)) });
  const replaceBtn = (id: string, next: InteractionButton) =>
    set({ buttons: (menu.buttons ?? []).map((b) => (b.id === id ? next : b)) });
  const addBtn = () => {
    const id = genId('b');
    set({ buttons: [...(menu.buttons ?? []), defaultButton(id)] });
    setExpandedBtn(id);
  };
  const removeBtn = (id: string) => {
    set({ buttons: (menu.buttons ?? []).filter((b) => b.id !== id) });
    if (expandedBtn === id) setExpandedBtn(null);
  };
  const moveBtn = (id: string, dir: -1 | 1) => {
    const idx = (menu.buttons ?? []).findIndex((b) => b.id === id);
    const j = idx + dir;
    if (idx < 0 || j < 0 || j >= (menu.buttons ?? []).length) return;
    const arr = [...(menu.buttons ?? [])];
    [arr[idx], arr[j]] = [arr[j], arr[idx]];
    set({ buttons: arr });
  };

  return (
    <div className="space-y-4">
      {/* 基本信息 */}
      <section className={cardCls}>
        <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{tr('basic')}</h3>
        <div className="grid grid-cols-2 gap-2">
          <div>
            <label className={labelCls}>{tr('menuTitle')}</label>
            <input value={menu.title} onChange={(e) => set({ title: e.target.value })} className={inputCls} />
          </div>
          <div>
            <label className={labelCls}>{tr('menuTitleEn')}</label>
            <input value={menu.title_en} onChange={(e) => set({ title_en: e.target.value })} className={inputCls} />
          </div>
        </div>
        <label className="flex items-center gap-1 text-xs text-zinc-500">
          <input type="checkbox" checked={menu.enabled} onChange={(e) => set({ enabled: e.target.checked })} />
          {tr('menuEnabled')}
        </label>
      </section>

      {/* 布局 */}
      <section className={cardCls}>
        <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{tr('layout')}</h3>
        <div className="grid grid-cols-2 gap-2">
          <div>
            <label className={labelCls}>{tr('columns')}</label>
            <input
              type="number"
              min={1}
              max={8}
              value={menu.layout.columns}
              onChange={(e) => set({ layout: { ...menu.layout, columns: Math.min(8, Math.max(1, Number(e.target.value))) } })}
              className={inputCls}
            />
          </div>
          <div>
            <label className={labelCls}>{tr('pageSize')}</label>
            <input
              type="number"
              min={1}
              value={menu.layout.pagination.page_size}
              onChange={(e) =>
                set({ layout: { ...menu.layout, pagination: { ...menu.layout.pagination, page_size: Number(e.target.value) } } })
              }
              className={inputCls}
            />
          </div>
        </div>
        <label className="flex items-center gap-1 text-xs text-zinc-500">
          <input
            type="checkbox"
            checked={menu.layout.pagination.enabled}
            onChange={(e) => set({ layout: { ...menu.layout, pagination: { ...menu.layout.pagination, enabled: e.target.checked } } })}
          />
          {tr('pagination')}
        </label>
        <div className="flex flex-wrap gap-4">
          <label className="flex items-center gap-1 text-xs text-zinc-500">
            <input
              type="checkbox"
              checked={menu.layout.show_back}
              onChange={(e) => set({ layout: { ...menu.layout, show_back: e.target.checked } })}
            />
            {tr('showBack')}
          </label>
          <label className="flex items-center gap-1 text-xs text-zinc-500">
            <input
              type="checkbox"
              checked={menu.layout.show_close}
              onChange={(e) => set({ layout: { ...menu.layout, show_close: e.target.checked } })}
            />
            {tr('showClose')}
          </label>
        </div>
      </section>

      {/* 头部消息 */}
      <section className={cardCls}>
        <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{tr('header')}</h3>
        <div className="grid grid-cols-2 gap-2">
          <div>
            <label className={labelCls}>{tr('headerMode')}</label>
            <select value={menu.header.mode} onChange={(e) => setHeaderMode(e.target.value)} className={inputCls}>
              {HEADER_MODES.map((m) => (
                <option key={m.value} value={m.value}>
                  {tr(m.key)}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className={labelCls}>{tr('parseMode')}</label>
            <select
              value={PARSE_MODES.some((p) => p.value === menu.header.parse_mode) ? menu.header.parse_mode : ''}
              onChange={(e) => set({ header: { ...menu.header, parse_mode: e.target.value } })}
              className={inputCls}
            >
              {PARSE_MODES.map((p) => (
                <option key={p.value || 'none'} value={p.value}>
                  {tr(p.key)}
                </option>
              ))}
            </select>
          </div>
        </div>
        {menu.header.mode === 'richtext' ? (
          <RichTextArea
            value={menu.header.text}
            onChange={(v) => set({ header: { ...menu.header, text: v } })}
            rows={4}
            placeholder={tr('headerText')}
            tr={tr}
          />
        ) : (
          menu.header.mode !== 'none' && (
            <textarea
              value={menu.header.text}
              onChange={(e) => set({ header: { ...menu.header, text: e.target.value } })}
              rows={2}
              className={inputCls}
              placeholder={menu.header.mode === 'media' ? tr('mediaCaption') : tr('headerText')}
            />
          )
        )}
        {menu.header.mode === 'media' && (
          <input
            value={menu.header.media_url}
            onChange={(e) => set({ header: { ...menu.header, media_url: e.target.value } })}
            placeholder={tr('mediaUrl')}
            className={inputCls}
          />
        )}
      </section>

      {/* 访问控制 */}
      <section className={cardCls}>
        <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{tr('access')}</h3>
        <div className="grid grid-cols-2 gap-2">
          <div>
            <label className={labelCls}>{tr('visibility')}</label>
            <select
              value={menu.access.visibility}
              onChange={(e) => set({ access: { ...menu.access, visibility: e.target.value } })}
              className={inputCls}
            >
              {VIS_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {tr(o.key)}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className={labelCls}>{tr('deniedText')}</label>
            <input
              value={menu.access.denied_text}
              onChange={(e) => set({ access: { ...menu.access, denied_text: e.target.value } })}
              className={inputCls}
            />
          </div>
        </div>
        <input
          value={menu.access.whitelist_user_ids.join(', ')}
          onChange={(e) =>
            set({
              access: {
                ...menu.access,
                whitelist_user_ids: e.target.value
                  .split(',')
                  .map((s) => Number(s.trim()))
                  .filter((n) => !Number.isNaN(n)),
              },
            })
          }
          placeholder={tr('whitelistUsers')}
          className={inputCls}
        />
      </section>

      {/* 进入动作 */}
      <section className={cardCls}>
        <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{tr('onEnter')}</h3>
        <ActionListEditor
          ctx={ctx}
          actions={(menu.on_enter ?? []) as Action[]}
          onChange={(next) => set({ on_enter: next as InteractionAction[] })}
          emptyHint={trA('m4.noActionYet')}
        />
      </section>

      {/* 按钮列表 */}
      <section className={cardCls}>
        <div className="flex items-center justify-between">
          <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{tr('buttons')}</h3>
          <button
            type="button"
            onClick={addBtn}
            className="inline-flex items-center gap-1 rounded border border-zinc-200 px-2 py-1 text-xs text-zinc-700 hover:bg-zinc-50 dark:border-zinc-700 dark:text-zinc-200 dark:hover:bg-zinc-800"
          >
            <Plus className="h-3.5 w-3.5" />
            {tr('addButton')}
          </button>
        </div>

        {(menu.buttons ?? []).length === 0 && <div className="text-xs text-zinc-400">{tr('noButtons')}</div>}

        <div className="space-y-2">
          {(menu.buttons ?? []).map((b) => {
            const open = expandedBtn === b.id;
            return (
              <div key={b.id} className="rounded border border-zinc-100 dark:border-zinc-800">
                <div className="flex items-center gap-1 px-2 py-1.5">
                  <button
                    type="button"
                    onClick={() => setExpandedBtn(open ? null : b.id)}
                    aria-label={open ? 'collapse' : 'expand'}
                    className="text-zinc-400 hover:text-zinc-600"
                  >
                    {open ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
                  </button>
                  <span className={`flex-1 truncate text-xs ${b.enabled ? '' : 'line-through text-zinc-400'}`}>
                    {b.text || b.text_en || tr('unnamed')}
                  </span>
                  <span className="rounded bg-zinc-100 px-1.5 py-0.5 text-[10px] text-zinc-500 dark:bg-zinc-800">
                    {tr(BEHAVIOR_LABEL_KEY[b.behavior.type])}
                  </span>
                  <button type="button" onClick={() => moveBtn(b.id, -1)} aria-label={tr('moveUp')} className="p-0.5 text-zinc-400 hover:text-zinc-600">
                    <ArrowUp className="h-3 w-3" />
                  </button>
                  <button type="button" onClick={() => moveBtn(b.id, 1)} aria-label={tr('moveDown')} className="p-0.5 text-zinc-400 hover:text-zinc-600">
                    <ArrowDown className="h-3 w-3" />
                  </button>
                  <button type="button" onClick={() => removeBtn(b.id)} aria-label={tr('delete')} className="p-0.5 text-zinc-400 hover:bg-red-100 hover:text-red-500 dark:hover:bg-red-950">
                    <Trash2 className="h-3 w-3" />
                  </button>
                </div>
                {open && (
                  <div className="border-t border-zinc-100 p-2 dark:border-zinc-800">
                    <ButtonInspector button={b} menuOptions={menuOptions} commandOptions={commandOptions} onChange={(next) => replaceBtn(b.id, next)} tr={tr} />
                  </div>
                )}
              </div>
            );
          })}
        </div>
      </section>

      {/* 键盘预览 */}
      <section className={cardCls}>
        <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{tr('preview')}</h3>
        <KeyboardPreview menu={menu} tr={tr} />
      </section>
    </div>
  );
}
