'use client';

import { useEffect, useState } from 'react';
import AppShell from '@/components/layout/AppShell';
import api from '@/lib/api';
import { cn } from '@/lib/utils';
import { Zap, Plus, Trash2, Play, Pause } from 'lucide-react';

interface Rule {
  id: string;
  name: string;
  trigger: string;
  conditions: Record<string, unknown> | string;
  actions: Record<string, unknown> | string;
  enabled: boolean;
  created_at?: string;
}

const triggerOptions = [
  { label: '消息触发', value: 'message' },
  { label: '成员加入', value: 'member_join' },
  { label: '成员离开', value: 'member_leave' },
];

const triggerLabel: Record<string, string> = {
  message: '消息触发',
  member_join: '成员加入',
  member_leave: '成员离开',
};

const mockRules: Rule[] = [
  {
    id: '1',
    name: '广告链接自动删除',
    trigger: 'message',
    conditions: { type: 'contains_url', ignore_admin: true },
    actions: { delete_message: true, warn_user: true, warning_text: '请勿发送广告链接' },
    enabled: true,
    created_at: '2026-07-01',
  },
  {
    id: '2',
    name: '新成员欢迎消息',
    trigger: 'member_join',
    conditions: { chat_type: 'group' },
    actions: { send_message: '欢迎加入 {group}！请阅读群规。' },
    enabled: true,
    created_at: '2026-07-10',
  },
];

