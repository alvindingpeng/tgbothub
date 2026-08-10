'use client';

/**
 * LegacyPanels —— 旧命令管理页中「Studio 尚未覆盖」的两块能力：
 *   1. 多实例命令配置（定时任务类命令，如定时消息）
 *   2. 旧版按钮面板（/menu 触发的 ReplyKeyboard）
 *
 * 旧页 /commands/[botId]/[chatId] 已重定向进 Studio，这里作为 Studio 的
 * 第三个 Tab 承接这些能力，保证功能不丢失。
 * i18n 沿用 commandsPage 命名空间，无需新增文案。
 */

import { useCallback, useEffect, useState } from 'react';
import { useTranslations, useLocale } from 'next-intl';
import {
  getCommands,
  getButtonPanel,
  updateButtonPanel,
  listSkillDefinitions,
  listCommandInstances,
  createCommandInstance,
  updateCommandInstance,
  deleteCommandInstance,
} from '@/lib/api';
import type {
  CommandSetting,
  PanelButton,
  SkillDef,
  CommandMeta,
  CommandInstance,
  ConfigField,
} from '@/lib/types';
import { cn } from '@/lib/utils';
import { useLocalized } from '@/lib/useLocalized';
import RichMediaEditor from '@/components/RichMediaEditor';
import { Plus, Trash2, Save, GripVertical, Terminal, Clock } from 'lucide-react';

type Tr = ReturnType<typeof useTranslations>;

