'use client';

import { useEffect, useState } from 'react';
import { useParams } from 'next/navigation';
import AppShell from '@/components/layout/AppShell';
import { getCommands, updateCommands, syncCommands, getButtonPanel, updateButtonPanel, listBots, getBotChats, listSkillDefinitions } from '@/lib/api';
import type { CommandSetting, ButtonPanelConfig, PanelButton, BotWithStats, Chat, SkillDef } from '@/lib/types';
import { cn } from '@/lib/utils';
import { RefreshCw, Plus, Trash2, Save, GripVertical, X, Terminal } from 'lucide-react';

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
                <div className="px-4 py-2 bg-tertiary/30 text-xs font-semibold text-text-secondary">
                  {skillNameMap[skillId] || skillId}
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
