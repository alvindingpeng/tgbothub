'use client';

/**
 * ActionListEditor —— 可递归的动作序列编辑器（M3 on_error + M4 条件分支）
 *
 * 设计要点：
 *  1. 单一组件同时服务「表单模式」与「可视化 inspector」，避免两套编辑逻辑漂移。
 *  2. branch 动作把子动作放在 branch.then / branch.else 里，组件对自身递归渲染。
 *  3. 递归深度硬上限 MAX_DEPTH，防止用户造出无法阅读（也难以调试）的深层嵌套。
 *  4. 全部编辑走 onChange(next) 不可变更新，父层只需 setState，无需关心路径。
 */

import { Plus, Trash2, ArrowUp, ArrowDown, GitBranch, AlertTriangle } from 'lucide-react';
import type { SchemaParamSpec } from '@/lib/types';
import { useState } from 'react';
import { useParams } from 'next/navigation';
import api from '@/lib/api';
import { skillDiagnostic } from '@/lib/skillDiagnostics';

// ---------- 类型（与后端 ruleengine.Action / Branch 对齐） ----------
export interface BranchCondition {
  source: string; // message | var
  key: string;
  operator: string;
  value: string;
  negate?: boolean;
}
export interface Branch {
  if: BranchCondition;
  then: Action[];
  else?: Action[];
}
export interface Action {
  type: string;
  config?: Record<string, unknown>;
  on_error?: string; // '' | 'continue' | 'stop'
  branch?: Branch;
}

export interface ActionMeta {
  value: string;
  label: string;
  desc: string;
  params: SchemaParamSpec[];
  is_branch?: boolean;
}

export interface ActionEditorCtx {
  ACTIONS: ActionMeta[];
  FIELDS: { value: string; label: string }[];
  OPERATORS: { value: string; label: string; needsValue: boolean }[];
  credentials?: { id: string; name: string; preview: string }[];
  pickLabel: (key?: string, zh?: string, en?: string) => string;
  tr: (k: string) => string;
  locale: string;
}

export const MAX_BRANCH_DEPTH = 3;

// ---------- 工厂函数 ----------
export function defaultBranchCondition(): BranchCondition {
  return { source: 'message', key: 'text', operator: 'contains', value: '', negate: false };
}

export function paramsOf(ctx: ActionEditorCtx, type: string): SchemaParamSpec[] {
  return ctx.ACTIONS.find((x) => x.value === type)?.params || [];
}

export function newAction(ctx: ActionEditorCtx, type = 'delete_message'): Action {
  const config: Record<string, unknown> = {};
  paramsOf(ctx, type).forEach((f) => {
    if (f.default !== undefined) config[f.key] = f.default;
  });
  const a: Action = { type, config };
  if (type === 'branch') a.branch = { if: defaultBranchCondition(), then: [], else: [] };
  return a;
}

/** 递归清洗为后端可解析的最小结构（丢弃 UI 冗余字段、补齐缺省） */
export function serializeActions(list: Action[]): Record<string, unknown>[] {
  return (list || [])
    .filter((a) => a && a.type)
    .map((a) => {
      const o: Record<string, unknown> = { type: a.type, config: a.config || {} };
      if (a.on_error === 'stop') o.on_error = 'stop';
      if (a.type === 'branch') {
        const b = a.branch || { if: defaultBranchCondition(), then: [], else: [] };
        o.branch = {
          if: {
            source: b.if?.source || 'message',
            key: b.if?.key || '',
            operator: b.if?.operator || 'contains',
            value: b.if?.value || '',
            negate: !!b.if?.negate,
          },
          then: serializeActions(b.then || []),
          else: serializeActions(b.else || []),
        };
      }
      return o;
    });
}

/** 统计一条动作链里的动作总数（含分支内部），用于摘要展示 */
export function countActions(list: Action[]): number {
  return (list || []).reduce((n, a) => {
    if (a.type === 'branch' && a.branch) {
      return n + 1 + countActions(a.branch.then || []) + countActions(a.branch.else || []);
    }
    return n + 1;
  }, 0);
}

