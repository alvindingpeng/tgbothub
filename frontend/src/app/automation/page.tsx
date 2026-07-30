'use client';

import { useEffect, useState } from 'react';
import AppShell from '@/components/layout/AppShell';
import api, { listBots } from '@/lib/api';
import { cn } from '@/lib/utils';
import {
  Zap,
  Plus,
  Trash2,
  Play,
  Pause,
  Info,
  Pencil,
  ScrollText,
  X,
  HelpCircle,
  Copy,
  ChevronDown,
} from 'lucide-react';

// ============ 类型 ============
interface Trigger {
  type: string;
  config?: Record<string, unknown>;
}
interface Condition {
  type?: string;
  field: string;
  operator: string;
  value: string;
  negate?: boolean;
}
interface Action {
  type: string;
  config?: Record<string, unknown>;
}
interface Rule {
  id: string;
  name: string;
  description?: string;
  trigger: Trigger;
  conditions: Condition[];
  actions: Action[];
  priority?: number;
  enabled: boolean;
  bot_id?: string | null;
  chat_id?: number | null;
  created_at?: string;
}
interface Bot {
  id: string;
  name?: string;
  username?: string;
}

// ============ 配置选项 ============
const TRIGGERS = [
  { value: 'message', label: '消息触发', desc: '当群内有人发送消息时触发，可配合「条件」过滤特定内容。' },
  { value: 'member_join', label: '成员加入', desc: '当有新成员加入群组时触发，常用于自动欢迎或黑名单拦截。' },
  { value: 'member_leave', label: '成员离开', desc: '当有成员离开群组时触发。' },
  { value: 'scheduled', label: '定时触发', desc: '按固定间隔或每天指定时间触发，常用于定时播报/早报/提醒。需选择目标群组。' },
];

const FIELDS = [
  { value: 'text', label: '消息文本' },
  { value: 'caption', label: '媒体说明(caption)' },
  { value: 'username', label: '用户名(@username)' },
  { value: 'user_id', label: '用户 ID' },
  { value: 'first_name', label: '名字' },
  { value: 'last_name', label: '姓氏' },
  { value: 'message_type', label: '消息类型(文本/图片/视频…)' },
];

const OPERATORS = [
  { value: 'contains', label: '包含', needsValue: true },
  { value: 'equals', label: '等于', needsValue: true },
  { value: 'regex', label: '正则匹配', needsValue: true },
  { value: 'starts_with', label: '开头为', needsValue: true },
  { value: 'ends_with', label: '结尾为', needsValue: true },
  { value: 'is_empty', label: '为空', needsValue: false },
  { value: 'is_not_empty', label: '不为空', needsValue: false },
];

const ACTIONS: { value: string; label: string; desc: string }[] = [
  { value: 'delete_message', label: '删除消息', desc: '删除触发该规则的消息。' },
  { value: 'reply', label: '回复消息', desc: '向触发者回复一段文字。' },
  { value: 'send_to_chat', label: '发送消息到群', desc: '在当前群组发送一条消息（如欢迎语）。' },
  { value: 'mute', label: '禁言', desc: '对触发者禁言一段时间（秒）。' },
  { value: 'warn', label: '警告', desc: '记录一次警告（可关联警告系统）。' },
  { value: 'kick', label: '踢出', desc: '将触发者移出群组（可重新加入）。' },
  { value: 'ban', label: '封禁', desc: '永久封禁触发者。' },
  { value: 'forward', label: '转发到其它群', desc: '将命中的消息转发到指定群组（填目标群 ID 或 @username）。' },
  { value: 'webhook', label: '调用 Webhook', desc: '向外部 URL 发送 JSON 事件（可带 HMAC 签名），用于打通企业系统/CRM。' },
];

const ACTION_CONFIG: Record<string, { key: string; label: string; type: 'text' | 'number'; placeholder?: string; default?: string | number }[]> = {
  reply: [{ key: 'text', label: '回复内容', type: 'text', placeholder: '例如：请勿在群内发送广告' }],
  send_to_chat: [{ key: 'text', label: '发送内容', type: 'text', placeholder: '例如：欢迎新成员加入本群 🎉' }],
  mute: [{ key: 'duration', label: '禁言时长(秒)', type: 'number', default: 3600 }],
  warn: [{ key: 'reason', label: '警告原因', type: 'text', default: '违反群规' }],
  forward: [{ key: 'target_chat', label: '目标群 ID 或 @username', type: 'text', placeholder: '如 -100123456 或 @mygroup' }],
  webhook: [
    { key: 'url', label: 'Webhook URL', type: 'text', placeholder: 'https://example.com/hook' },
    { key: 'method', label: '请求方法', type: 'text', default: 'POST' },
    { key: 'sign_secret', label: '签名密钥（可选）', type: 'text', placeholder: '用于 HMAC-SHA256 签名' },
    { key: 'body_template', label: '自定义 Body（JSON，可选）', type: 'text', placeholder: '{"key":"value"}' },
  ],
};

