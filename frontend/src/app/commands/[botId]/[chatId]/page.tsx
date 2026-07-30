'use client';

import { useCallback, useEffect, useState } from 'react';
import { useParams } from 'next/navigation';
import AppShell from '@/components/layout/AppShell';
import { getCommands, updateCommands, syncCommands, getButtonPanel, updateButtonPanel, listBots, getBotChats, listSkillDefinitions, listCommandInstances, createCommandInstance, updateCommandInstance, deleteCommandInstance } from '@/lib/api';
import type { CommandSetting, ButtonPanelConfig, PanelButton, BotWithStats, Chat, SkillDef, CommandMeta, CommandInstance, ConfigField } from '@/lib/types';
import { cn } from '@/lib/utils';
import RichContentEditor from '@/components/RichContentEditor';
import RichMediaEditor from '@/components/RichMediaEditor';
import { RefreshCw, Plus, Trash2, Save, GripVertical, X, Terminal, Clock } from 'lucide-react';

// ============ 多实例配置管理器 (Request 4 方案A) ============

function formatNextRun(ts: number): string {
  if (!ts) return '—';
  const d = new Date(ts * 1000);
  return d.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
}

function configSummary(cfg: Record<string, unknown>): string {
  let text = String(cfg.text ?? '');
  // 富文本内容为 JSON 时提取可读摘要
  const trimmed = text.trim();
  if (trimmed.startsWith('{')) {
    try {
      const obj = JSON.parse(trimmed);
      const t = typeof obj.text === 'string' ? obj.text : '';
      const n = Array.isArray(obj.media) ? obj.media.length : 0;
      text = (t ? t : '') + (n ? ` ［富媒体 ${n} 项］` : '');
    } catch {
      /* 解析失败保持原样 */
    }
  }
  const tt = String(cfg.time_type ?? '');
  const tv = String(cfg.time_value ?? '');
  const ttLabels: Record<string, string> = {
    once: '一次性', daily: '每日', weekly: '每周', hourly: '每小时', minutely: '每N分钟',
  };
  const ttLabel = ttLabels[tt] || tt || '一次性';
  const tvLabel = tt === 'hourly' ? `第${tv}分` : tt === 'minutely' ? `每${tv}分钟` : tv;
  return `[${ttLabel} ${tvLabel}] ${text.slice(0, 40)}${text.length > 40 ? '…' : ''}`;
}