function formatNextRun(ts: number, locale: string): string {
  if (!ts) return '—';
  const d = new Date(ts * 1000);
  return d.toLocaleString(locale, { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
}

function configSummary(cfg: Record<string, unknown>, tr: Tr): string {
  let text = String(cfg.text ?? '');
  const trimmed = text.trim();
  if (trimmed.startsWith('{')) {
    try {
      const obj = JSON.parse(trimmed);
      const t = typeof obj.text === 'string' ? obj.text : '';
      const n = Array.isArray(obj.media) ? obj.media.length : 0;
      text = (t ? t : '') + (n ? tr('inst.richMedia', { n }) : '');
    } catch {
      /* 解析失败保持原样 */
    }
  }
  const tt = String(cfg.time_type ?? '');
  const tv = String(cfg.time_value ?? '');
  const ttLabels: Record<string, string> = {
    once: tr('inst.once'), daily: tr('inst.daily'), weekly: tr('inst.weekly'),
    hourly: tr('inst.hourly'), minutely: tr('inst.minutely'),
  };
  const ttLabel = ttLabels[tt] || tt || tr('inst.once');
  const tvLabel = tt === 'hourly' ? tr('inst.atMinute', { v: tv })
    : tt === 'minutely' ? tr('inst.everyMinutes', { v: tv }) : tv;
  return `[${ttLabel} ${tvLabel}] ${text.slice(0, 40)}${text.length > 40 ? '…' : ''}`;
}

function ParamInput({ field, value, onChange }: { field: ConfigField; value: unknown; onChange: (v: unknown) => void }) {
  const tr = useTranslations('commandsPage');
  const L = useLocalized();
  const base = 'px-2 py-1.5 rounded-md border border-border bg-card text-xs w-full';
  if (field.type === 'select') {
    return (
      <select value={String(value ?? '')} onChange={(e) => onChange(e.target.value)} className={base}>
        <option value="">{tr('inst.selectPlaceholder')}</option>
        {(field.options || []).map((o) => (
          <option key={o.value} value={o.value}>{L(o.label, o.label_en)}</option>
        ))}
      </select>
    );
  }
  if (field.type === 'richtext') {
    return (
      <div className="rounded-md border border-border bg-card overflow-hidden">
        <RichMediaEditor value={String(value ?? '')} onChange={(json) => onChange(json)} />
      </div>
    );
  }
  if (field.type === 'textarea') {
    return (
      <textarea
        value={String(value ?? '')}
        onChange={(e) => onChange(e.target.value)}
        placeholder={L(field.placeholder, field.placeholder_en)}
        rows={3}
        className={base}
      />
    );
  }
  if (field.type === 'number') {
    return (
      <input type="number" value={String(value ?? '')} onChange={(e) => onChange(Number(e.target.value))}
        min={field.min} max={field.max} className={base} />
    );
  }
  return (
    <input type="text" value={String(value ?? '')} onChange={(e) => onChange(e.target.value)}
      placeholder={L(field.placeholder, field.placeholder_en)} className={base} />
  );
}

function InstanceManager({ botId, chatId, skillId, skillName, cmd }: {
  botId: string; chatId: string; skillId: string; skillName: string; cmd: CommandMeta;
}) {
  const tr = useTranslations('commandsPage');
  const locale = useLocale();
  const L = useLocalized();
  const [instances, setInstances] = useState<CommandInstance[]>([]);
  const [showForm, setShowForm] = useState(false);
  const [form, setForm] = useState<Record<string, unknown>>({});
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState('');

  const reload = useCallback(() => {
    listCommandInstances(botId, chatId, skillId, cmd.name)
      .then((data) => setInstances(data || []))
      .catch(() => setInstances([]));
  }, [botId, chatId, skillId, cmd.name]);

  useEffect(() => { reload(); }, [reload]);

  const handleCreate = async () => {
    setBusy(true);
    setMsg('');
    try {
      await createCommandInstance(botId, chatId, skillId, cmd.name, form);
      setForm({});
      setShowForm(false);
      reload();
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string } } };
      setMsg(e?.response?.data?.error || tr('inst.createFailed'));
    }
    setBusy(false);
  };

  const handleToggleEnabled = async (inst: CommandInstance) => {
    try {
      await updateCommandInstance(botId, chatId, inst.id, { enabled: !inst.enabled });
      reload();
    } catch { /* ignore */ }
  };

  const handleDelete = async (inst: CommandInstance) => {
    if (!confirm(tr('inst.deleteConfirm'))) return;
    try {
      await deleteCommandInstance(botId, chatId, inst.id);
      reload();
    } catch { /* ignore */ }
  };

  return (
    <div className="bg-card border border-border rounded-card shadow-sm">
      <div className="flex items-center justify-between p-4 border-b border-border">
        <div>
          <div className="flex items-center gap-2">
            <Clock className="w-4 h-4 text-accent" />
            <h3 className="text-sm font-semibold">{skillName} · /{cmd.name}</h3>
            <span className="text-[10px] px-1.5 py-0.5 rounded bg-accent/10 text-accent">{tr('inst.badgeMulti')}</span>
          </div>
          <p className="text-[11px] text-text-muted mt-1">{L(cmd.description, cmd.description_en)}{cmd.usage ? ` · ${cmd.usage}` : ''}</p>
        </div>
        <button
          onClick={() => setShowForm((v) => !v)}
          className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-accent text-white hover:bg-accent-hover transition-colors"
        >
          <Plus className="w-3.5 h-3.5" />
          {tr('inst.add')}
        </button>
      </div>

      {msg && <div className="px-4 py-2 text-xs text-danger bg-danger/5">{msg}</div>}

      {showForm && (
        <div className="p-4 border-b border-border bg-tertiary/20 space-y-3">
          {(cmd.params || []).map((f) => (
            <div key={f.key}>
              <label className="block text-xs font-medium mb-1">
                {L(f.label, f.label_en)}
                {f.required && <span className="text-danger ml-0.5">*</span>}
              </label>
              <ParamInput field={f} value={form[f.key]} onChange={(v) => setForm((p) => ({ ...p, [f.key]: v }))} />
              {(f.hint || f.hint_en) && <p className="text-[10px] text-text-muted mt-0.5">{L(f.hint, f.hint_en)}</p>}
            </div>
          ))}
          {cmd.examples && cmd.examples.length > 0 && (
            <p className="text-[10px] text-text-muted">{tr('inst.example', { list: cmd.examples.join(' · ') })}</p>
          )}
          <div className="flex gap-2">
            <button onClick={handleCreate} disabled={busy}
              className="px-3 py-1.5 rounded-lg text-xs font-medium bg-accent text-white hover:bg-accent-hover transition-colors">
              {busy ? tr('inst.saving') : tr('inst.save')}
            </button>
            <button onClick={() => { setShowForm(false); setMsg(''); }}
              className="px-3 py-1.5 rounded-lg text-xs font-medium bg-tertiary text-text-secondary hover:bg-hover transition-colors">
              {tr('inst.cancel')}
            </button>
          </div>
        </div>
      )}

      <div className="p-4">
        {instances.length === 0 ? (
          <p className="text-xs text-text-muted text-center py-4">{tr('inst.empty')}</p>
        ) : (
          <div className="space-y-2">
            {instances.map((inst) => (
              <div key={inst.id} className="flex items-center gap-3 p-2.5 rounded-lg bg-tertiary/30">
                <div className="flex-1 min-w-0">
                  <div className="text-xs font-medium truncate">{configSummary(inst.config, tr)}</div>
                  <div className="text-[10px] text-text-muted">{tr('inst.nextRun', { time: formatNextRun(inst.next_run, locale) })}</div>
                </div>
                <button
                  onClick={() => handleToggleEnabled(inst)}
                  className={cn('text-[10px] px-2 py-1 rounded font-medium shrink-0',
                    inst.enabled ? 'bg-success/10 text-success' : 'bg-tertiary text-text-muted')}
                >
                  {inst.enabled ? tr('inst.enabled') : tr('inst.disabled')}
                </button>
                <button onClick={() => handleDelete(inst)}
                  className="p-1 rounded-md hover:bg-danger/10 text-text-muted hover:text-danger shrink-0">
                  <Trash2 className="w-4 h-4" />
                </button>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

export default function LegacyPanels({ botId, chatId }: { botId: string; chatId: string }) {
  const tr = useTranslations('commandsPage');
  const L = useLocalized();

  const [commands, setCommands] = useState<CommandSetting[]>([]);
  const [skills, setSkills] = useState<SkillDef[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [panelEnabled, setPanelEnabled] = useState(false);
  const [panelButtons, setPanelButtons] = useState<PanelButton[]>([]);
  const [savingPanel, setSavingPanel] = useState(false);

  useEffect(() => {
    let alive = true;
    Promise.all([
      getCommands(botId, chatId),
      listSkillDefinitions(),
      getButtonPanel(botId, chatId),
    ])
      .then(([cmds, defs, panel]) => {
        if (!alive) return;
        setCommands(cmds || []);
        setSkills(defs || []);
        setPanelEnabled(panel?.enabled || false);
        setPanelButtons(panel?.buttons || []);
      })
      .catch(() => { if (alive) setError(tr('loadFailed')); })
      .finally(() => { if (alive) setLoading(false); });
    return () => { alive = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [botId, chatId]);

  const handleSavePanel = async () => {
    setSavingPanel(true);
    try {
      await updateButtonPanel(botId, chatId, { enabled: panelEnabled, buttons: panelButtons });
    } catch {
      setError(tr('savePanelFailed'));
    }
    setSavingPanel(false);
  };

  const addButton = () => setPanelButtons((prev) => [...prev, { command: '', label: '', row: prev.length }]);
  const removeButton = (idx: number) => setPanelButtons((prev) => prev.filter((_, i) => i !== idx));
  const updateButton = (idx: number, field: 'command' | 'label' | 'row', value: string | number) =>
    setPanelButtons((prev) => prev.map((b, i) => (i === idx ? { ...b, [field]: value } : b)));

  const userCommands = commands.filter((c) => !c.admin_only && c.visible);

  const multiCommands = skills.flatMap((s) =>
    (s.commands_meta || [])
      .filter((m) => m.multi_instance)
      .map((m) => ({ skillId: s.id, skillName: L(s.name, s.name_en), cmd: m })),
  );

  if (loading) {
    return <div className="text-sm text-text-muted p-6">{tr('loading')}</div>;
  }

  return (
    <div className="space-y-5">
      {error && <div className="p-3 rounded-lg bg-danger/10 text-danger text-sm">{error}</div>}

      {/* 多实例命令配置 */}
      {multiCommands.length === 0 ? (
        <div className="bg-card border border-dashed border-border rounded-card p-6 text-center">
          <Clock className="w-7 h-7 mx-auto text-text-muted mb-2" />
          <p className="text-xs text-text-muted">{tr('inst.empty')}</p>
        </div>
      ) : (
        multiCommands.map(({ skillId, skillName, cmd }) => (
          <InstanceManager
            key={`${skillId}/${cmd.name}`}
            botId={botId}
            chatId={chatId}
            skillId={skillId}
            skillName={skillName}
            cmd={cmd}
          />
        ))
      )}

      {/* 旧版按钮面板 */}
      <div className="bg-card border border-border rounded-card shadow-sm">
        <div className="flex items-center justify-between p-4 border-b border-border">
          <div className="flex items-center gap-2">
            <h3 className="text-sm font-semibold">{tr('panel.title')}</h3>
            <span className="text-[10px] px-1.5 py-0.5 rounded bg-tertiary text-text-muted">
              {tr('panel.trigger')}
            </span>
          </div>
          <div className="flex items-center gap-2">
            <label className="flex items-center gap-1.5 text-xs cursor-pointer">
              <input
                type="checkbox"
                checked={panelEnabled}
                onChange={(e) => setPanelEnabled(e.target.checked)}
                className="w-3.5 h-3.5 rounded"
              />
              {tr('panel.enable')}
            </label>
            <button
              onClick={handleSavePanel}
              disabled={savingPanel}
              className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-accent text-white hover:bg-accent-hover transition-colors"
            >
              <Save className="w-3.5 h-3.5" />
              {savingPanel ? tr('panel.saving') : tr('panel.save')}
            </button>
          </div>
        </div>

        <div className="p-4 space-y-2">
          {panelButtons.length === 0 && (
            <div className="text-center py-6">
              <Terminal className="w-8 h-8 mx-auto text-text-muted mb-2" />
              <p className="text-xs text-text-muted">{tr('panel.empty')}</p>
            </div>
          )}
          {panelButtons.map((btn, idx) => (
            <div key={idx} className="flex items-center gap-2 p-2 rounded-lg bg-tertiary/30">
              <GripVertical className="w-4 h-4 text-text-muted shrink-0" />
              <select
                value={btn.command}
                onChange={(e) => updateButton(idx, 'command', e.target.value)}
                className="px-2 py-1.5 rounded-md border border-border bg-card text-xs flex-1"
              >
                <option value="">{tr('panel.selectCommand')}</option>
                {userCommands.map((c) => (
                  <option key={c.command_name} value={c.command_name}>
                    /{c.command_name} — {c.description.slice(0, 30)}
                  </option>
                ))}
              </select>
              <input
                type="text"
                value={btn.label}
                onChange={(e) => updateButton(idx, 'label', e.target.value)}
                placeholder={tr('panel.labelPlaceholder')}
                className="px-2 py-1.5 rounded-md border border-border bg-card text-xs w-32"
              />
              <input
                type="number"
                value={btn.row}
                onChange={(e) => updateButton(idx, 'row', Number(e.target.value))}
                min={0}
                max={10}
                className="px-2 py-1.5 rounded-md border border-border bg-card text-xs w-14 text-center"
                title={tr('panel.rowTitle')}
              />
              <button
                onClick={() => removeButton(idx)}
                className="p-1 rounded-md hover:bg-danger/10 text-text-muted hover:text-danger"
              >
                <Trash2 className="w-4 h-4" />
              </button>
            </div>
          ))}
          <button
            onClick={addButton}
            className="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-tertiary text-text-secondary hover:bg-hover transition-colors w-full justify-center"
          >
            <Plus className="w-3.5 h-3.5" />
            {tr('panel.addButton')}
          </button>
        </div>
      </div>
    </div>
  );
}