// ---------- 参数输入控件 ----------
function ParamInput({
  ctx,
  spec,
  value,
  onChange,
}: {
  ctx: ActionEditorCtx;
  spec: SchemaParamSpec;
  value: unknown;
  onChange: (v: unknown) => void;
}) {
  const cls = 'w-full px-2 py-1.5 rounded border border-border bg-card text-xs focus:outline-none focus:border-accent';
  const plh = ctx.pickLabel(spec.placeholder_i18n_key, spec.placeholder_zh, spec.placeholder_en);
  if (spec.type === 'select') {
    return (
      <select aria-label={ctx.pickLabel(spec.i18n_key, spec.label_zh, spec.label_en)} value={String(value)} onChange={(e) => onChange(e.target.value)} className={cls}>
        <option value="" disabled>{ctx.locale === 'zh-CN' ? '请选择' : 'Select…'}</option>
        {(spec.options || []).map((o) => (
          <option key={o.value} value={o.value}>
            {ctx.locale === 'zh-CN' ? o.label_zh : o.label_en}
          </option>
        ))}
      </select>
    );
  }
  if (spec.type === 'toggle') {
    return <input type="checkbox" checked={Boolean(value)} onChange={(e) => onChange(e.target.checked)} className="w-4 h-4" />;
  }
  if (spec.type === 'textarea') {
    return <textarea value={String(value)} onChange={(e) => onChange(e.target.value)} className={cls} placeholder={plh} rows={3} />;
  }
  return (
    <input
      type={spec.type === 'number' ? 'number' : 'text'}
      value={String(value)}
      onChange={(e) => onChange(e.target.value)}
      className={cls}
      placeholder={plh}
    />
  );
}

function SkillCheck({ action, zh }: { action: Action; zh: boolean }) {
  const { botId, chatId } = useParams();
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState('');
  if (!botId || !chatId || !action.config?.command) return null;
  const check = async () => {
    setBusy(true);
    setResult('');
    try {
      const { data } = await api.post('/automations/simulate', {
        definition: { bot_id: botId, chat_id: Number(chatId), trigger: { type: 'message' }, actions: [action] },
        event: { chat_id: Number(chatId) },
      });
      const step = data.steps?.[0];
      setResult(step?.status === 'planned'
        ? (zh ? '当前发布配置允许调用，未发送消息。' : 'Allowed by the published settings. No message sent.')
        : skillDiagnostic(step?.error, zh) || (zh ? '不可用' : 'Unavailable'));
    } catch { setResult(zh ? '检查失败，请重试。' : 'Check failed. Try again.'); }
    finally { setBusy(false); }
  };
  return <div className="mt-2 flex flex-wrap items-center gap-2 text-xs">
    <button type="button" disabled={busy} className="rounded border border-border bg-card px-2 py-1 text-accent" onClick={check}>
      {zh ? '检查技能可用性' : 'Check availability'}
    </button>
    <span role="status">{busy ? '…' : result}</span>
  </div>;
}