const TEMPLATES: { name: string; desc: string; rule: Omit<Rule, 'id' | 'enabled' | 'created_at'> & { priority: number } }[] = [
  {
    name: '广告链接自动删除',
    desc: '消息中包含链接(http)时，自动删除该消息。',
    rule: {
      name: '广告链接自动删除',
      description: '消息包含链接时自动删除',
      trigger: { type: 'message', config: {} },
      conditions: [{ field: 'text', operator: 'contains', value: 'http', negate: false }],
      actions: [{ type: 'delete_message', config: {} }],
      priority: 10,
    },
  },
  {
    name: '新成员自动欢迎',
    desc: '有人加入群组时，自动发送欢迎语。',
    rule: {
      name: '新成员自动欢迎',
      description: '新成员加入时自动发送欢迎语',
      trigger: { type: 'member_join', config: {} },
      conditions: [],
      actions: [{ type: 'send_to_chat', config: { text: '欢迎新成员加入本群 🎉 请先阅读群规 /rules' } }],
      priority: 0,
    },
  },
  {
    name: '关键词违规封禁',
    desc: '消息包含违规词时，封禁并自动记录警告。',
    rule: {
      name: '关键词违规封禁',
      description: '消息包含违规词时封禁并警告',
      trigger: { type: 'message', config: {} },
      conditions: [{ field: 'text', operator: 'contains', value: '违规词', negate: false }],
      actions: [
        { type: 'ban', config: {} },
        { type: 'warn', config: { reason: '发布违规内容' } },
      ],
      priority: 20,
    },
  },
  {
    name: '含链接消息提醒',
    desc: '消息包含链接时，回复一条提醒（不删除）。',
    rule: {
      name: '含链接消息提醒',
      description: '消息含链接时回复提醒',
      trigger: { type: 'message', config: {} },
      conditions: [{ field: 'text', operator: 'contains', value: 'http', negate: false }],
      actions: [{ type: 'reply', config: { text: '请勿在群内随意发送外部链接，谢谢配合。' } }],
      priority: 5,
    },
  },
];

// ============ 工具函数 ============
const fieldLabel = (v: string) => FIELDS.find((f) => f.value === v)?.label || v;
const opLabel = (v: string) => OPERATORS.find((o) => o.value === v)?.label || v;
const actionLabel = (v: string) => ACTIONS.find((a) => a.value === v)?.label || v;
const triggerLabel = (v: string) => TRIGGERS.find((t) => t.value === v)?.label || v;

const describeCondition = (c: Condition) => {
  const op = OPERATORS.find((o) => o.value === c.operator);
  let s = `${fieldLabel(c.field)} ${opLabel(c.operator)}${op?.needsValue && c.value ? ` “${c.value}”` : ''}`;
  return c.negate ? `（取反）${s}` : s;
};

const describeAction = (a: Action) => {
  let s = actionLabel(a.type);
  if (a.config?.text) s += `：“${String(a.config.text)}”`;
  if (a.config?.reason) s += `（${String(a.config.reason)}）`;
  if (a.config?.duration) s += `（${String(a.config.duration)}秒）`;
  if (a.config?.target_chat) s += ` → ${String(a.config.target_chat)}`;
  if (a.config?.url) s += ` → ${String(a.config.url)}`;
  return s;
};

