'use client';

import { useEffect, useMemo, useState } from 'react';
import { useTranslations, useLocale } from 'next-intl';
import api, { getRuleSchemas } from '@/lib/api';
import type {
  RuleSchemas,
  SchemaParamSpec,
  InteractionCommand,
  InteractionParam,
  InteractionScope,
  InteractionMenu,
  InteractionCommandButtonRef,
} from '@/lib/types';
import ActionListEditor, {
  newAction,
  type Action,
  type ActionEditorCtx,
} from '@/app/[locale]/automation/ActionListEditor';
import { Plus, Trash2, CornerDownRight } from 'lucide-react';

interface CredLite {
  id: string;
  name: string;
  preview: string;
}

interface Props {
  command: InteractionCommand;
  menus: InteractionMenu[];
  referencedBy: InteractionCommandButtonRef[];
  onGotoRef: (menuId: string) => void;
  onChange: (cmd: InteractionCommand) => void;
}

const PARAM_TYPES = ['text', 'textarea', 'number', 'select', 'toggle'];
const VIS_OPTIONS = [
  { value: 'all', key: 'visAll' },
  { value: 'admin', key: 'visAdmin' },
  { value: 'member', key: 'visMember' },
  { value: 'whitelist', key: 'visWhitelist' },
];
const PM_OPTIONS = [
  { value: 'positional', key: 'pmPositional' },
  { value: 'prompt', key: 'pmPrompt' },
  { value: 'none', key: 'pmNone' },
];