// ---------- 分支条件编辑器 ----------
function BranchConditionEditor({
  ctx,
  cond,
  onChange,
}: {
  ctx: ActionEditorCtx;
  cond: BranchCondition;
  onChange: (patch: Partial<BranchCondition>) => void;
}) {
  const { tr, FIELDS, OPERATORS } = ctx;
  const needsValue = OPERATORS.find((o) => o.value === cond.operator)?.needsValue ?? true;
  const selCls = 'w-full px-2 py-1.5 rounded border border-border bg-card text-[11px] focus:outline-none focus:border-accent';
  return (
    <div className="rounded-lg bg-card border border-border/70 p-2.5 space-y-2">
      <div className="text-[11px] font-semibold text-text-secondary">{tr('m4.ifLabel')}</div>
      <div className="grid grid-cols-2 gap-2">
        <div>
          <label className="block text-[10px] text-text-muted mb-1">{tr('m4.source')}</label>
          <select
            value={cond.source || 'message'}
            onChange={(e) => onChange({ source: e.target.value, key: e.target.value === 'message' ? 'text' : '' })}
            className={selCls}
          >
            <option value="message">{tr('m4.sourceMessage')}</option>
            <option value="var">{tr('m4.sourceVar')}</option>
          </select>
        </div>
        <div>
          <label className="block text-[10px] text-text-muted mb-1">
            {cond.source === 'var' ? tr('m4.varKey') : tr('m4.messageField')}
          </label>
          {cond.source === 'var' ? (
            <input
              type="text"
              value={cond.key || ''}
              onChange={(e) => onChange({ key: e.target.value })}
              className={selCls}
              placeholder={tr('m4.varKeyPlaceholder')}
            />
          ) : (
            <select value={cond.key || 'text'} onChange={(e) => onChange({ key: e.target.value })} className={selCls}>
              {FIELDS.map((f) => (
                <option key={f.value} value={f.value}>
                  {f.label}
                </option>
              ))}
            </select>
          )}
        </div>
      </div>
      <div className="grid grid-cols-2 gap-2">
        <div>
          <label className="block text-[10px] text-text-muted mb-1">{tr('m4.operator')}</label>
          <select
            value={cond.operator || 'contains'}
            onChange={(e) => {
              const op = OPERATORS.find((o) => o.value === e.target.value);
              onChange({ operator: e.target.value, value: op?.needsValue ? cond.value : '' });
            }}
            className={selCls}
          >
            {OPERATORS.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </div>
        {needsValue && (
          <div>
            <label className="block text-[10px] text-text-muted mb-1">{tr('m4.compareValue')}</label>
            <input
              type="text"
              value={cond.value || ''}
              onChange={(e) => onChange({ value: e.target.value })}
              className={selCls}
              placeholder={tr('m4.compareValuePlaceholder')}
            />
          </div>
        )}
      </div>
      <label className="flex items-center gap-1.5 text-[11px] text-text-muted cursor-pointer">
        <input type="checkbox" checked={!!cond.negate} onChange={(e) => onChange({ negate: e.target.checked })} />
        {tr('m4.negate')}
      </label>
    </div>
  );
}

// ---------- 主组件 ----------
export default function ActionListEditor({
  actions,
  onChange,
  ctx,
  depth = 0,
  emptyHint,
}: {
  actions: Action[];
  onChange: (next: Action[]) => void;
  ctx: ActionEditorCtx;
  depth?: number;
  emptyHint?: string;
}) {
  const { tr, ACTIONS, credentials = [] } = ctx;
  const canNest = depth < MAX_BRANCH_DEPTH - 1;

  const patchAt = (idx: number, patch: Partial<Action>) =>
    onChange(actions.map((a, i) => (i === idx ? { ...a, ...patch } : a)));
  const removeAt = (idx: number) => onChange(actions.filter((_, i) => i !== idx));
  const moveAt = (from: number, to: number) => {
    if (to < 0 || to >= actions.length) return;
    const next = [...actions];
    const [item] = next.splice(from, 1);
    next.splice(to, 0, item);
    onChange(next);
  };
  const append = () => onChange([...actions, newAction(ctx)]);

  // 分支内不允许再出现 branch 时，从可选列表里过滤掉它
  const optionList = canNest ? ACTIONS : ACTIONS.filter((a) => a.value !== 'branch');

  const insertCredential = (idx: number, key: string, credName: string) => {
    const a = actions[idx];
    const cur = String(a.config?.[key] ?? '');
    const token = `{{credential.${credName}}}`;
    const next = cur.trim() === '' ? token : cur.replace(/\s*$/, '') + ' ' + token;
    patchAt(idx, { config: { ...(a.config || {}), [key]: next } });
  };

  return (
    <div className="space-y-2.5">
      {actions.length === 0 && (
        <p className="text-[11px] text-text-muted py-1">{emptyHint || tr('m4.emptyBranch')}</p>
      )}

      {actions.map((a, idx) => {
        const meta = ACTIONS.find((x) => x.value === a.type);
        const params = paramsOf(ctx, a.type);
        const isBranch = a.type === 'branch';
        const branch = a.branch || { if: defaultBranchCondition(), then: [], else: [] };

        return (
          <div
            key={idx}
            className={`rounded-lg p-3 ${isBranch ? 'bg-accent/5 border border-accent/30' : 'bg-tertiary'}`}
          >
            {/* 头部：序号 + 类型选择 + 删除 */}
            <div className="flex items-center gap-2">
              <span className="text-[10px] font-mono text-text-muted shrink-0 w-5">#{idx + 1}</span>
              {isBranch && <GitBranch className="w-3.5 h-3.5 text-accent shrink-0" />}
              <select
                value={a.type}
                aria-label={ctx.locale === 'zh-CN' ? '动作类型' : 'Action type'}
                onChange={(e) => {
                  const t = e.target.value;
                  const fresh = newAction(ctx, t);
                  // 切换类型时保留 on_error 设置，config/branch 重置为该类型的默认骨架
                  patchAt(idx, { type: t, config: fresh.config, branch: fresh.branch });
                }}
                className="px-2 py-1.5 rounded border border-border bg-card text-xs focus:outline-none focus:border-accent flex-1 min-w-0"
              >
                {optionList.map((ac) => (
                  <option key={ac.value} value={ac.value}>
                    {ac.label}
                  </option>
                ))}
              </select>
              <button
                onClick={() => moveAt(idx, idx - 1)}
                disabled={idx === 0}
                className="p-1 rounded hover:bg-accent/10 text-text-muted hover:text-accent disabled:opacity-30 disabled:hover:bg-transparent"
                title={tr('vf.moveUp')}
                type="button"
              >
                <ArrowUp className="w-3.5 h-3.5" />
              </button>
              <button
                onClick={() => moveAt(idx, idx + 1)}
                disabled={idx === actions.length - 1}
                className="p-1 rounded hover:bg-accent/10 text-text-muted hover:text-accent disabled:opacity-30 disabled:hover:bg-transparent"
                title={tr('vf.moveDown')}
                type="button"
              >
                <ArrowDown className="w-3.5 h-3.5" />
              </button>
              <button
                onClick={() => removeAt(idx)}
                className="p-1 rounded hover:bg-danger/10 text-text-muted hover:text-danger"
                title={tr('titleDeleteAction')}
                type="button"
              >
                <Trash2 className="w-3.5 h-3.5" />
              </button>
            </div>

            <p className="text-[11px] text-text-muted mt-1 ml-7">{meta?.desc}</p>

            {/* 普通动作参数 */}
            {!isBranch && params.length > 0 && (
              <div className="mt-2 space-y-2">
                {params.map((f) => {
                  const rawVal = (a.config?.[f.key] ?? f.default ?? (f.type === 'toggle' ? false : '')) as unknown;
                  return (
                    <div key={f.key}>
                      <label className="block text-[11px] font-medium mb-1">
                        {ctx.pickLabel(f.i18n_key, f.label_zh, f.label_en)}
                      </label>
                      {a.type === 'call_api' && ['url', 'headers', 'body'].includes(f.key) && credentials.length > 0 && (
                        <div className="mb-1.5">
                          <div className="text-[10px] text-text-muted mb-1">{tr('credRefHint')}</div>
                          <div className="flex flex-wrap gap-1">
                            {credentials.map((cr) => (
                              <button
                                key={cr.id}
                                type="button"
                                onClick={() => insertCredential(idx, f.key, cr.name)}
                                className="px-1.5 py-0.5 rounded bg-accent/10 text-accent text-[10px] font-medium hover:bg-accent/20"
                                title={cr.preview}
                              >
                                {cr.name}
                              </button>
                            ))}
                          </div>
                        </div>
                      )}
                      <ParamInput
                        ctx={ctx}
                        spec={f}
                        value={rawVal}
                        onChange={(v) => patchAt(idx, { config: { ...(a.config || {}), [f.key]: v } })}
                      />
                      {(f.hint_zh || f.hint_en) && (
                        <p className="text-[10px] text-text-muted mt-0.5">{ctx.pickLabel(undefined, f.hint_zh, f.hint_en)}</p>
                      )}
                    </div>
                  );
                })}
              </div>
            )}

            {a.type === 'call_skill' && <SkillCheck key={String(a.config?.command)} action={a} zh={ctx.locale === 'zh-CN'} />}

            {/* M3：失败处理策略（分支节点本身不执行，无需该设置） */}
            {!isBranch && (
              <div className="mt-2">
                <label className="block text-[11px] font-medium mb-1">{tr('m3.onError')}</label>
                <select
                  value={a.on_error === 'stop' ? 'stop' : 'continue'}
                  onChange={(e) => patchAt(idx, { on_error: e.target.value === 'stop' ? 'stop' : '' })}
                  className="w-full px-2 py-1.5 rounded border border-border bg-card text-xs focus:outline-none focus:border-accent"
                >
                  <option value="continue">{tr('m3.onErrorContinue')}</option>
                  <option value="stop">{tr('m3.onErrorStop')}</option>
                </select>
                <p className="text-[10px] text-text-muted mt-0.5">{tr('m3.onErrorHint')}</p>
              </div>
            )}

            {/* M4：条件分支子编辑器 */}
            {isBranch && (
              <div className="mt-2.5 space-y-2.5">
                <BranchConditionEditor
                  ctx={ctx}
                  cond={branch.if}
                  onChange={(patch) =>
                    patchAt(idx, { branch: { ...branch, if: { ...branch.if, ...patch } } })
                  }
                />

                {/* Then */}
                <div className="rounded-lg border-l-2 border-success/60 pl-2.5">
                  <div className="flex items-center justify-between mb-1.5">
                    <span className="text-[11px] font-semibold text-success">{tr('m4.thenLabel')}</span>
                    <button
                      type="button"
                      onClick={() =>
                        patchAt(idx, { branch: { ...branch, then: [...(branch.then || []), newAction(ctx)] } })
                      }
                      className="text-[10px] px-1.5 py-0.5 rounded bg-tertiary text-accent hover:bg-accent/10 flex items-center gap-1"
                    >
                      <Plus className="w-3 h-3" />
                      {tr('m4.addAction')}
                    </button>
                  </div>
                  <ActionListEditor
                    ctx={ctx}
                    depth={depth + 1}
                    actions={branch.then || []}
                    onChange={(next) => patchAt(idx, { branch: { ...branch, then: next } })}
                  />
                </div>

                {/* Else */}
                <div className="rounded-lg border-l-2 border-text-muted/40 pl-2.5">
                  <div className="flex items-center justify-between mb-1.5">
                    <span className="text-[11px] font-semibold text-text-secondary">{tr('m4.elseLabel')}</span>
                    <button
                      type="button"
                      onClick={() =>
                        patchAt(idx, { branch: { ...branch, else: [...(branch.else || []), newAction(ctx)] } })
                      }
                      className="text-[10px] px-1.5 py-0.5 rounded bg-tertiary text-accent hover:bg-accent/10 flex items-center gap-1"
                    >
                      <Plus className="w-3 h-3" />
                      {tr('m4.addAction')}
                    </button>
                  </div>
                  <ActionListEditor
                    ctx={ctx}
                    depth={depth + 1}
                    actions={branch.else || []}
                    onChange={(next) => patchAt(idx, { branch: { ...branch, else: next } })}
                  />
                </div>

                {!canNest && (
                  <p className="text-[10px] text-warning flex items-center gap-1">
                    <AlertTriangle className="w-3 h-3" />
                    {tr('m4.maxDepth')}
                  </p>
                )}
              </div>
            )}
          </div>
        );
      })}

      <button
        type="button"
        onClick={append}
        className="w-full text-[11px] px-2 py-1.5 rounded border border-dashed border-border text-accent hover:bg-accent/5 flex items-center justify-center gap-1"
      >
        <Plus className="w-3 h-3" />
        {tr('formAddAction')}
      </button>
    </div>
  );
}
