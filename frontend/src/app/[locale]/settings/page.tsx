'use client';

import { useEffect, useState } from 'react';
import AppShell from '@/components/layout/AppShell';
import api, { getUsage } from '@/lib/api';
import type { ProfileUsage } from '@/lib/types';
import { cn } from '@/lib/utils';
import { Key, CreditCard, Bell, Copy, Plus, Trash2, Check, Webhook, Send, BookOpen } from 'lucide-react';
import { useTranslations } from 'next-intl';

interface ApiKey {
  id: string;
  name: string;
  key_prefix: string;
  permissions?: string[];
  created_at: string;
  last_used_at?: string;
  enabled?: boolean;
}

interface EventSubscription {
  id: string;
  bot_id: string | null;
  name: string;
  url: string;
  has_secret: boolean;
  events: string[];
  enabled: boolean;
  fail_count: number;
  last_pushed_at?: string;
  last_error?: string;
  created_at: string;
}



interface NotificationPref {
  label: string;
  description: string;
  enabled: boolean;
}

export default function SettingsPage() {
  const tr = useTranslations('settingsPage');
  const PERMISSION_OPTIONS = [
    { value: 'read:bots', label: tr('perm.readBots') },
    { value: 'read:groups', label: tr('perm.readGroups') },
    { value: 'read:skills', label: tr('perm.readSkills') },
    { value: 'read:rules', label: tr('perm.readRules') },
    { value: 'write:rules', label: tr('perm.writeRules') },
    { value: 'write:messages', label: tr('perm.writeMessages') },
    { value: 'read:subscriptions', label: tr('perm.readSubs') },
    { value: 'write:subscriptions', label: tr('perm.writeSubs') },
  ];
  const EVENT_OPTIONS = [
    { value: 'member_join', label: tr('event.memberJoin') },
    { value: 'member_leave', label: tr('event.memberLeave') },
    { value: 'rule_matched', label: tr('event.ruleMatched') },
    { value: 'message', label: tr('event.message') },
  ];
  const [keys, setKeys] = useState<ApiKey[]>([]);
  const [loading, setLoading] = useState(true);
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [showKeyModal, setShowKeyModal] = useState(false);
  const [newKeyName, setNewKeyName] = useState('');
  const [newKeyPerms, setNewKeyPerms] = useState<string[]>(['read:bots', 'read:skills']);
  const [createdKey, setCreatedKey] = useState('');
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState('');
  const [loadError, setLoadError] = useState('');
  const [usage, setUsage] = useState<ProfileUsage | null>(null);

  // R7 事件订阅
  const [subs, setSubs] = useState<EventSubscription[]>([]);
  const [showSubModal, setShowSubModal] = useState(false);
  const [subName, setSubName] = useState('');
  const [subUrl, setSubUrl] = useState('');
  const [subSecret, setSubSecret] = useState('');
  const [subEvents, setSubEvents] = useState<string[]>(['member_join', 'member_leave', 'rule_matched']);
  const [subError, setSubError] = useState('');
  const [subMsg, setSubMsg] = useState('');

  const [notifications, setNotifications] = useState<NotificationPref[]>(() => [
    { label: tr('notif.blockAlert'), description: tr('notif.blockAlertDesc'), enabled: true },
    { label: tr('notif.memberChange'), description: tr('notif.memberChangeDesc'), enabled: false },
    { label: tr('notif.botStatus'), description: tr('notif.botStatusDesc'), enabled: true },
    { label: tr('notif.usageAlert'), description: tr('notif.usageAlertDesc'), enabled: true },
    { label: tr('notif.weeklyReport'), description: tr('notif.weeklyReportDesc'), enabled: false },
  ]);

  useEffect(() => {
    fetchKeys();
    fetchSubs();
    getUsage().then(setUsage).catch(() => undefined);
  }, []);

  const fetchSubs = async () => {
    try {
      const res = await api.get('/subscriptions');
      setSubs(Array.isArray(res.data) ? res.data : []);
    } catch {
      setSubs([]);
    }
  };

  const handleCreateSub = async () => {
    setSubError('');
    if (!subUrl.trim() || subEvents.length === 0) {
      setSubError(tr('sub.urlRequired'));
      return;
    }
    try {
      await api.post('/subscriptions', {
        name: subName || tr('sub.defaultName'),
        url: subUrl.trim(),
        secret: subSecret,
        events: subEvents,
      });
      setShowSubModal(false);
      setSubName(''); setSubUrl(''); setSubSecret('');
      setSubEvents(['member_join', 'member_leave', 'rule_matched']);
      fetchSubs();
    } catch (e) {
      const err = e as { response?: { data?: { error?: string } } };
      setSubError(err.response?.data?.error || tr('sub.createFailed'));
    }
  };

  const handleToggleSub = async (sub: EventSubscription) => {
    try {
      await api.put(`/subscriptions/${sub.id}`, { enabled: !sub.enabled });
      fetchSubs();
    } catch { /* ignore */ }
  };

  const handleDeleteSub = async (id: string) => {
    setSubs((prev) => prev.filter((s) => s.id !== id));
    try { await api.delete(`/subscriptions/${id}`); } catch { /* optimistic */ }
  };

  const handleTestSub = async (id: string) => {
    setSubMsg('');
    try {
      const res = await api.post(`/subscriptions/${id}/test`);
      setSubMsg(res.data?.message || tr('sub.testOk'));
      fetchSubs();
    } catch (e) {
      const err = e as { response?: { data?: { error?: string } } };
      setSubMsg(err.response?.data?.error || tr('sub.testFailed'));
      fetchSubs();
    }
    setTimeout(() => setSubMsg(''), 5000);
  };

  const togglePerm = (perm: string) => {
    setNewKeyPerms((prev) =>
      prev.includes(perm) ? prev.filter((p) => p !== perm) : [...prev, perm],
    );
  };

  const toggleSubEvent = (ev: string) => {
    setSubEvents((prev) =>
      prev.includes(ev) ? prev.filter((p) => p !== ev) : [...prev, ev],
    );
  };

  const fetchKeys = async () => {
    setLoading(true);
    try {
      const res = await api.get('/api-keys');
      setKeys(Array.isArray(res.data) ? res.data : []);
    } catch (e) {
      setLoadError(tr('keys.loadFailed') + (e instanceof Error ? e.message : tr('keys.loadFailedHint')));
      setKeys([]);
    } finally {
      setLoading(false);
    }
  };

  const handleCreateKey = async () => {
    setError('');
    if (!newKeyName.trim()) {
      setError(tr('keys.nameRequired'));
      return;
    }

    if (newKeyPerms.length === 0) {
      setError(tr('keys.permRequired'));
      return;
    }

    try {
      const res = await api.post('/api-keys', { name: newKeyName, permissions: newKeyPerms });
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
      setError(tr('keys.createFailed') + (e instanceof Error ? e.message : tr('keys.createFailedHint')));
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

  const planLabels: Record<string, string> = { free: tr('plan.free'), pro: tr('plan.pro'), enterprise: tr('plan.enterprise') };
  const displayMax = (max: string) => max === '-1' ? tr('plan.unlimited') : max;

  const usageItems = [
    { label: tr('usage.bots'), current: usage?.current_bots || 0, max: usage?.max_bots || '0' },
    { label: tr('usage.groups'), current: usage?.current_chats || 0, max: usage?.max_chats || '0' },
    { label: tr('usage.messages'), current: usage?.total_messages || 0, max: '-1' },
    { label: tr('usage.apiCalls'), current: usage?.month_api_calls || 0, max: '-1' },
  ];
  const usagePercent = (current: number, max: string) => {
    if (max === '-1') return 100;
    const parsed = Number(max);
    if (!parsed || parsed <= 0) return 0;
    return Math.min(100, (current / parsed) * 100);
  };

  return (
    <AppShell title={tr('title')} subtitle={tr('subtitle')}>
      <div className="space-y-6">
        {/* Section 1: API Keys */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          {loadError && (
            <div className="mb-4 p-3 rounded-lg bg-danger/10 text-danger text-sm">{loadError}</div>
          )}
          <div className="flex items-center justify-between mb-4">
            <div className="flex items-center gap-2">
              <Key className="w-4 h-4 text-accent" />
              <h3 className="text-sm font-semibold">{tr('keys.manageTitle')}</h3>
            </div>
            <button
              onClick={() => setShowCreateModal(true)}
              className="px-3 py-1.5 rounded-lg text-xs font-semibold text-white bg-accent hover:bg-accent-hover flex items-center gap-1.5"
            >
              <Plus className="w-3.5 h-3.5" />{tr('keys.createBtnShort')}</button>
          </div>

          {loading ? (
            <div className="text-sm text-text-muted py-4">{tr('keys.loading')}</div>
          ) : keys.length === 0 ? (
            <div className="text-sm text-text-muted py-6 text-center">
              {tr('keys.empty')}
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
                      {keyItem.permissions && keyItem.permissions.length > 0 && (
                        <div className="flex flex-wrap gap-1 mt-1">
                          {keyItem.permissions.map((p) => (
                            <span key={p} className="px-1.5 py-0.5 rounded text-[10px] bg-accent/10 text-accent font-mono">
                              {p}
                            </span>
                          ))}
                        </div>
                      )}
                      <div className="text-[10px] text-text-muted mt-0.5">
                        {tr('keys.createdAt', { date: keyItem.created_at })}
                        {keyItem.last_used_at && tr('keys.lastUsed', { date: keyItem.last_used_at })}
                      </div>
                    </div>
                  </div>
                  <div className="flex items-center gap-2 flex-shrink-0">
                    <button
                      onClick={() => handleCopyKey(keyItem.key_prefix)}
                      className="p-1.5 rounded-md hover:bg-card transition-colors text-text-secondary hover:text-accent"
                      title={tr('keys.copyPrefixTitle')}
                    >
                      <Copy className="w-4 h-4" />
                    </button>
                    <button
                      onClick={() => handleDeleteKey(keyItem.id)}
                      className="p-1.5 rounded-md hover:bg-card transition-colors text-text-secondary hover:text-danger"
                      title={tr('keys.delKeyTitle')}
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Section 1.5: Event Subscriptions（R7 开放 API） */}
        <div className="bg-card border border-border rounded-card shadow-sm p-5">
          <div className="flex items-center justify-between mb-1">
            <div className="flex items-center gap-2">
              <Webhook className="w-4 h-4 text-accent" />
              <h3 className="text-sm font-semibold">{tr('sub.title')}</h3>
            </div>
            <button
              onClick={() => setShowSubModal(true)}
              className="px-3 py-1.5 rounded-lg text-xs font-semibold text-white bg-accent hover:bg-accent-hover flex items-center gap-1.5"
            >
              <Plus className="w-3.5 h-3.5" />{tr('sub.newBtn')}</button>
          </div>
          <p className="text-[11px] text-text-muted mb-4">
            {tr('sub.desc1')} {tr('sub.desc2')}
            <a href="/docs/open-api.html" target="_blank" className="text-accent hover:underline ml-1 inline-flex items-center gap-0.5">
              <BookOpen className="w-3 h-3" /> {tr('sub.docLink')}
            </a>
          </p>

          {subMsg && (
            <div className="mb-3 p-2.5 rounded-lg bg-accent/10 text-accent text-xs">{subMsg}</div>
          )}

          {subs.length === 0 ? (
            <div className="text-sm text-text-muted py-5 text-center">
              {tr('sub.empty')}
            </div>
          ) : (
            <div className="space-y-2">
              {subs.map((sub) => (
                <div key={sub.id} className="flex items-center justify-between p-3 rounded-lg bg-tertiary border border-border">
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="text-sm font-medium">{sub.name || tr('sub.defaultName')}</span>
                      <span className={cn(
                        'px-1.5 py-0.5 rounded text-[10px] font-semibold',
                        sub.enabled ? 'bg-success/10 text-success' : 'bg-border-light text-text-muted',
                      )}>
                        {sub.enabled ? tr('sub.enabled') : tr('sub.disabled')}
                      </span>
                      {sub.has_secret && (
                        <span className="px-1.5 py-0.5 rounded text-[10px] bg-accent/10 text-accent">{tr('sub.signed')}</span>
                      )}
                    </div>
                    <div className="text-[11px] text-text-muted font-mono truncate mt-0.5">{sub.url}</div>
                    <div className="flex flex-wrap gap-1 mt-1">
                      {sub.events.map((ev) => (
                        <span key={ev} className="px-1.5 py-0.5 rounded text-[10px] bg-card border border-border text-text-secondary">
                          {EVENT_OPTIONS.find((o) => o.value === ev)?.label || ev}
                        </span>
                      ))}
                    </div>
                    {sub.last_error && (
                      <div className="text-[10px] text-danger mt-1">
                        {tr('sub.lastFail', { count: sub.fail_count, error: sub.last_error })}
                      </div>
                    )}
                  </div>
                  <div className="flex items-center gap-2 flex-shrink-0 ml-3">
                    <button
                      onClick={() => handleTestSub(sub.id)}
                      className="p-1.5 rounded-md hover:bg-card transition-colors text-text-secondary hover:text-accent"
                      title={tr('sub.testTitle')}
                    >
                      <Send className="w-4 h-4" />
                    </button>
                    <button
                      onClick={() => handleToggleSub(sub)}
                      className={cn(
                        'relative w-9 h-5 rounded-full transition-colors cursor-pointer',
                        sub.enabled ? 'bg-success' : 'bg-border-light',
                      )}
                      title={sub.enabled ? tr('sub.disableTitle') : tr('sub.enableTitle')}
                    >
                      <span className={cn(
                        'absolute top-[2px] w-4 h-4 rounded-full bg-white shadow-sm transition-all',
                        sub.enabled ? 'left-[18px]' : 'left-[2px]',
                      )} />
                    </button>
                    <button
                      onClick={() => handleDeleteSub(sub.id)}
                      className="p-1.5 rounded-md hover:bg-card transition-colors text-text-secondary hover:text-danger"
                      title={tr('sub.delTitle')}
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
            <h3 className="text-sm font-semibold">{tr('planInfo')}</h3>
          </div>

          <div className="grid grid-cols-1 gap-4 xl:grid-cols-3">
            {/* Current plan card */}
            <div
              className="rounded-xl p-5 border"
              style={{
                background: 'linear-gradient(135deg, rgba(59,130,246,0.06), rgba(139,92,246,0.06))',
                borderColor: 'var(--border)',
              }}
            >
              <div className="text-xs text-text-muted mb-1">{tr('plan.current')}</div>
              <div className="flex items-baseline gap-1 mb-2">
                <span className="text-2xl font-bold gradient-text">{planLabels[usage?.plan || 'free']}</span>
                <span className="text-xs text-text-muted">{tr('plan.priceMonthly', { price: usage?.price_monthly || '0' })}</span>
              </div>
              <p className="text-[11px] text-text-secondary mb-4">{tr('plan.yearly', { price: usage?.price_yearly || '0' })}</p>
              <button
                className="w-full py-2 rounded-lg text-xs font-semibold text-white"
                style={{ background: 'linear-gradient(135deg, #3B82F6, #8B5CF6)' }}
              >{tr('plan.upgrade')}</button>
            </div>

            {/* Usage stats */}
            <div className="space-y-3 xl:col-span-2">
              {usageItems.map((item) => (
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
            <h3 className="text-sm font-semibold">{tr('notif.title')}</h3>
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
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4">
          <div className="max-h-[calc(100dvh-2rem)] w-full max-w-md overflow-y-auto rounded-card border border-border bg-card p-6 shadow-lg">
            <h3 className="text-lg font-bold mb-4">{tr('keys.createTitle')}</h3>
            {error && <div className="mb-4 p-3 rounded-lg bg-danger/10 text-danger text-sm">{error}</div>}
            <div className="space-y-4">
              <div>
                <label className="block text-sm font-medium mb-1.5">{tr('keys.nameLabel')}</label>
                <input
                  type="text"
                  value={newKeyName}
                  onChange={(e) => setNewKeyName(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                  placeholder={tr('keys.namePlaceholder')}
                  onKeyDown={(e) => e.key === 'Enter' && handleCreateKey()}
                />
              </div>
              <div>
                <label className="block text-sm font-medium mb-1.5">{tr('keys.scopeLabel')}</label>
                <div className="grid grid-cols-2 gap-1.5">
                  {PERMISSION_OPTIONS.map((opt) => (
                    <label
                      key={opt.value}
                      className={cn(
                        'flex items-center gap-2 px-2.5 py-2 rounded-lg border cursor-pointer text-xs transition-colors',
                        newKeyPerms.includes(opt.value)
                          ? 'border-accent bg-accent/5 text-text'
                          : 'border-border bg-tertiary text-text-secondary hover:border-accent/40',
                      )}
                    >
                      <input
                        type="checkbox"
                        checked={newKeyPerms.includes(opt.value)}
                        onChange={() => togglePerm(opt.value)}
                        className="accent-[#2563EB]"
                      />
                      <span>
                        <span className="font-mono text-[10px] block text-text-muted">{opt.value}</span>
                        {opt.label}
                      </span>
                    </label>
                  ))}
                </div>
              </div>
              <div className="flex gap-3">
                <button
                  onClick={handleCreateKey}
                  disabled={!newKeyName.trim()}
                  className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50"
                >{tr('keys.createBtn')}</button>
                <button
                  onClick={() => { setShowCreateModal(false); setNewKeyName(''); setError(''); }}
                  className="px-4 py-2 rounded-lg text-sm font-medium bg-tertiary text-text-secondary"
                >
                  {tr('cancel')}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Create Subscription Modal */}
      {showSubModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4">
          <div className="bg-card border border-border rounded-card shadow-lg p-6 w-full max-w-md max-h-[85vh] overflow-y-auto">
            <h3 className="text-lg font-bold mb-4">{tr('sub.createTitle')}</h3>
            {subError && <div className="mb-4 p-3 rounded-lg bg-danger/10 text-danger text-sm">{subError}</div>}
            <div className="space-y-4">
              <div>
                <label className="block text-sm font-medium mb-1.5">{tr('sub.nameLabel')}</label>
                <input
                  type="text"
                  value={subName}
                  onChange={(e) => setSubName(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                  placeholder={tr('sub.namePlaceholder')}
                />
              </div>
              <div>
                <label className="block text-sm font-medium mb-1.5">{tr('sub.urlLabel')}</label>
                <input
                  type="text"
                  value={subUrl}
                  onChange={(e) => setSubUrl(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm font-mono focus:outline-none focus:border-accent"
                  placeholder="https://your-server.com/tbh/events"
                />
              </div>
              <div>
                <label className="block text-sm font-medium mb-1.5">{tr('sub.secretLabel')}</label>
                <input
                  type="password"
                  value={subSecret}
                  onChange={(e) => setSubSecret(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm font-mono focus:outline-none focus:border-accent"
                  placeholder={tr('sub.secretPlaceholder')}
                />
              </div>
              <div>
                <label className="block text-sm font-medium mb-1.5">{tr('sub.eventsLabel')}</label>
                <div className="grid grid-cols-2 gap-1.5">
                  {EVENT_OPTIONS.map((opt) => (
                    <label
                      key={opt.value}
                      className={cn(
                        'flex items-center gap-2 px-2.5 py-2 rounded-lg border cursor-pointer text-xs transition-colors',
                        subEvents.includes(opt.value)
                          ? 'border-accent bg-accent/5 text-text'
                          : 'border-border bg-tertiary text-text-secondary hover:border-accent/40',
                      )}
                    >
                      <input
                        type="checkbox"
                        checked={subEvents.includes(opt.value)}
                        onChange={() => toggleSubEvent(opt.value)}
                        className="accent-[#2563EB]"
                      />
                      {opt.label}
                    </label>
                  ))}
                </div>
              </div>
              <div className="flex gap-3">
                <button
                  onClick={handleCreateSub}
                  disabled={!subUrl.trim() || subEvents.length === 0}
                  className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50"
                >{tr('sub.createBtn')}</button>
                <button
                  onClick={() => { setShowSubModal(false); setSubError(''); }}
                  className="px-4 py-2 rounded-lg text-sm font-medium bg-tertiary text-text-secondary"
                >
                  {tr('cancel')}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Show Created Key Modal */}
      {showKeyModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4">
          <div className="max-h-[calc(100dvh-2rem)] w-full max-w-md overflow-y-auto rounded-card border border-border bg-card p-6 shadow-lg">
            <div className="flex items-center gap-2 mb-2">
              <div className="w-8 h-8 rounded-lg flex items-center justify-center bg-success/10">
                <Check className="w-5 h-5 text-success" />
              </div>
              <h3 className="text-lg font-bold">{tr('keys.createdTitle')}</h3>
            </div>
            <p className="text-xs text-text-muted mb-4">
              {tr('keys.createdHint')}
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
                {copied ? tr('keys.copied') : tr('keys.copyBtn')}
              </button>
              <button
                onClick={() => { setShowKeyModal(false); setCreatedKey(''); setCopied(false); }}
                className="px-4 py-2 rounded-lg text-sm font-medium bg-tertiary text-text-secondary"
              >{tr('keys.closeBtn')}</button>
            </div>
          </div>
        </div>
      )}
    </AppShell>
  );
}