function ParamInput({ field, value, onChange }: { field: ConfigField; value: unknown; onChange: (v: unknown) => void }) {
  const base = 'px-2 py-1.5 rounded-md border border-border bg-card text-xs w-full';
  if (field.type === 'select') {
    return (
      <select value={String(value ?? '')} onChange={(e) => onChange(e.target.value)} className={base}>
        <option value="">请选择...</option>
        {(field.options || []).map((o) => (
          <option key={o.value} value={o.value}>{o.label}</option>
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
        placeholder={field.placeholder}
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
      placeholder={field.placeholder} className={base} />
  );
}

function InstanceManager({ botId, chatId, skillId, skillName, cmd }: {
  botId: string; chatId: string; skillId: string; skillName: string; cmd: CommandMeta;
}) {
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
      setMsg(e?.response?.data?.error || '创建失败');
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
    if (!confirm('确定删除该配置？')) return;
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
            <span className="text-[10px] px-1.5 py-0.5 rounded bg-accent/10 text-accent">多实例</span>
          </div>
          <p className="text-[11px] text-text-muted mt-1">{cmd.description}{cmd.usage ? ` · ${cmd.usage}` : ''}</p>
        </div>
        <button
          onClick={() => setShowForm((v) => !v)}
          className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-accent text-white hover:bg-accent-hover transition-colors"
        >
          <Plus className="w-3.5 h-3.5" />
          添加配置
        </button>
      </div>

      {msg && <div className="px-4 py-2 text-xs text-danger bg-danger/5">{msg}</div>}

      {showForm && (
        <div className="p-4 border-b border-border bg-tertiary/20 space-y-3">
          {(cmd.params || []).map((f) => (
            <div key={f.key}>
              <label className="block text-xs font-medium mb-1">
                {f.label}
                {f.required && <span className="text-danger ml-0.5">*</span>}
              </label>
              <ParamInput field={f} value={form[f.key]} onChange={(v) => setForm((p) => ({ ...p, [f.key]: v }))} />
              {f.hint && <p className="text-[10px] text-text-muted mt-0.5">{f.hint}</p>}
            </div>
          ))}
          {cmd.examples && cmd.examples.length > 0 && (
            <p className="text-[10px] text-text-muted">示例: {cmd.examples.join(' · ')}</p>
          )}
          <div className="flex gap-2">
            <button onClick={handleCreate} disabled={busy}
              className="px-3 py-1.5 rounded-lg text-xs font-medium bg-accent text-white hover:bg-accent-hover transition-colors">
              {busy ? '保存中...' : '保存'}
            </button>
            <button onClick={() => { setShowForm(false); setMsg(''); }}
              className="px-3 py-1.5 rounded-lg text-xs font-medium bg-tertiary text-text-secondary hover:bg-hover transition-colors">
              取消
            </button>
          </div>
        </div>
      )}

      <div className="p-4">
        {instances.length === 0 ? (
          <p className="text-xs text-text-muted text-center py-4">暂无配置。点击「添加配置」创建第一条。</p>
        ) : (
          <div className="space-y-2">
            {instances.map((inst) => (
              <div key={inst.id} className="flex items-center gap-3 p-2.5 rounded-lg bg-tertiary/30">
                <div className="flex-1 min-w-0">
                  <div className="text-xs font-medium truncate">{configSummary(inst.config)}</div>
                  <div className="text-[10px] text-text-muted">下次执行: {formatNextRun(inst.next_run)}</div>
                </div>
                <button
                  onClick={() => handleToggleEnabled(inst)}
                  className={cn('text-[10px] px-2 py-1 rounded font-medium shrink-0',
                    inst.enabled ? 'bg-success/10 text-success' : 'bg-tertiary text-text-muted')}
                >
                  {inst.enabled ? '已启用' : '已停用'}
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

export default function CommandManagementPage() {
  const params = useParams();
  const botId = params.botId as string;
  const chatId = params.chatId as string;

  const [commands, setCommands] = useState<CommandSetting[]>([]);
  const [skills, setSkills] = useState<SkillDef[]>([]);
  const [botName, setBotName] = useState('');
  const [chatName, setChatName] = useState('');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [syncResult, setSyncResult] = useState('');
  const [error, setError] = useState('');

  // Button panel state
  const [panelEnabled, setPanelEnabled] = useState(false);
  const [panelButtons, setPanelButtons] = useState<PanelButton[]>([]);
  const [savingPanel, setSavingPanel] = useState(false);

  useEffect(() => {
    Promise.all([
      getCommands(botId, chatId),
      listBots(),
      getBotChats(botId),
      listSkillDefinitions(),
      getButtonPanel(botId, chatId),
    ])
      .then(([cmds, bots, chats, defs, panel]) => {
        setCommands(cmds || []);
        setSkills(defs || []);
        const bot = bots.find((b: BotWithStats) => b.id === botId);
        setBotName(bot?.first_name || '');
        const chat = chats.find((c: Chat) => String(c.id) === chatId);
        setChatName(chat?.title || '');
        setPanelEnabled(panel?.enabled || false);
        setPanelButtons(panel?.buttons || []);
      })
      .catch(() => setError('加载数据失败'))
      .finally(() => setLoading(false));
  }, [botId, chatId]);

  const handleToggle = (cmdName: string, field: 'admin_only' | 'visible' | 'in_menu') => {
    setCommands((prev) =>
      prev.map((c) =>
        c.command_name === cmdName ? { ...c, [field]: !c[field] } : c,
      ),
    );
  };

  const handleSave = async () => {
    setSaving(true);
    setError('');
    try {
      await updateCommands(botId, chatId, commands);
    } catch {
      setError('保存失败');
    }
    setSaving(false);
  };

  const handleSync = async () => {
    setSyncing(true);
    setSyncResult('');
    try {
      // 先保存再同步
      await updateCommands(botId, chatId, commands);
      const result = await syncCommands(botId, chatId);
      setSyncResult(`同步成功！普通命令 ${result.user_cmds} 个，管理员命令 ${result.admin_cmds} 个`);
    } catch (err: unknown) {
      const axiosErr = err as { response?: { data?: { error?: string } } };
      setSyncResult(axiosErr?.response?.data?.error || '同步失败');
    }
    setSyncing(false);
  };

  const handleSavePanel = async () => {
    setSavingPanel(true);
    try {
      await updateButtonPanel(botId, chatId, {
        enabled: panelEnabled,
        buttons: panelButtons,
      });
    } catch {
      setError('保存按钮面板失败');
    }
    setSavingPanel(false);
  };

  const addButton = () => {
    setPanelButtons((prev) => [...prev, { command: '', label: '', row: prev.length }]);
  };

  const removeButton = (idx: number) => {
    setPanelButtons((prev) => prev.filter((_, i) => i !== idx));
  };

  const updateButton = (idx: number, field: 'command' | 'label' | 'row', value: string | number) => {
    setPanelButtons((prev) =>
      prev.map((b, i) => (i === idx ? { ...b, [field]: value } : b)),
    );
  };

  // 按技能分组命令
  const groupedCommands = commands.reduce((acc, cmd) => {
    if (!acc[cmd.skill_id]) acc[cmd.skill_id] = [];
    acc[cmd.skill_id].push(cmd);
    return acc;
  }, {} as Record<string, CommandSetting[]>);

  const skillNameMap = skills.reduce((acc, s) => {
    acc[s.id] = s.name;
    return acc;
  }, {} as Record<string, string>);

  // 可选为按钮的命令（普通用户命令）
  const userCommands = commands.filter((c) => !c.admin_only && c.visible);

  // 支持多实例配置的命令（来自技能定义的 commands_meta）
  const multiCommands = skills.flatMap((s) =>
    (s.commands_meta || [])
      .filter((m) => m.multi_instance)
      .map((m) => ({ skillId: s.id, skillName: s.name, cmd: m })),
  );

  if (loading) {
    return (
      <AppShell title="命令管理">
        <div className="text-sm text-text-muted">加载中...</div>
      </AppShell>
    );
  }

  return (
    <AppShell title="命令管理" subtitle={`${botName} · ${chatName}`}>
      <div className="space-y-6">
        {error && (
          <div className="p-3 rounded-lg bg-danger/10 text-danger text-sm">{error}</div>
        )}

        {/* Command List Section */}
        <div className="bg-card border border-border rounded-card shadow-sm overflow-hidden">
          <div className="flex items-center justify-between p-4 border-b border-border">
            <h3 className="text-sm font-semibold">命令权限配置 ({commands.length})</h3>
            <div className="flex items-center gap-2">
              <button
                onClick={handleSave}
                disabled={saving}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-tertiary text-text-secondary hover:bg-hover transition-colors"
              >
                <Save className="w-3.5 h-3.5" />
                {saving ? '保存中...' : '保存设置'}
              </button>
              <button
                onClick={handleSync}
                disabled={syncing}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-accent text-white hover:bg-accent-hover transition-colors"
              >
                <RefreshCw className={cn('w-3.5 h-3.5', syncing && 'animate-spin')} />
                {syncing ? '同步中...' : '同步到 Telegram'}
              </button>
            </div>
          </div>

          {syncResult && (
            <div className="px-4 py-2 text-xs text-accent bg-accent/5">{syncResult}</div>
          )}

          <div className="max-h-[500px] overflow-y-auto">
            {Object.entries(groupedCommands).map(([skillId, cmds]) => (
              <div key={skillId} className="border-b border-border last:border-0">
                <div className="px-4 py-2 bg-tertiary/30 text-xs font-semibold text-text-secondary flex items-center gap-2">
                  {skillNameMap[skillId] || skillId}
                  {cmds[0]?.skill_enabled === false && (
                    <span className="text-[10px] px-1.5 py-0.5 rounded bg-danger/10 text-danger font-normal">
                      技能未启用 · 不推送不执行
                    </span>
                  )}
                </div>
                {cmds.map((cmd) => (
                  <div
                    key={cmd.command_name}
                    className="flex items-center justify-between px-4 py-2.5 border-t border-border/50 hover:bg-tertiary/20"
                  >
                    <div className="flex-1 min-w-0">
                      <div className="text-sm font-mono font-medium">/{cmd.command_name}</div>
                      <div className="text-[11px] text-text-muted truncate">{cmd.description}</div>
                    </div>
                    <div className="flex items-center gap-4 shrink-0 ml-3">
                      <button
                        onClick={() => handleToggle(cmd.command_name, 'admin_only')}
                        className={cn(
                          'text-[10px] px-2 py-1 rounded font-medium transition-colors',
                          cmd.admin_only
                            ? 'bg-warning/10 text-warning'
                            : 'bg-success/10 text-success',
                        )}
                      >
                        {cmd.admin_only ? '管理员' : '所有人'}
                      </button>
                      <label className="flex items-center gap-1 text-[11px] text-text-secondary cursor-pointer">
                        <input
                          type="checkbox"
                          checked={cmd.in_menu}
                          onChange={() => handleToggle(cmd.command_name, 'in_menu')}
                          className="w-3.5 h-3.5 rounded"
                        />
                        菜单可见
                      </label>
                    </div>
                  </div>
                ))}
              </div>
            ))}
          </div>
        </div>

        {/* Multi-Instance Command Config Section */}
        {multiCommands.map(({ skillId, skillName, cmd }) => (
          <InstanceManager
            key={`${skillId}/${cmd.name}`}
            botId={botId}
            chatId={chatId}
            skillId={skillId}
            skillName={skillName}
            cmd={cmd}
          />
        ))}

        {/* Button Panel Section */}
        <div className="bg-card border border-border rounded-card shadow-sm">
          <div className="flex items-center justify-between p-4 border-b border-border">
            <div className="flex items-center gap-2">
              <h3 className="text-sm font-semibold">群组快捷按钮面板</h3>
              <span className="text-[10px] px-1.5 py-0.5 rounded bg-tertiary text-text-muted">
                /menu 触发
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
                启用
              </label>
              <button
                onClick={handleSavePanel}
                disabled={savingPanel}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-accent text-white hover:bg-accent-hover transition-colors"
              >
                <Save className="w-3.5 h-3.5" />
                {savingPanel ? '保存中...' : '保存面板'}
              </button>
            </div>
          </div>

          <div className="p-4 space-y-2">
            {panelButtons.length === 0 && (
              <div className="text-center py-6">
                <Terminal className="w-8 h-8 mx-auto text-text-muted mb-2" />
                <p className="text-xs text-text-muted">还没有添加按钮。点击下方按钮添加。</p>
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
                  <option value="">选择命令...</option>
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
                  placeholder="按钮文字"
                  className="px-2 py-1.5 rounded-md border border-border bg-card text-xs w-32"
                />
                <input
                  type="number"
                  value={btn.row}
                  onChange={(e) => updateButton(idx, 'row', Number(e.target.value))}
                  min={0}
                  max={10}
                  className="px-2 py-1.5 rounded-md border border-border bg-card text-xs w-14 text-center"
                  title="行号（同一行的按钮排在一起）"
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
              添加按钮
            </button>
          </div>
        </div>
      </div>
    </AppShell>
  );
}
