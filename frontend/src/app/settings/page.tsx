'use client';

import { useEffect, useState } from 'react';
import AppShell from '@/components/layout/AppShell';
import api, { getUsage } from '@/lib/api';
import type { ProfileUsage } from '@/lib/types';
import { cn } from '@/lib/utils';
import { Key, CreditCard, Bell, Copy, Plus, Trash2, Check } from 'lucide-react';

interface ApiKey {
  id: string;
  name: string;
  key_prefix: string;
  created_at: string;
  last_used_at?: string;
  enabled?: boolean;
}

interface NotificationPref {
  label: string;
  description: string;
  enabled: boolean;
}

export default function SettingsPage() {
  const [keys, setKeys] = useState<ApiKey[]>([]);
  const [loading, setLoading] = useState(true);
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [showKeyModal, setShowKeyModal] = useState(false);
  const [newKeyName, setNewKeyName] = useState('');
  const [createdKey, setCreatedKey] = useState('');
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState('');
  const [loadError, setLoadError] = useState('');
  const [usage, setUsage] = useState<ProfileUsage | null>(null);

  const [notifications, setNotifications] = useState<NotificationPref[]>([
    { label: '拦截告警', description: '当消息被拦截时发送通知', enabled: true },
    { label: '成员变动', description: '新成员加入或成员离开时通知', enabled: false },
    { label: '机器人状态', description: '机器人离线或异常时通知', enabled: true },
    { label: '用量预警', description: 'API 调用量接近上限时通知', enabled: true },
    { label: '周报推送', description: '每周一发送群组数据摘要', enabled: false },
  ]);

  useEffect(() => {
    fetchKeys();
    getUsage().then(setUsage).catch(() => undefined);
  }, []);

  const fetchKeys = async () => {
    setLoading(true);
    try {
      const res = await api.get('/api-keys');
      setKeys(Array.isArray(res.data) ? res.data : []);
    } catch (e) {
      setLoadError('⚠️ 加载 API 密钥失败：' + (e instanceof Error ? e.message : '请检查网络或后端服务'));
      setKeys([]);
    } finally {
      setLoading(false);
    }
  };

  const handleCreateKey = async () => {
    setError('');
    if (!newKeyName.trim()) {
      setError('请输入密钥名称');
      return;
    }

    try {
      const res = await api.post('/api-keys', { name: newKeyName });
      const created = res.data;
      // Backend returns api_key (full key) only on creation; store key_prefix for list display
      setKeys((prev) => [...prev, {
        id: created.id || Date.now().toString(),
        name: created.name || newKeyName,
        key_prefix: created.key_prefix || '',
        created_at: new Date().toISOString().split('T')[0],
      }]);
      setCreatedKey(created.api_key || '');
      setShowCreateModal(false);
      setShowKeyModal(true);
      setNewKeyName('');
    } catch (e) {
      setError('⚠️ 创建密钥失败：' + (e instanceof Error ? e.message : '请稍后重试'));
    }
  };

  const handleDeleteKey = async (id: string) => {
    setKeys((prev) => prev.filter((k) => k.id !== id));
    try {
      await api.delete(`/api-keys/${id}`);
    } catch {
      /* optimistic */
    }
  };

  const handleCopyKey = async (key: string) => {
    try {
      await navigator.clipboard.writeText(key);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      /* ignore */
    }
  };

  const toggleNotification = (index: number) => {
    setNotifications((prev) =>
      prev.map((n, i) => (i === index ? { ...n, enabled: !n.enabled } : n)),
    );
  };

  const planLabels: Record<string, string> = { trial: '试用版', silver: '白银版', gold: '黄金版' };
  const displayMax = (max: string) => max === '-1' ? '无限制' : max;
  const usagePercent = (current: number, max: string) => {
    if (max === '-1') return 100;
    const parsed = Number(max);
    if (!parsed || parsed <= 0) return 0;
    return Math.min(100, (current / parsed) * 100);
  };

  return (
    <AppShell title="设置" subtitle="API 密钥 · 订阅管理 · 通知偏好">
      <div className="space-y-6">
        {/* Section 1: API Keys */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          {loadError && (
            <div className="mb-4 p-3 rounded-lg bg-danger/10 text-danger text-sm">{loadError}</div>
          )}
          <div className="flex items-center justify-between mb-4">
            <div className="flex items-center gap-2">
              <Key className="w-4 h-4 text-accent" />
              <h3 className="text-sm font-semibold">API 密钥管理</h3>
            </div>
            <button
              onClick={() => setShowCreateModal(true)}
              className="px-3 py-1.5 rounded-lg text-xs font-semibold text-white bg-accent hover:bg-accent-hover flex items-center gap-1.5"
            >
              <Plus className="w-3.5 h-3.5" />
              创建密钥
            </button>
          </div>

          {loading ? (
            <div className="text-sm text-text-muted py-4">加载中...</div>
          ) : keys.length === 0 ? (
            <div className="text-sm text-text-muted py-6 text-center">
              还没有 API 密钥，点击"创建密钥"生成一个
            </div>
          ) : (
            <div className="space-y-2">
              {keys.map((keyItem) => (
                <div
                  key={keyItem.id}
                  className="flex items-center justify-between p-3 rounded-lg bg-tertiary border border-border"
                >
                  <div className="flex items-center gap-3 min-w-0 flex-1">
                    <div className="w-8 h-8 rounded-lg flex items-center justify-center bg-accent/10 flex-shrink-0">
                      <Key className="w-4 h-4 text-accent" />
                    </div>
                    <div className="min-w-0">
                      <div className="text-sm font-medium">{keyItem.name}</div>
                      <div className="text-[11px] text-text-muted font-mono">
                        {keyItem.key_prefix}••••
                      </div>
                      <div className="text-[10px] text-text-muted mt-0.5">
                        创建于 {keyItem.created_at}
                        {keyItem.last_used_at && ` · 最后使用 ${keyItem.last_used_at}`}
                      </div>
                    </div>
                  </div>
                  <div className="flex items-center gap-2 flex-shrink-0">
                    <button
                      onClick={() => handleCopyKey(keyItem.key_prefix)}
                      className="p-1.5 rounded-md hover:bg-card transition-colors text-text-secondary hover:text-accent"
                      title="复制密钥前缀"
                    >
                      <Copy className="w-4 h-4" />
                    </button>
                    <button
                      onClick={() => handleDeleteKey(keyItem.id)}
                      className="p-1.5 rounded-md hover:bg-card transition-colors text-text-secondary hover:text-danger"
                      title="删除密钥"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Section 2: Subscription */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center gap-2 mb-4">
            <CreditCard className="w-4 h-4 text-accent" />
            <h3 className="text-sm font-semibold">订阅信息</h3>
          </div>

          <div className="grid grid-cols-3 gap-4">
            {/* Current plan card */}
            <div
              className="rounded-xl p-5 border"
              style={{
                background: 'linear-gradient(135deg, rgba(59,130,246,0.06), rgba(139,92,246,0.06))',
                borderColor: 'var(--border)',
              }}
            >
              <div className="text-xs text-text-muted mb-1">当前套餐</div>
              <div className="flex items-baseline gap-1 mb-2">
                <span className="text-2xl font-bold gradient-text">{planLabels[usage?.plan || 'trial']}</span>
                <span className="text-xs text-text-muted">¥{usage?.price_monthly || '0'}/月</span>
              </div>
              <p className="text-[11px] text-text-secondary mb-4">年付价格 ¥{usage?.price_yearly || '0'}</p>
              <button
                className="w-full py-2 rounded-lg text-xs font-semibold text-white"
                style={{ background: 'linear-gradient(135deg, #3B82F6, #8B5CF6)' }}
              >
                升级到 Business
              </button>
            </div>

            {/* Usage stats */}
            <div className="col-span-2 space-y-3">
              {[
                { label: '机器人数', current: usage?.current_bots || 0, max: usage?.max_bots || '0' },
                { label: '群组数', current: usage?.current_chats || 0, max: usage?.max_chats || '0' },
                { label: '消息总量', current: usage?.total_messages || 0, max: '-1' },
                { label: '本月 API 调用', current: usage?.month_api_calls || 0, max: '-1' },
              ].map((item) => (
                <div key={item.label}>
                  <div className="flex justify-between text-[11px] mb-1">
                    <span className="text-text-secondary">{item.label}</span>
                    <span className="font-mono">
                      {item.current} / {displayMax(item.max)}
                    </span>
                  </div>
                  <div className="h-1.5 rounded-full overflow-hidden bg-tertiary">
                    <div
                      className="h-full stat-bar rounded-full"
                      style={{ width: `${usagePercent(item.current, item.max)}%` }}
                    />
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>

        {/* Section 3: Notification Preferences */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center gap-2 mb-4">
            <Bell className="w-4 h-4 text-accent" />
            <h3 className="text-sm font-semibold">通知偏好</h3>
          </div>

          <div className="space-y-1">
            {notifications.map((pref, index) => (
              <div
                key={pref.label}
                className="flex items-center justify-between py-3 border-b border-border last:border-b-0"
              >
                <div>
                  <div className="text-sm font-medium">{pref.label}</div>
                  <div className="text-[11px] text-text-muted mt-0.5">{pref.description}</div>
                </div>
                <button
                  onClick={() => toggleNotification(index)}
                  className={cn(
                    'relative w-10 h-[22px] rounded-[11px] transition-colors cursor-pointer flex-shrink-0',
                    pref.enabled ? 'bg-success' : 'bg-border-light',
                  )}
                >
                  <span
                    className={cn(
                      'absolute top-[3px] w-4 h-4 rounded-full bg-white shadow-sm transition-all',
                      pref.enabled ? 'left-[21px]' : 'left-[3px]',
                    )}
                  />
                </button>
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* Create Key Modal */}
      {showCreateModal && (
        <div className="fixed inset-0 bg-black/30 flex items-center justify-center z-50">
          <div className="bg-card border border-border rounded-card shadow-lg p-6 w-full max-w-md">
            <h3 className="text-lg font-bold mb-4">创建 API 密钥</h3>
            {error && <div className="mb-4 p-3 rounded-lg bg-danger/10 text-danger text-sm">{error}</div>}
            <div className="space-y-4">
              <div>
                <label className="block text-sm font-medium mb-1.5">密钥名称</label>
                <input
                  type="text"
                  value={newKeyName}
                  onChange={(e) => setNewKeyName(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                  placeholder="例如：Production API Key"
                  onKeyDown={(e) => e.key === 'Enter' && handleCreateKey()}
                />
              </div>
              <div className="flex gap-3">
                <button
                  onClick={handleCreateKey}
                  disabled={!newKeyName.trim()}
                  className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50"
                >
                  创建
                </button>
                <button
                  onClick={() => { setShowCreateModal(false); setNewKeyName(''); setError(''); }}
                  className="px-4 py-2 rounded-lg text-sm font-medium bg-tertiary text-text-secondary"
                >
                  取消
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Show Created Key Modal */}
      {showKeyModal && (
        <div className="fixed inset-0 bg-black/30 flex items-center justify-center z-50">
          <div className="bg-card border border-border rounded-card shadow-lg p-6 w-full max-w-md">
            <div className="flex items-center gap-2 mb-2">
              <div className="w-8 h-8 rounded-lg flex items-center justify-center bg-success/10">
                <Check className="w-5 h-5 text-success" />
              </div>
              <h3 className="text-lg font-bold">密钥已创建</h3>
            </div>
            <p className="text-xs text-text-muted mb-4">
              请妥善保存以下密钥，关闭后将无法再次查看完整内容
            </p>
            <div className="bg-tertiary border border-border rounded-lg p-3 mb-4">
              <code className="text-sm font-mono break-all">{createdKey}</code>
            </div>
            <div className="flex gap-3">
              <button
                onClick={() => handleCopyKey(createdKey)}
                className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover flex items-center gap-2"
              >
                {copied ? <Check className="w-4 h-4" /> : <Copy className="w-4 h-4" />}
                {copied ? '已复制' : '复制密钥'}
              </button>
              <button
                onClick={() => { setShowKeyModal(false); setCreatedKey(''); setCopied(false); }}
                className="px-4 py-2 rounded-lg text-sm font-medium bg-tertiary text-text-secondary"
              >
                关闭
              </button>
            </div>
          </div>
        </div>
      )}
    </AppShell>
  );
}