export default function CommandInspector({ command, menus, referencedBy, onGotoRef, onChange }: Props) {
  const trI = useTranslations('interaction');
  const trA = useTranslations('automation');
  const locale = useLocale();

  const [schemas, setSchemas] = useState<RuleSchemas | null>(null);
  const [credentials, setCredentials] = useState<CredLite[]>([]);

  useEffect(() => {
    getRuleSchemas()
      .then(setSchemas)
      .catch(() => setSchemas(null));
    api
      .get('/credentials')
      .then((r) => {
        const arr = Array.isArray(r.data) ? r.data : [];
        setCredentials(
          arr.map((c: { id: string; name?: string; title?: string; preview?: string }) => ({
            id: c.id,
            name: c.name || c.title || c.id,
            preview: c.preview || '',
          })),
        );
      })
      .catch(() => setCredentials([]));
  }, []);

  const pickLabel = (key?: string, zh?: string, en?: string): string => {
    const fallback = locale === 'zh-CN' ? zh || en || '' : en || zh || '';
    if (!key) return fallback;
    const t = trA(key);
    return t === key ? fallback : t;
  };

  const schemaActions = useMemo(
    () =>
      (schemas?.actions || []).map((a) => ({
        value: a.type,
        label: pickLabel(a.i18n_key, a.label_zh, a.label_en),
        desc: pickLabel(a.desc_i18n_key, a.desc_zh, a.desc_en),
        params: a.params || [],
        is_branch: !!a.is_branch,
      })),
    [schemas, locale],
  );
  const schemaFields = useMemo(
    () => (schemas?.fields || []).map((f) => ({ value: f.value, label: pickLabel(f.i18n_key, f.label_zh, f.label_en) })),
    [schemas, locale],
  );
  const schemaOperators = useMemo(
    () =>
      (schemas?.operators || []).map((o) => ({
        value: o.value,
        label: pickLabel(o.i18n_key, o.label_zh, o.label_en),
        needsValue: o.needs_value,
      })),
    [schemas, locale],
  );

  const FALLBACK_ACTIONS: {
    value: string;
    label: string;
    desc: string;
    params: SchemaParamSpec[];
    is_branch?: boolean;
  }[] = [
    { value: 'delete_message', label: trA('act.delete'), desc: trA('act.deleteDesc'), params: [] },
    {
      value: 'reply',
      label: trA('act.reply'),
      desc: trA('act.replyDesc'),
      params: [{ key: 'text', type: 'text', label_zh: trA('cfg.replyText'), label_en: trA('cfg.replyText') }],
    },
    {
      value: 'send_to_chat',
      label: trA('act.sendToChat'),
      desc: trA('act.sendToChatDesc'),
      params: [{ key: 'text', type: 'text', label_zh: trA('cfg.sendText'), label_en: trA('cfg.sendText') }],
    },
    { value: 'warn', label: trA('act.warn'), desc: trA('act.warnDesc'), params: [] },
    { value: 'kick', label: trA('act.kick'), desc: trA('act.kickDesc'), params: [] },
    { value: 'ban', label: trA('act.ban'), desc: trA('act.banDesc'), params: [] },
  ];
  const FALLBACK_FIELDS = [
    { value: 'text', label: trA('field.text') },
    { value: 'caption', label: trA('field.caption') },
    { value: 'username', label: trA('field.username') },
  ];
  const FALLBACK_OPERATORS = [
    { value: 'contains', label: trA('op.contains'), needsValue: true },
    { value: 'equals', label: trA('op.equals'), needsValue: true },
    { value: 'regex', label: trA('op.regex'), needsValue: true },
    { value: 'is_empty', label: trA('op.isEmpty'), needsValue: false },
  ];

  const ACTIONS = schemas ? schemaActions : FALLBACK_ACTIONS;
  const FIELDS = schemas ? schemaFields : FALLBACK_FIELDS;
  const OPERATORS = schemas ? schemaOperators : FALLBACK_OPERATORS;

  const actionCtx: ActionEditorCtx = useMemo(
    () => ({ ACTIONS, FIELDS, OPERATORS, credentials, pickLabel, tr: trA, locale }),
    [ACTIONS, FIELDS, OPERATORS, credentials, locale],
  );

  // ---- update helpers ----
  const setCmd = (patch: Partial<InteractionCommand>) => onChange({ ...command, ...patch });
  const setScope = (patch: Partial<InteractionScope>) => setCmd({ scope: { ...command.scope, ...patch } });
  const setRate = (patch: Partial<InteractionCommand['rate_limit']>) =>
    setCmd({ rate_limit: { ...command.rate_limit, ...patch } });

  const setParam = (i: number, patch: Partial<InteractionParam>) =>
    setCmd({ params: command.params.map((p, idx) => (idx === i ? { ...p, ...patch } : p)) });
  const addParam = () =>
    setCmd({
      params: [
        ...command.params,
        { key: '', label: '', label_en: '', type: 'text', required: false, pattern: '', enum: [], prompt: '' },
      ],
    });
  const removeParam = (i: number) => setCmd({ params: command.params.filter((_, idx) => idx !== i) });

  const setActions = (next: Action[]) => setCmd({ actions: next as unknown[] });

  const inputCls =
    'w-full rounded border border-zinc-200 px-2 py-1 text-xs outline-none focus:border-indigo-400 dark:border-zinc-700 dark:bg-zinc-900';
  const labelCls = 'block text-[11px] font-medium text-zinc-500 dark:text-zinc-400 mb-1';
  const cardCls =
    'rounded-lg border border-zinc-200 p-3 dark:border-zinc-800 space-y-3';

  const menuOnly = command.menu_only === true;

  return (
    <div className="space-y-4">
      {/* 命令模式：仅菜单覆盖 vs 完全自定义 */}
      <section
        className={`rounded-lg border p-3 ${
          menuOnly
            ? 'border-sky-200 bg-sky-50 dark:border-sky-900 dark:bg-sky-950/40'
            : 'border-zinc-200 dark:border-zinc-800'
        }`}
      >
        <label className="flex items-start gap-2">
          <input
            type="checkbox"
            className="mt-0.5"
            checked={menuOnly}
            onChange={(e) => setCmd({ menu_only: e.target.checked })}
          />
          <span>
            <span className="block text-xs font-semibold text-zinc-700 dark:text-zinc-200">{trI('menuOnly')}</span>
            <span className="mt-0.5 block text-[11px] leading-relaxed text-zinc-500 dark:text-zinc-400">
              {menuOnly ? trI('menuOnlyOn') : trI('menuOnlyOff')}
            </span>
          </span>
        </label>
      </section>

      {/* 基本信息 */}
      <section className={cardCls}>
        <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{trI('basic')}</h3>

        <div className="flex items-center gap-2">
          <span className="text-zinc-400">/</span>
          <input
            value={command.name}
            onChange={(e) => setCmd({ name: e.target.value.replace(/^\/+/, '') })}
            placeholder={trI('name')}
            aria-label={trI('name')}
            readOnly={menuOnly}
            title={menuOnly ? trI('nameLockedHint') : undefined}
            className={`${inputCls} ${menuOnly ? 'cursor-not-allowed bg-zinc-50 text-zinc-500 dark:bg-zinc-900/60' : ''}`}
          />
          <label className="flex shrink-0 items-center gap-1 text-xs text-zinc-500">
            <input
              type="checkbox"
              checked={command.enabled}
              onChange={(e) => setCmd({ enabled: e.target.checked })}
            />
            {trI('enabledLabel')}
          </label>
        </div>

        {command.skill_enabled === false && (
          <div
            role="note"
            className="rounded border border-amber-300 bg-amber-50 px-3 py-2 text-xs text-amber-800 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-200"
          >
            <div className="font-semibold">{trI('skillOffNoticeTitle')}</div>
            <div className="mt-0.5 leading-relaxed">{trI('skillOffNotice')}</div>
          </div>
        )}

        <div>
          <label className={labelCls}>{trI('description')}</label>
          <textarea
            value={command.description}
            onChange={(e) => setCmd({ description: e.target.value })}
            rows={2}
            className={inputCls}
          />
        </div>
        <div>
          <label className={labelCls}>{trI('descriptionEn')}</label>
          <textarea
            value={command.description_en}
            onChange={(e) => setCmd({ description_en: e.target.value })}
            rows={2}
            className={inputCls}
          />
        </div>

        <div className="grid grid-cols-2 gap-3">
          <div>
            <label className={labelCls}>{trI('visibility')}</label>
            <select
              value={command.scope.visibility}
              onChange={(e) => setScope({ visibility: e.target.value })}
              className={inputCls}
            >
              {VIS_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {trI(o.key)}
                </option>
              ))}
            </select>
          </div>
          {!menuOnly && (
            <div>
              <label className={labelCls}>{trI('paramMode')}</label>
              <select
                value={command.param_mode}
                onChange={(e) => setCmd({ param_mode: e.target.value })}
                className={inputCls}
              >
                {PM_OPTIONS.map((o) => (
                  <option key={o.value} value={o.value}>
                    {trI(o.key)}
                  </option>
                ))}
              </select>
            </div>
          )}
        </div>

        <div className="space-y-1.5">
          <div className="flex flex-wrap gap-4">
            <label className="flex items-center gap-1 text-xs text-zinc-500">
              <input
                type="checkbox"
                checked={command.scope.in_menu}
                onChange={(e) => setScope({ in_menu: e.target.checked })}
              />
              {trI('inMenu')}
            </label>
            <label className="flex items-center gap-1 text-xs text-zinc-500">
              <input
                type="checkbox"
                checked={command.scope.visible}
                onChange={(e) => setScope({ visible: e.target.checked })}
              />
              {trI('visible')}
            </label>
          </div>
          <p className="text-[11px] leading-relaxed text-zinc-400">{trI('inMenuTip')}</p>
        </div>

        <div className={menuOnly && command.scope.visibility !== 'whitelist' ? 'hidden' : ''}>
          <label className={labelCls}>{trI('whitelistUsers')}</label>
          <input
            value={(command.scope.whitelist_user_ids || []).join(', ')}
            onChange={(e) =>
              setScope({
                whitelist_user_ids: e.target.value
                  .split(',')
                  .map((s) => Number(s.trim()))
                  .filter((n) => !Number.isNaN(n)),
              })
            }
            className={inputCls}
          />
        </div>

        {/* 频率限制（menu_only 命令不走 Studio 运行时，限流不生效，直接隐藏避免误导） */}
        <div className={`rounded border border-zinc-100 p-2 dark:border-zinc-800 ${menuOnly ? 'hidden' : ''}`}>
          <label className="flex items-center gap-1 text-xs font-medium text-zinc-600 dark:text-zinc-300">
            <input
              type="checkbox"
              checked={command.rate_limit.enabled}
              onChange={(e) => setRate({ enabled: e.target.checked })}
            />
            {trI('rateLimit')}
          </label>
          {command.rate_limit.enabled && (
            <div className="mt-2 grid grid-cols-2 gap-2">
              <div>
                <label className={labelCls}>{trI('rlPerUser')}</label>
                <input
                  type="number"
                  value={command.rate_limit.per_user_seconds}
                  onChange={(e) => setRate({ per_user_seconds: Number(e.target.value) })}
                  className={inputCls}
                />
              </div>
              <div>
                <label className={labelCls}>{trI('rlPerChat')}</label>
                <input
                  type="number"
                  value={command.rate_limit.per_chat_seconds}
                  onChange={(e) => setRate({ per_chat_seconds: Number(e.target.value) })}
                  className={inputCls}
                />
              </div>
              <div className="col-span-2">
                <label className={labelCls}>{trI('rlExceeded')}</label>
                <input
                  value={command.rate_limit.exceeded_text}
                  onChange={(e) => setRate({ exceeded_text: e.target.value })}
                  className={inputCls}
                />
              </div>
            </div>
          )}
        </div>
      </section>

      {/* menu_only：行为由原技能提供，参数 / 动作链在此不生效，用说明卡取代 */}
      {menuOnly && (
        <section className="rounded-lg border border-dashed border-zinc-300 p-4 text-center dark:border-zinc-700">
          <p className="text-xs font-medium text-zinc-600 dark:text-zinc-300">{trI('menuOnlyBehaviorTitle')}</p>
          <p className="mx-auto mt-1 max-w-md text-[11px] leading-relaxed text-zinc-500 dark:text-zinc-400">
            {trI('menuOnlyBehaviorDesc')}
          </p>
          <button
            type="button"
            onClick={() => setCmd({ menu_only: false })}
            className="mt-3 rounded-md border border-indigo-200 px-3 py-1.5 text-[11px] font-medium text-indigo-600 hover:bg-indigo-50 dark:border-indigo-800 dark:text-indigo-300 dark:hover:bg-indigo-950"
          >
            {trI('menuOnlyTakeOver')}
          </button>
        </section>
      )}

      {/* 参数 */}
      <section className={`${cardCls} ${menuOnly ? 'hidden' : ''}`}>
        <div className="flex items-center justify-between">
          <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{trI('paramsTitle')}</h3>
          <button
            type="button"
            onClick={addParam}
            className="inline-flex items-center gap-1 rounded border border-zinc-200 px-2 py-1 text-xs text-zinc-700 hover:bg-zinc-50 dark:border-zinc-700 dark:text-zinc-200 dark:hover:bg-zinc-800"
          >
            <Plus className="h-3.5 w-3.5" />
            {trI('addParam')}
          </button>
        </div>

        {command.params.length === 0 && <div className="text-xs text-zinc-400">{trI('noParams')}</div>}

        {command.params.map((p, i) => (
          <div key={i} className="rounded border border-zinc-100 p-2 dark:border-zinc-800">
            <div className="flex items-center gap-2">
              <input
                value={p.key}
                onChange={(e) => setParam(i, { key: e.target.value.replace(/\s/g, '_') })}
                placeholder={trI('paramKey')}
                aria-label={trI('paramKey')}
                className={`${inputCls} font-mono`}
              />
              <select
                value={p.type}
                onChange={(e) => setParam(i, { type: e.target.value })}
                className={inputCls}
                aria-label={trI('paramType')}
              >
                {PARAM_TYPES.map((t) => (
                  <option key={t} value={t}>
                    {t}
                  </option>
                ))}
              </select>
              <label className="flex shrink-0 items-center gap-1 text-[11px] text-zinc-500">
                <input
                  type="checkbox"
                  checked={p.required}
                  onChange={(e) => setParam(i, { required: e.target.checked })}
                />
                {trI('paramRequired')}
              </label>
              <button
                type="button"
                onClick={() => removeParam(i)}
                aria-label={trI('delete')}
                className="rounded p-1 text-zinc-400 hover:bg-red-100 hover:text-red-500 dark:hover:bg-red-950"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            </div>
            <div className="mt-2 grid grid-cols-2 gap-2">
              <input
                value={p.label}
                onChange={(e) => setParam(i, { label: e.target.value })}
                placeholder={trI('paramLabel')}
                className={inputCls}
              />
              <input
                value={p.label_en}
                onChange={(e) => setParam(i, { label_en: e.target.value })}
                placeholder={trI('paramLabelEn')}
                className={inputCls}
              />
            </div>
            <div className="mt-2 grid grid-cols-2 gap-2">
              <input
                value={p.pattern}
                onChange={(e) => setParam(i, { pattern: e.target.value })}
                placeholder={trI('paramPattern')}
                className={`${inputCls} font-mono`}
              />
              <input
                value={(p.enum || []).join(', ')}
                onChange={(e) =>
                  setParam(i, {
                    enum: e.target.value
                      .split(',')
                      .map((s) => s.trim())
                      .filter(Boolean),
                  })
                }
                placeholder={trI('paramEnum')}
                className={inputCls}
              />
            </div>
            <input
              value={p.prompt}
              onChange={(e) => setParam(i, { prompt: e.target.value })}
              placeholder={trI('paramPrompt')}
              className={`${inputCls} mt-2`}
            />
          </div>
        ))}
      </section>

      {/* 动作链 */}
      <section className={`${cardCls} ${menuOnly ? 'hidden' : ''}`}>
        <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{trI('actionsTitle')}</h3>
        <ActionListEditor
          ctx={actionCtx}
          actions={command.actions as Action[]}
          onChange={setActions}
          emptyHint={trA('m4.noActionYet')}
        />
      </section>

      {/* 回复键盘：命令被触发时附带的 inline 键盘（引用一个面板菜单） */}
      <section className={`${cardCls} ${menuOnly ? 'hidden' : ''}`}>
        <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{trI('cmdReplyMarkup')}</h3>
        <p className="mb-2 text-[11px] leading-relaxed text-zinc-400">{trI('cmdReplyMarkupHint')}</p>
        <div className="grid grid-cols-2 gap-2">
          <div>
            <label className={labelCls}>{trI('cmdReplyMarkupType')}</label>
            <select
              value={command.reply_markup?.type === 'inline' ? 'menu' : 'none'}
              onChange={(e) => {
                if (e.target.value === 'none') setCmd({ reply_markup: null });
                else {
                  const first = menus[0]?.id ?? '';
                  const cur = command.reply_markup?.menu_ref ?? first;
                  setCmd({ reply_markup: { type: 'inline', menu_ref: cur } });
                }
              }}
              className={inputCls}
            >
              <option value="none">{trI('cmdReplyMarkupNone')}</option>
              <option value="menu">{trI('cmdReplyMarkupMenu')}</option>
            </select>
          </div>
          {command.reply_markup?.type === 'inline' && (
            <div>
              <label className={labelCls}>{trI('cmdReplyMarkupMenuRef')}</label>
              <select
                value={command.reply_markup?.menu_ref ?? ''}
                onChange={(e) => setCmd({ reply_markup: { type: 'inline', menu_ref: e.target.value } })}
                className={inputCls}
              >
                <option value="">—</option>
                {menus.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.title || m.title_en || m.id}
                  </option>
                ))}
              </select>
            </div>
          )}
        </div>
      </section>

      {/* 反向引用：哪些菜单按钮通过「调用命令」行为引用了本命令 */}
      <section className={cardCls}>
        <h3 className="text-xs font-semibold text-zinc-700 dark:text-zinc-200">{trI('refByButtonsTitle')}</h3>
        {referencedBy.length === 0 ? (
          <p className="text-[11px] leading-relaxed text-zinc-400">{trI('refByButtonsNone')}</p>
        ) : (
          <ul className="mt-2 space-y-1.5">
            {referencedBy.map((r) => (
              <li
                key={`${r.menuId}:${r.buttonId}`}
                className="flex items-center justify-between gap-2 rounded border border-zinc-100 px-2 py-1.5 text-xs dark:border-zinc-800"
              >
                <span className="flex min-w-0 items-center gap-1 truncate text-zinc-600 dark:text-zinc-300">
                  <span className="truncate text-zinc-400">{r.menuTitle || r.menuId}</span>
                  <span className="text-zinc-300">›</span>
                  <span className="truncate font-medium">{r.buttonText || trI('unnamed')}</span>
                </span>
                <button
                  type="button"
                  onClick={() => onGotoRef(r.menuId)}
                  className="inline-flex shrink-0 items-center gap-1 rounded border border-zinc-200 px-1.5 py-0.5 text-[10px] text-zinc-600 hover:bg-zinc-50 dark:border-zinc-700 dark:text-zinc-300 dark:hover:bg-zinc-800"
                >
                  <CornerDownRight className="h-3 w-3" />
                  {trI('gotoButton')}
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>
      {(referencedBy.length > 0 || !command.enabled || command.skill_enabled === false) && (
        <section className="rounded-lg border border-amber-200 bg-amber-50 p-3 dark:border-amber-900 dark:bg-amber-950/30">
          <h3 className="text-xs font-semibold text-amber-800 dark:text-amber-200">{trI('impactTitle')}</h3>
          <p className="mt-1 text-[11px] leading-relaxed text-amber-700 dark:text-amber-300">
            {!command.enabled
              ? trI('impactDisabled')
              : command.skill_enabled === false
                ? trI('impactSkillDisabled')
                : trI('impactReferenced', { n: referencedBy.length })}
          </p>
        </section>
      )}
    </div>
  );
}