export default function AutomationPage() {
  const [rules, setRules] = useState<Rule[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [bots, setBots] = useState<Bot[]>([]);

  // Modal 状态
  const [showModal, setShowModal] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  // 表单状态
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [scopeBot, setScopeBot] = useState('');
  const [triggerType, setTriggerType] = useState('message');
  const [conditions, setConditions] = useState<Condition[]>([
    { field: 'text', operator: 'contains', value: '', negate: false },
  ]);
  const [actions, setActions] = useState<Action[]>([{ type: 'delete_message', config: {} }]);
  const [priority, setPriority] = useState(0);

  // 定时触发相关
  const [targetChat, setTargetChat] = useState('');
  const [scheduleMode, setScheduleMode] = useState<'interval' | 'daily'>('interval');
  const [scheduleInterval, setScheduleInterval] = useState('1h');
  const [scheduleAt, setScheduleAt] = useState('09:00');
  const [scheduleTz, setScheduleTz] = useState('Asia/Shanghai');
  const [chats, setChats] = useState<{ id: number; title: string }[]>([]);

  // 其它弹层
  const [showHelp, setShowHelp] = useState(false);
  const [showLogs, setShowLogs] = useState(false);
  const [logRule, setLogRule] = useState<Rule | null>(null);
  const [logs, setLogs] = useState<unknown[]>([]);
  const [logsLoading, setLogsLoading] = useState(false);

  useEffect(() => {
    fetchRules();
    listBots()
      .then((b) => setBots(Array.isArray(b) ? b : []))
      .catch(() => setBots([]));
  }, []);

  // 定时触发需选择目标群组：当已选机器人且触发器为 scheduled 时拉取群组列表
  useEffect(() => {
    if (triggerType !== 'scheduled' || !scopeBot) {
      setChats([]);
      return;
    }
    api
      .get(`/bots/${scopeBot}/chats`)
      .then((res) => setChats(Array.isArray(res.data) ? res.data : []))
      .catch(() => setChats([]));
  }, [triggerType, scopeBot]);

  const fetchRules = async () => {
    setLoading(true);
    try {
      const res = await api.get('/rules');
      setRules(Array.isArray(res.data) ? res.data : []);
    } catch (e) {
      setLoadError('⚠️ 加载规则失败：' + (e instanceof Error ? e.message : '请检查网络或后端服务'));
      setRules([]);
    } finally {
      setLoading(false);
    }
  };

  // ============ 条件/动作 编辑辅助 ============
  const updateCondition = (idx: number, patch: Partial<Condition>) => {
    setConditions((prev) => prev.map((c, i) => (i === idx ? { ...c, ...patch } : c)));
  };
  const addCondition = () =>
    setConditions((prev) => [...prev, { field: 'text', operator: 'contains', value: '', negate: false }]);
  const removeCondition = (idx: number) => setConditions((prev) => prev.filter((_, i) => i !== idx));

  const updateAction = (idx: number, patch: Partial<Action>) => {
    setActions((prev) => prev.map((a, i) => (i === idx ? { ...a, ...patch } : a)));
  };
  const addAction = () => setActions((prev) => [...prev, { type: 'delete_message', config: {} }]);
  const removeAction = (idx: number) => setActions((prev) => prev.filter((_, i) => i !== idx));

  const resetForm = () => {
    setName('');
    setDescription('');
    setScopeBot('');
    setTriggerType('message');
    setConditions([{ field: 'text', operator: 'contains', value: '', negate: false }]);
    setActions([{ type: 'delete_message', config: {} }]);
    setPriority(0);
    setTargetChat('');
    setScheduleMode('interval');
    setScheduleInterval('1h');
    setScheduleAt('09:00');
    setScheduleTz('Asia/Shanghai');
    setEditingId(null);
    setError('');
  };

  const openCreate = () => {
    resetForm();
    setShowModal(true);
  };

  const openEdit = (rule: Rule) => {
    setEditingId(rule.id);
    setName(rule.name);
    setDescription(rule.description || '');
    setScopeBot(rule.bot_id || '');
    setTriggerType(rule.trigger?.type || 'message');
    setConditions(
      Array.isArray(rule.conditions) && rule.conditions.length
        ? rule.conditions.map((c) => ({ ...c }))
        : [{ field: 'text', operator: 'contains', value: '', negate: false }],
    );
    setActions(
      Array.isArray(rule.actions) && rule.actions.length
        ? rule.actions.map((a) => ({ ...a }))
        : [{ type: 'delete_message', config: {} }],
    );
    setPriority(rule.priority || 0);
    const trig = rule.trigger || ({} as Trigger);
    const tCfg = (trig.config || {}) as Record<string, unknown>;
    setTargetChat(rule.chat_id != null ? String(rule.chat_id) : '');
    setScheduleMode((tCfg.mode as 'interval' | 'daily') || 'interval');
    setScheduleInterval((tCfg.interval as string) || '1h');
    setScheduleAt((tCfg.at as string) || '09:00');
    setScheduleTz((tCfg.tz as string) || 'Asia/Shanghai');
    setError('');
    setShowModal(true);
  };

  const applyTemplate = (t: (typeof TEMPLATES)[number]) => {
    const r = t.rule;
    setEditingId(null);
    setName(r.name);
    setDescription(r.description || '');
    setScopeBot('');
    setTriggerType(r.trigger.type);
    setConditions(r.conditions.map((c) => ({ ...c })));
    setActions(r.actions.map((a) => ({ ...a, config: { ...(a.config || {}) } })));
    setPriority(r.priority || 0);
    setError('');
    setShowHelp(false);
    setShowModal(true);
  };

  // ============ 保存（创建 / 更新） ============
  const buildPayload = () => {
    const condPayload = conditions
      .filter((c) => c.field && c.operator)
      .map((c) => {
        const op = OPERATORS.find((o) => o.value === c.operator);
        return {
          type: c.operator === 'regex' ? 'regex' : 'keyword',
          field: c.field,
          operator: c.operator,
          value: op?.needsValue ? c.value : '',
          negate: !!c.negate,
        };
      });
    const actionPayload = actions
      .filter((a) => a.type)
      .map((a) => ({ type: a.type, config: a.config || {} }));

    // 定时触发：构建调度配置，条件对定时规则无意义（无来源消息），传空
    const triggerConfig: Record<string, unknown> =
      triggerType === 'scheduled'
        ? scheduleMode === 'interval'
          ? { mode: 'interval', interval: scheduleInterval }
          : { mode: 'daily', at: scheduleAt, tz: scheduleTz }
        : {};

    const payload: Record<string, unknown> = {
      name: name.trim(),
      description: description.trim(),
      trigger: { type: triggerType, config: triggerConfig },
      conditions: triggerType === 'scheduled' ? [] : condPayload,
      actions: actionPayload,
      priority: Number(priority) || 0,
    };
    if (scopeBot) payload.bot_id = scopeBot;
    if (triggerType === 'scheduled' && targetChat.trim()) {
      const id = Number(targetChat.trim());
      if (!Number.isNaN(id)) payload.chat_id = id;
    }
    return payload;
  };

  const handleSave = async () => {
    setError('');
    if (!name.trim()) {
      setError('请输入规则名称');
      return;
    }
    const payload = buildPayload();
    setSaving(true);
    try {
      if (editingId) {
        await api.put(`/rules/${editingId}`, payload);
      } else {
        await api.post('/rules', payload);
      }
      setShowModal(false);
      resetForm();
      await fetchRules();
    } catch (e: unknown) {
      const msg = e instanceof Error ? e.message : '请稍后重试';
      setError('⚠️ 保存失败：' + msg);
    } finally {
      setSaving(false);
    }
  };

  const handleToggle = async (id: string, currentEnabled: boolean) => {
    const newEnabled = !currentEnabled;
    setRules((prev) => prev.map((r) => (r.id === id ? { ...r, enabled: newEnabled } : r)));
    try {
      await api.post(`/rules/${id}/toggle`, { enabled: newEnabled });
    } catch {
      /* optimistic，失败保留本地状态 */
    }
  };

  const handleDelete = async (id: string) => {
    if (!confirm('确定删除这条规则吗？此操作不可恢复。')) return;
    setRules((prev) => prev.filter((r) => r.id !== id));
    try {
      await api.delete(`/rules/${id}`);
    } catch {
      /* optimistic */
    }
  };

  // ============ 日志 ============
  const openLogs = async (rule: Rule) => {
    setLogRule(rule);
    setShowLogs(true);
    setLogsLoading(true);
    setLogs([]);
    try {
      const res = await api.get(`/rules/${rule.id}/logs`);
      setLogs(Array.isArray(res.data) ? res.data : []);
    } catch {
      setLogs([]);
    } finally {
      setLogsLoading(false);
    }
  };

  const triggerDesc = TRIGGERS.find((t) => t.value === triggerType)?.desc || '';

  return (
    <AppShell
      title="自动化规则"
      subtitle="触发器(Trigger) → 条件(Condition) → 动作(Action) 可视化编排"
    >
      {loadError && !loading && (
        <div className="mb-4 p-3 rounded-lg bg-danger/10 text-danger text-sm">{loadError}</div>
      )}

      {/* 顶部操作栏 */}
      <div className="flex items-center justify-between mb-4 flex-wrap gap-2">
        <div className="flex items-center gap-2">
          <button
            onClick={() => setShowHelp(true)}
            className="px-3 py-1.5 rounded-lg text-xs font-semibold bg-tertiary text-text-secondary hover:text-text-primary flex items-center gap-1.5"
          >
            <HelpCircle className="w-3.5 h-3.5" />
            配置说明
          </button>
        </div>
        <button
          onClick={openCreate}
          className="px-3 py-1.5 rounded-lg text-xs font-semibold text-white bg-accent hover:bg-accent-hover flex items-center gap-1.5"
        >
          <Plus className="w-3.5 h-3.5" />
          创建规则
        </button>
      </div>

      {loading ? (
        <div className="text-sm text-text-muted">加载中...</div>
      ) : rules.length === 0 ? (
        <div className="bg-card border border-border rounded-card shadow-sm p-12 flex flex-col items-center justify-center">
          <div className="w-14 h-14 rounded-xl flex items-center justify-center bg-tertiary mb-4">
            <Zap className="w-7 h-7 text-text-muted" />
          </div>
          <h3 className="text-sm font-semibold mb-1">还没有自动化规则</h3>
          <p className="text-xs text-text-muted mb-4 text-center max-w-xs">
            创建自动化规则，让机器人根据触发条件自动执行操作（如自动删广告、欢迎新成员）。
          </p>
          <button
            onClick={openCreate}
            className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover flex items-center gap-2"
          >
            <Plus className="w-4 h-4" />
            创建第一条规则
          </button>
        </div>
      ) : (
        <div className="space-y-3">
          <div className="text-sm text-text-secondary">
            共 <span className="font-semibold text-text-primary">{rules.length}</span> 条规则
            <span className="mx-2">·</span>
            <span className="text-success">{rules.filter((r) => r.enabled).length} 条启用中</span>
          </div>

          {rules.map((rule) => (
            <div
              key={rule.id}
              className={cn(
                'bg-card border rounded-card shadow-sm p-4 transition-all',
                rule.enabled ? 'border-success/40' : 'border-border',
              )}
            >
              <div className="flex items-start justify-between gap-3">
                <div className="flex items-start gap-3 flex-1 min-w-0">
                  <div
                    className={cn(
                      'w-9 h-9 rounded-lg flex items-center justify-center flex-shrink-0',
                      rule.enabled ? 'bg-success/10' : 'bg-tertiary',
                    )}
                  >
                    <Zap className={cn('w-4.5 h-4.5', rule.enabled ? 'text-success' : 'text-text-muted')} />
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="text-sm font-semibold">{rule.name}</span>
                      <span className="text-[10px] px-1.5 py-0.5 rounded bg-accent/10 text-accent font-medium">
                        {triggerLabel(rule.trigger?.type)}
                      </span>
                      {rule.priority ? (
                        <span className="text-[10px] px-1.5 py-0.5 rounded bg-tertiary text-text-muted">
                          优先级 {rule.priority}
                        </span>
                      ) : null}
                      {rule.bot_id ? (
                        <span className="text-[10px] px-1.5 py-0.5 rounded bg-tertiary text-text-muted">
                          指定机器人
                        </span>
                      ) : null}
                    </div>
                    {rule.description ? (
                      <p className="text-xs text-text-muted mt-0.5">{rule.description}</p>
                    ) : null}

                    <div className="mt-2 grid grid-cols-1 md:grid-cols-2 gap-2">
                      <div className="bg-tertiary rounded-lg p-2.5">
                        <div className="text-[10px] font-semibold text-text-muted mb-1 uppercase tracking-wide">
                          条件 (全部满足)
                        </div>
                        {rule.conditions && rule.conditions.length ? (
                          <ul className="text-[11px] text-text-secondary space-y-0.5">
                            {rule.conditions.map((c, i) => (
                              <li key={i}>· {describeCondition(c)}</li>
                            ))}
                          </ul>
                        ) : (
                          <div className="text-[11px] text-text-muted">无条件（触发即执行）</div>
                        )}
                      </div>
                      <div className="bg-tertiary rounded-lg p-2.5">
                        <div className="text-[10px] font-semibold text-text-muted mb-1 uppercase tracking-wide">
                          动作 (依次执行)
                        </div>
                        <ul className="text-[11px] text-text-secondary space-y-0.5">
                          {rule.actions.map((a, i) => (
                            <li key={i}>· {describeAction(a)}</li>
                          ))}
                        </ul>
                      </div>
                    </div>
                  </div>
                </div>

                <div className="flex items-center gap-2 flex-shrink-0">
                  <button
                    onClick={() => openLogs(rule)}
                    className="p-1.5 rounded-md hover:bg-tertiary transition-colors text-text-muted"
                    title="执行日志"
                  >
                    <ScrollText className="w-4 h-4" />
                  </button>
                  <button
                    onClick={() => openEdit(rule)}
                    className="p-1.5 rounded-md hover:bg-tertiary transition-colors text-text-muted"
                    title="编辑"
                  >
                    <Pencil className="w-4 h-4" />
                  </button>
                  <button
                    onClick={() => handleDelete(rule.id)}
                    className="p-1.5 rounded-md hover:bg-tertiary transition-colors text-text-secondary hover:text-danger"
                    title="删除"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                  <button
                    onClick={() => handleToggle(rule.id, rule.enabled)}
                    className={cn(
                      'relative w-10 h-[22px] rounded-[11px] transition-colors cursor-pointer ml-1',
                      rule.enabled ? 'bg-success' : 'bg-border-light',
                    )}
                    title={rule.enabled ? '暂停' : '启用'}
                  >
                    <span
                      className={cn(
                        'absolute top-[3px] w-4 h-4 rounded-full bg-white shadow-sm transition-all',
                        rule.enabled ? 'left-[21px]' : 'left-[3px]',
                      )}
                    />
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* ============ 创建/编辑 弹层 ============ */}
      {showModal && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4">
          <div className="bg-card border border-border rounded-card shadow-lg w-full max-w-2xl max-h-[92vh] overflow-y-auto">
            <div className="flex items-center justify-between p-5 border-b border-border sticky top-0 bg-card z-10">
              <div>
                <h3 className="text-lg font-bold">{editingId ? '编辑自动化规则' : '创建自动化规则'}</h3>
                <p className="text-xs text-text-muted mt-0.5">
                  触发器 → 条件（可多条，全部满足）→ 动作（依次执行）
                </p>
              </div>
              <button
                onClick={() => { setShowModal(false); resetForm(); }}
                className="p-1.5 rounded-md hover:bg-tertiary text-text-muted"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <div className="p-5 space-y-5">
              {error && <div className="p-3 rounded-lg bg-danger/10 text-danger text-sm">{error}</div>}

              {/* 基本信息 */}
              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                <div>
                  <label className="block text-sm font-medium mb-1.5">规则名称 *</label>
                  <input
                    type="text"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                    placeholder="例如：广告链接自动删除"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium mb-1.5">优先级</label>
                  <input
                    type="number"
                    value={priority}
                    onChange={(e) => setPriority(Number(e.target.value))}
                    className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                    placeholder="0"
                  />
                  <p className="text-[11px] text-text-muted mt-1">数值越大越优先执行。</p>
                </div>
              </div>

              <div>
                <label className="block text-sm font-medium mb-1.5">规则说明（可选）</label>
                <input
                  type="text"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                  placeholder="简要描述这条规则的作用"
                />
              </div>

              <div>
                <label className="block text-sm font-medium mb-1.5">适用范围</label>
                <select
                  value={scopeBot}
                  onChange={(e) => setScopeBot(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                >
                  <option value="">全部机器人（名下所有机器人/群生效）</option>
                  {bots.map((b) => (
                    <option key={b.id} value={b.id}>
                      {b.name || b.username || b.id}
                    </option>
                  ))}
                </select>
                <p className="text-[11px] text-text-muted mt-1">
                  不选择时，规则对您名下所有机器人/群生效；选择后仅对该机器人生效。
                </p>
              </div>

              {/* 触发器 */}
              <div className="border border-border rounded-lg p-4">
                <div className="text-xs font-semibold text-text-secondary mb-3 uppercase tracking-wide">
                  ① 触发器 (Trigger)
                </div>
                <label className="block text-sm font-medium mb-1.5">触发类型</label>
                <select
                  value={triggerType}
                  onChange={(e) => setTriggerType(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                >
                  {TRIGGERS.map((t) => (
                    <option key={t.value} value={t.value}>
                      {t.label}
                    </option>
                  ))}
                </select>
                <p className="text-[11px] text-text-muted mt-1.5">{triggerDesc}</p>

                {triggerType === 'scheduled' && (
                  <div className="mt-3 space-y-3 border-t border-border pt-3">
                    <div>
                      <label className="block text-xs font-medium mb-1">目标群组 *</label>
                      {scopeBot ? (
                        <select
                          value={targetChat}
                          onChange={(e) => setTargetChat(e.target.value)}
                          className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                        >
                          <option value="">选择目标群组</option>
                          {chats.map((c) => (
                            <option key={c.id} value={c.id}>
                              {c.title || String(c.id)}
                            </option>
                          ))}
                        </select>
                      ) : (
                        <p className="text-[11px] text-amber-600">
                          请先在上方「适用范围」选择机器人，才能选择目标群组。
                        </p>
                      )}
                    </div>
                    <div>
                      <label className="block text-xs font-medium mb-1">触发频率</label>
                      <select
                        value={scheduleMode}
                        onChange={(e) => setScheduleMode(e.target.value as 'interval' | 'daily')}
                        className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                      >
                        <option value="interval">按间隔（如每 30 分钟）</option>
                        <option value="daily">每天固定时间</option>
                      </select>
                    </div>
                    {scheduleMode === 'interval' ? (
                      <div>
                        <label className="block text-xs font-medium mb-1">间隔（如 30m / 1h / 1d）</label>
                        <input
                          value={scheduleInterval}
                          onChange={(e) => setScheduleInterval(e.target.value)}
                          className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                          placeholder="1h"
                        />
                      </div>
                    ) : (
                      <div className="grid grid-cols-2 gap-3">
                        <div>
                          <label className="block text-xs font-medium mb-1">时间（HH:MM）</label>
                          <input
                            type="time"
                            value={scheduleAt}
                            onChange={(e) => setScheduleAt(e.target.value)}
                            className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                          />
                        </div>
                        <div>
                          <label className="block text-xs font-medium mb-1">时区</label>
                          <input
                            value={scheduleTz}
                            onChange={(e) => setScheduleTz(e.target.value)}
                            className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                            placeholder="Asia/Shanghai"
                          />
                        </div>
                      </div>
                    )}
                    <p className="text-[11px] text-text-muted">定时触发无需配置「条件」，到点即按动作执行（建议动作：发送消息到群 / 调用 Webhook）。</p>
                  </div>
                )}
              </div>

              {/* 条件 */}
              {triggerType === 'scheduled' ? (
                <div className="border border-border rounded-lg p-4">
                  <div className="text-xs font-semibold text-text-secondary uppercase tracking-wide">
                    ② 条件 (Condition)
                  </div>
                  <p className="text-[11px] text-text-muted mt-2">
                    定时触发按固定时间执行，无需消息条件，本栏留空即可。
                  </p>
                </div>
              ) : (
                <div className="border border-border rounded-lg p-4">
                  <div className="flex items-center justify-between mb-3">
                    <div className="text-xs font-semibold text-text-secondary uppercase tracking-wide">
                      ② 条件 (Condition) · 全部满足
                    </div>
                    <button
                      onClick={addCondition}
                      className="text-[11px] px-2 py-1 rounded bg-tertiary text-accent hover:bg-accent/10 flex items-center gap-1"
                    >
                      <Plus className="w-3 h-3" /> 添加条件
                    </button>
                  </div>
                  {conditions.length === 0 ? (
                    <p className="text-[11px] text-text-muted">不添加条件：触发器发生即执行动作。</p>
                  ) : (
                    <div className="space-y-2">
                      {conditions.map((c, idx) => {
                        const op = OPERATORS.find((o) => o.value === c.operator);
                        return (
                          <div key={idx} className="flex items-center gap-2 flex-wrap">
                            <select
                              value={c.field}
                              onChange={(e) => updateCondition(idx, { field: e.target.value })}
                              className="px-2 py-1.5 rounded border border-border bg-tertiary text-xs focus:outline-none focus:border-accent"
                            >
                              {FIELDS.map((f) => (
                                <option key={f.value} value={f.value}>{f.label}</option>
                              ))}
                            </select>
                            <select
                              value={c.operator}
                              onChange={(e) =>
                                updateCondition(idx, {
                                  operator: e.target.value,
                                  value: OPERATORS.find((o) => o.value === e.target.value)?.needsValue ? c.value : '',
                                })
                              }
                              className="px-2 py-1.5 rounded border border-border bg-tertiary text-xs focus:outline-none focus:border-accent"
                            >
                              {OPERATORS.map((o) => (
                                <option key={o.value} value={o.value}>{o.label}</option>
                              ))}
                            </select>
                            {op?.needsValue ? (
                              <input
                                type="text"
                                value={c.value}
                                onChange={(e) => updateCondition(idx, { value: e.target.value })}
                                className="flex-1 min-w-[120px] px-2 py-1.5 rounded border border-border bg-tertiary text-xs focus:outline-none focus:border-accent"
                                placeholder="比较值"
                              />
                            ) : (
                              <span className="text-[11px] text-text-muted flex-1">无需取值</span>
                            )}
                            <label className="flex items-center gap-1 text-[11px] text-text-muted cursor-pointer">
                              <input
                                type="checkbox"
                                checked={!!c.negate}
                                onChange={(e) => updateCondition(idx, { negate: e.target.checked })}
                              />
                              取反
                            </label>
                            <button
                              onClick={() => removeCondition(idx)}
                              className="p-1 rounded hover:bg-danger/10 text-text-muted hover:text-danger"
                              title="删除条件"
                            >
                              <Trash2 className="w-3.5 h-3.5" />
                            </button>
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>
              )}

              {/* 动作 */}
              <div className="border border-border rounded-lg p-4">
                <div className="flex items-center justify-between mb-3">
                  <div className="text-xs font-semibold text-text-secondary uppercase tracking-wide">
                    ③ 动作 (Action) · 依次执行
                  </div>
                  <button
                    onClick={addAction}
                    className="text-[11px] px-2 py-1 rounded bg-tertiary text-accent hover:bg-accent/10 flex items-center gap-1"
                  >
                    <Plus className="w-3 h-3" /> 添加动作
                  </button>
                </div>
                <div className="space-y-3">
                  {actions.map((a, idx) => {
                    const schema = ACTION_CONFIG[a.type] || [];
                    return (
                      <div key={idx} className="bg-tertiary rounded-lg p-3">
                        <div className="flex items-center gap-2">
                          <select
                            value={a.type}
                            onChange={(e) => {
                              const t = e.target.value;
                              const def: Record<string, unknown> = {};
                              (ACTION_CONFIG[t] || []).forEach((f) => {
                                if (f.default !== undefined) def[f.key] = f.default;
                              });
                              updateAction(idx, { type: t, config: def });
                            }}
                            className="px-2 py-1.5 rounded border border-border bg-card text-xs focus:outline-none focus:border-accent flex-1"
                          >
                            {ACTIONS.map((ac) => (
                              <option key={ac.value} value={ac.value}>{ac.label}</option>
                            ))}
                          </select>
                          <button
                            onClick={() => removeAction(idx)}
                            className="p-1 rounded hover:bg-danger/10 text-text-muted hover:text-danger"
                            title="删除动作"
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                          </button>
                        </div>
                        <p className="text-[11px] text-text-muted mt-1">
                          {ACTIONS.find((ac) => ac.value === a.type)?.desc}
                        </p>
                        {schema.length > 0 && (
                          <div className="mt-2 space-y-2">
                            {schema.map((f) => (
                              <div key={f.key}>
                                <label className="block text-[11px] font-medium mb-1">{f.label}</label>
                                <input
                                  type={f.type}
                                  value={String(a.config?.[f.key] ?? (f.default ?? ''))}
                                  onChange={(e) =>
                                    updateAction(idx, {
                                      config: { ...(a.config || {}), [f.key]: e.target.value },
                                    })
                                  }
                                  className="w-full px-2 py-1.5 rounded border border-border bg-card text-xs focus:outline-none focus:border-accent"
                                  placeholder={f.placeholder}
                                />
                              </div>
                            ))}
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              </div>

              <div className="flex gap-3 pt-1">
                <button
                  onClick={handleSave}
                  disabled={saving || !name.trim()}
                  className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50"
                >
                  {saving ? '保存中...' : editingId ? '保存修改' : '创建规则'}
                </button>
                <button
                  onClick={() => { setShowModal(false); resetForm(); }}
                  className="px-4 py-2 rounded-lg text-sm font-medium bg-tertiary text-text-secondary"
                >
                  取消
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* ============ 配置说明 弹层 ============ */}
      {showHelp && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4">
          <div className="bg-card border border-border rounded-card shadow-lg w-full max-w-2xl max-h-[92vh] overflow-y-auto">
            <div className="flex items-center justify-between p-5 border-b border-border sticky top-0 bg-card z-10">
              <h3 className="text-lg font-bold flex items-center gap-2">
                <Info className="w-5 h-5 text-accent" /> 自动化规则配置说明
              </h3>
              <button onClick={() => setShowHelp(false)} className="p-1.5 rounded-md hover:bg-tertiary text-text-muted">
                <X className="w-5 h-5" />
              </button>
            </div>
            <div className="p-5 space-y-4 text-sm text-text-secondary">
              <p>
                一条自动化规则由 <b>触发器 → 条件 → 动作</b> 三部分组成：当触发器发生时，若<b>所有</b>条件都满足，则<b>依次</b>执行配置的动作。
              </p>

              <div>
                <div className="font-semibold text-text-primary mb-1">① 触发器 (Trigger)</div>
                <ul className="list-disc pl-5 space-y-1">
                  <li><b>消息触发</b>：群内有消息时触发，配合条件过滤内容（如含链接、含关键词）。</li>
                  <li><b>成员加入</b>：新成员入群时触发，常用于自动欢迎或黑名单用户名拦截。</li>
                  <li><b>成员离开</b>：成员退群时触发。</li>
                  <li><b>定时触发</b>：按固定间隔或每天指定时间触发，需选择目标群组；常用于定时播报、早报、提醒。定时触发无需配置条件。</li>
                </ul>
              </div>

              <div>
                <div className="font-semibold text-text-primary mb-1">② 条件 (Condition)</div>
                <p className="mb-1">检查消息的某个字段，使用运算符判断。可添加多条，需<b>全部满足</b>（AND）。</p>
                <p className="text-[11px] text-text-muted">字段：消息文本 / 媒体说明 / 用户名 / 用户ID / 名字 / 姓氏 / 消息类型。</p>
                <p className="text-[11px] text-text-muted">运算符：包含、等于、正则匹配、开头为、结尾为、为空、不为空。「取反」表示反向匹配。</p>
              </div>

              <div>
                <div className="font-semibold text-text-primary mb-1">③ 动作 (Action)</div>
                <ul className="list-disc pl-5 space-y-1">
                  <li><b>删除消息</b>：删除触发消息。</li>
                  <li><b>回复消息</b>：向触发者回复文字（需填回复内容）。</li>
                  <li><b>发送消息到群</b>：在当前群发一条消息（如欢迎语）。</li>
                  <li><b>禁言</b>：对触发者禁言一段时间（秒，默认 3600）。</li>
                  <li><b>警告</b>：记录一次警告（可填原因）。</li>
                  <li><b>踢出</b>：将触发者移出群组（可重新加入）。</li>
                  <li><b>封禁</b>：永久封禁触发者。</li>
                </ul>
                <p className="text-[11px] text-text-muted mt-1">注：「转发」「Webhook」为规划中能力，当前版本未启用。</p>
              </div>

              <div>
                <div className="font-semibold text-text-primary mb-1">其它说明</div>
                <ul className="list-disc pl-5 space-y-1">
                  <li><b>优先级</b>：数值越大越优先执行；同触发类型下先评估高优先级规则。</li>
                  <li><b>适用范围</b>：留空则对您名下所有机器人/群生效；指定机器人后仅对该机器人生效。</li>
                  <li>所有动作按列表顺序依次执行；可在规则卡片点「执行日志」查看命中与执行情况。</li>
                </ul>
              </div>

              <div>
                <div className="font-semibold text-text-primary mb-2">快速模板</div>
                <div className="space-y-2">
                  {TEMPLATES.map((t) => (
                    <div key={t.name} className="flex items-center justify-between bg-tertiary rounded-lg px-3 py-2">
                      <div className="min-w-0">
                        <div className="text-xs font-semibold text-text-primary">{t.name}</div>
                        <div className="text-[11px] text-text-muted truncate">{t.desc}</div>
                      </div>
                      <button
                        onClick={() => applyTemplate(t)}
                        className="ml-3 flex-shrink-0 px-2.5 py-1.5 rounded text-[11px] font-semibold bg-accent text-white hover:bg-accent-hover flex items-center gap-1"
                      >
                        <Copy className="w-3 h-3" /> 使用
                      </button>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* ============ 执行日志 弹层 ============ */}
      {showLogs && logRule && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4">
          <div className="bg-card border border-border rounded-card shadow-lg w-full max-w-lg max-h-[90vh] overflow-y-auto">
            <div className="flex items-center justify-between p-5 border-b border-border sticky top-0 bg-card z-10">
              <h3 className="text-base font-bold flex items-center gap-2">
                <ScrollText className="w-4 h-4 text-accent" /> 执行日志 · {logRule.name}
              </h3>
              <button onClick={() => setShowLogs(false)} className="p-1.5 rounded-md hover:bg-tertiary text-text-muted">
                <X className="w-5 h-5" />
              </button>
            </div>
            <div className="p-4">
              {logsLoading ? (
                <div className="text-sm text-text-muted">加载中...</div>
              ) : logs.length === 0 ? (
                <div className="text-sm text-text-muted text-center py-8">暂无执行记录</div>
              ) : (
                <div className="space-y-2">
                  {logs.map((raw, i) => {
                    const l = raw as Record<string, unknown>;
                    return (
                      <div key={i} className="bg-tertiary rounded-lg p-3 text-xs">
                        <div className="flex items-center justify-between mb-1">
                          <span className="font-semibold">
                            {l.matched ? '✅ 命中' : '⚪ 未命中'}
                          </span>
                          <span className="text-text-muted">{String(l.created_at || '')}</span>
                        </div>
                        <div className="text-text-secondary">
                          触发：{String(l.trigger_type)} · 用户：{String(l.username || l.user_id || '-')}
                        </div>
                        {l.action_taken ? (
                          <div className="text-text-secondary">动作：{String(l.action_taken)}</div>
                        ) : null}
                        {l.detail ? (
                          <div className="text-text-muted mt-0.5 break-all">{String(l.detail)}</div>
                        ) : null}
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </AppShell>
  );
}