export default function AutomationPage() {
  const [rules, setRules] = useState<Rule[]>([]);
  const [loading, setLoading] = useState(true);
  const [showModal, setShowModal] = useState(false);
  const [error, setError] = useState('');

  // Form state
  const [name, setName] = useState('');
  const [trigger, setTrigger] = useState('message');
  const [conditions, setConditions] = useState('');
  const [actions, setActions] = useState('');
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    fetchRules();
  }, []);

  const fetchRules = async () => {
    setLoading(true);
    try {
      const res = await api.get('/rules');
      setRules(Array.isArray(res.data) ? res.data : []);
    } catch {
      setRules(mockRules);
    } finally {
      setLoading(false);
    }
  };

  const handleCreate = async () => {
    setError('');
    if (!name.trim()) {
      setError('请输入规则名称');
      return;
    }

    let parsedConditions: unknown;
    let parsedActions: unknown;
    try {
      parsedConditions = conditions.trim() ? JSON.parse(conditions) : {};
    } catch {
      setError('Conditions JSON 格式错误');
      return;
    }
    try {
      parsedActions = actions.trim() ? JSON.parse(actions) : {};
    } catch {
      setError('Actions JSON 格式错误');
      return;
    }

    setCreating(true);
    try {
      const res = await api.post('/rules', {
        name,
        trigger,
        conditions: parsedConditions,
        actions: parsedActions,
      });
      const newRule: Rule = res.data || {
        id: Date.now().toString(),
        name,
        trigger,
        conditions: parsedConditions,
        actions: parsedActions,
        enabled: false,
      };
      setRules((prev) => [...prev, newRule]);
      setShowModal(false);
      resetForm();
    } catch {
      // Fallback: add locally
      const newRule: Rule = {
        id: Date.now().toString(),
        name,
        trigger,
        conditions: parsedConditions as Record<string, unknown>,
        actions: parsedActions as Record<string, unknown>,
        enabled: false,
        created_at: new Date().toISOString().split('T')[0],
      };
      setRules((prev) => [...prev, newRule]);
      setShowModal(false);
      resetForm();
    } finally {
      setCreating(false);
    }
  };

  const handleToggle = async (id: string, currentEnabled: boolean) => {
    const newEnabled = !currentEnabled;
    setRules((prev) => prev.map((r) => (r.id === id ? { ...r, enabled: newEnabled } : r)));
    try {
      await api.post(`/rules/${id}/toggle`);
    } catch {
      /* optimistic */
    }
  };

  const handleDelete = async (id: string) => {
    setRules((prev) => prev.filter((r) => r.id !== id));
    try {
      await api.delete(`/rules/${id}`);
    } catch {
      /* optimistic */
    }
  };

  const resetForm = () => {
    setName('');
    setTrigger('message');
    setConditions('');
    setActions('');
    setError('');
  };

  const formatJson = (val: Rule['conditions']) => {
    if (typeof val === 'string') {
      try {
        return JSON.stringify(JSON.parse(val), null, 2);
      } catch {
        return val;
      }
    }
    try {
      return JSON.stringify(val, null, 2);
    } catch {
      return String(val);
    }
  };

  return (
    <AppShell title="自动化规则" subtitle="Trigger → Condition → Action 可视化编排">
      {loading ? (
        <div className="text-sm text-text-muted">加载中...</div>
      ) : rules.length === 0 ? (
        <div className="bg-card border border-border rounded-card shadow-sm p-12 flex flex-col items-center justify-center">
          <div className="w-14 h-14 rounded-xl flex items-center justify-center bg-tertiary mb-4">
            <Zap className="w-7 h-7 text-text-muted" />
          </div>
          <h3 className="text-sm font-semibold mb-1">还没有自动化规则</h3>
          <p className="text-xs text-text-muted mb-4 text-center max-w-xs">
            创建自动化规则，让机器人根据触发条件自动执行操作
          </p>
          <button
            onClick={() => setShowModal(true)}
            className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover flex items-center gap-2"
          >
            <Plus className="w-4 h-4" />
            创建第一条规则
          </button>
        </div>
      ) : (
        <div className="space-y-3">
          <div className="flex items-center justify-between">
            <div className="text-sm text-text-secondary">
              共 <span className="font-semibold text-text-primary">{rules.length}</span> 条规则
              <span className="mx-2">·</span>
              <span className="text-success">{rules.filter((r) => r.enabled).length} 条启用中</span>
            </div>
            <button
              onClick={() => setShowModal(true)}
              className="px-3 py-1.5 rounded-lg text-xs font-semibold text-white bg-accent hover:bg-accent-hover flex items-center gap-1.5"
            >
              <Plus className="w-3.5 h-3.5" />
              创建规则
            </button>
          </div>

          {rules.map((rule) => (
            <div
              key={rule.id}
              className={cn(
                'bg-card border rounded-card shadow-sm p-4 transition-all',
                rule.enabled ? 'border-success/40' : 'border-border',
              )}
            >
              <div className="flex items-start justify-between">
                <div className="flex items-start gap-3 flex-1 min-w-0">
                  <div
                    className={cn(
                      'w-9 h-9 rounded-lg flex items-center justify-center flex-shrink-0',
                      rule.enabled ? 'bg-success/10' : 'bg-tertiary',
                    )}
                  >
                    <Zap
                      className={cn('w-4.5 h-4.5', rule.enabled ? 'text-success' : 'text-text-muted')}
                    />
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="text-sm font-semibold">{rule.name}</span>
                      <span className="text-[10px] px-1.5 py-0.5 rounded bg-accent/10 text-accent font-medium">
                        {triggerLabel[rule.trigger] || rule.trigger}
                      </span>
                    </div>
                    <div className="mt-2 grid grid-cols-2 gap-2">
                      <div className="bg-tertiary rounded-lg p-2.5">
                        <div className="text-[10px] font-semibold text-text-muted mb-1 uppercase tracking-wide">Conditions</div>
                        <pre className="text-[11px] text-text-secondary font-mono whitespace-pre-wrap break-all max-h-20 overflow-y-auto">
                          {formatJson(rule.conditions)}
                        </pre>
                      </div>
                      <div className="bg-tertiary rounded-lg p-2.5">
                        <div className="text-[10px] font-semibold text-text-muted mb-1 uppercase tracking-wide">Actions</div>
                        <pre className="text-[11px] text-text-secondary font-mono whitespace-pre-wrap break-all max-h-20 overflow-y-auto">
                          {formatJson(rule.actions)}
                        </pre>
                      </div>
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-2 flex-shrink-0 ml-3">
                  <button
                    onClick={() => handleToggle(rule.id, rule.enabled)}
                    className={cn(
                      'p-1.5 rounded-md transition-colors',
                      rule.enabled
                        ? 'hover:bg-tertiary text-success'
                        : 'hover:bg-tertiary text-text-muted',
                    )}
                    title={rule.enabled ? '暂停' : '启用'}
                  >
                    {rule.enabled ? <Pause className="w-4 h-4" /> : <Play className="w-4 h-4" />}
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

      {/* Create Rule Modal */}
      {showModal && (
        <div className="fixed inset-0 bg-black/30 flex items-center justify-center z-50">
          <div className="bg-card border border-border rounded-card shadow-lg p-6 w-full max-w-lg max-h-[90vh] overflow-y-auto">
            <h3 className="text-lg font-bold mb-1">创建自动化规则</h3>
            <p className="text-xs text-text-muted mb-4">配置触发器、条件和操作</p>
            {error && <div className="mb-4 p-3 rounded-lg bg-danger/10 text-danger text-sm">{error}</div>}
            <div className="space-y-4">
              <div>
                <label className="block text-sm font-medium mb-1.5">规则名称</label>
                <input
                  type="text"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                  placeholder="例如：广告链接自动删除"
                />
              </div>
              <div>
                <label className="block text-sm font-medium mb-1.5">触发器类型</label>
                <select
                  value={trigger}
                  onChange={(e) => setTrigger(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                >
                  {triggerOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="block text-sm font-medium mb-1.5">条件 (Conditions JSON)</label>
                <textarea
                  value={conditions}
                  onChange={(e) => setConditions(e.target.value)}
                  rows={4}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm font-mono focus:outline-none focus:border-accent resize-none"
                  placeholder={'例如：\n{"type": "contains_url", "ignore_admin": true}'}
                />
              </div>
              <div>
                <label className="block text-sm font-medium mb-1.5">操作 (Actions JSON)</label>
                <textarea
                  value={actions}
                  onChange={(e) => setActions(e.target.value)}
                  rows={4}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm font-mono focus:outline-none focus:border-accent resize-none"
                  placeholder={'例如：\n{"delete_message": true, "warn_user": true}'}
                />
              </div>
              <div className="flex gap-3">
                <button
                  onClick={handleCreate}
                  disabled={creating || !name.trim()}
                  className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50"
                >
                  {creating ? '创建中...' : '创建规则'}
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
    </AppShell>
  );
}
