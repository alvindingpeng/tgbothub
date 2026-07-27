'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import AppShell from '@/components/layout/AppShell';
import { adminGetUsers, adminUpdateRole, adminUpdatePlan, adminGetStats, adminGetHealth, adminGetAuditLogs, adminGetSettings, adminUpdateSettings, adminGetBots, adminGetOrders, adminGetPaymentConfigs, adminUpdatePaymentConfig, getPlans, adminUpdatePlanFeatures, adminDeleteUser, adminGetSkills, adminUpdateSkill, me } from '@/lib/api';
import type { AdminUserItem, AdminStats, AdminHealth, PlanInfo, PaymentConfig, User, SkillDef, AuditLogItem } from '@/lib/types';
import { Users, Bot, MessageSquare, Settings, Shield, Crown, Search, CreditCard, ShoppingCart, History, Activity } from 'lucide-react';
import { cn } from '@/lib/utils';

export default function AdminPage() {
  const router = useRouter();
  const [tab, setTab] = useState<'overview' | 'health' | 'users' | 'bots' | 'settings' | 'webhook' | 'plans' | 'payment' | 'orders' | 'skills' | 'audit'>('overview');
  const [users, setUsers] = useState<AdminUserItem[]>([]);
  const [stats, setStats] = useState<AdminStats | null>(null);
  const [health, setHealth] = useState<AdminHealth | null>(null);
  const [settings, setSettings] = useState<Record<string, string>>({});
  const [bots, setBots] = useState<unknown[]>([]);
  const [plans, setPlans] = useState<PlanInfo[]>([]);
  const [paymentConfigs, setPaymentConfigs] = useState<PaymentConfig[]>([]);
  const [orders, setOrders] = useState<Record<string, unknown>[]>([]);
  const [skills, setSkills] = useState<SkillDef[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditLogItem[]>([]);
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const fetchData = () => {
    setLoading(true);
    Promise.all([
      adminGetUsers(), adminGetStats(), adminGetSettings(), adminGetBots(),
      adminGetHealth().catch(() => null),
      adminGetOrders().catch(() => []),
      adminGetAuditLogs().catch(() => []),
      adminGetPaymentConfigs().catch(() => []),
      getPlans().catch(() => []),
      adminGetSkills().catch(() => []),
    ])
      .then(([u, s, set, b, h, o, audit, pm, pl, sk]) => {
        setUsers(u || []);
        setStats(s);
        setSettings(set || {});
        setBots(b || []);
        setHealth(h as AdminHealth | null);
        setOrders(o as any[]);
        setAuditLogs(audit as AuditLogItem[]);
        setPaymentConfigs(pm as PaymentConfig[]);
        setPlans(pl as PlanInfo[]);
        setSkills(sk as SkillDef[]);
      })
      .catch(() => setError('加载失败，请确认管理员权限'))
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    me().then((u: User) => {
      if (u.role !== 'admin') {
        setError('无权访问管理后台');
        setLoading(false);
      } else {
        fetchData();
      }
    }).catch(() => {
      setError('请先登录');
      setLoading(false);
    });
  }, []);

  const handleRoleChange = async (userId: string, role: string) => {
    try { await adminUpdateRole(userId, role); fetchData(); } catch {}
  };
  const handlePlanChange = async (userId: string, plan: string) => {
    try { await adminUpdatePlan(userId, plan); fetchData(); } catch {}
  };
  const handleDeleteUser = async (userId: string, userName: string) => {
    if (!confirm(`          ${userName}               `)) return;
    try { await adminDeleteUser(userId); fetchData(); } catch { alert('      '); }
  };
  const handleSaveSettings = async () => {
    const arr = Object.entries(settings).map(([key, value]) => ({ key, value }));
    try { await adminUpdateSettings(arr); alert('         '); } catch { alert('       '); }
  };
  const handlePlanFeatureChange = (plan: string, key: string, value: string) => {
    setPlans(prev => prev.map(p => p.plan === plan ? { ...p, features: { ...p.features, [key]: value } } : p));
  };
  const handleSavePlans = async () => {
    const features = plans.flatMap(p => Object.entries(p.features).map(([feature_key, feature_value]) => ({
      plan: p.plan,
      feature_key,
      feature_value,
    })));
    try { await adminUpdatePlanFeatures(features); alert('会员方案已保存'); fetchData(); } catch { alert('保存失败'); }
  };
  const handleUpdateSkill = async (skillId: string, enabled: boolean, minPlan?: string) => {
    try { await adminUpdateSkill(skillId, enabled, minPlan); fetchData(); } catch { alert('更新失败'); }
  };

  const planLabel = (plan: string) => ({ trial: '试用版', silver: '白银版', gold: '黄金版' }[plan] || plan);
  const featureLabel = (key: string) => ({
    max_bots: '最大机器人数量',
    max_chats: '最大群组数量',
    ai_assistant: 'AI 助手',
    price_monthly: '月付价格',
    price_yearly: '年付价格',
  }[key] || key);

  const filteredUsers = search
    ? users.filter(u => u.email.includes(search) || u.name.includes(search))
    : users;

  return (
    <AppShell title="管理后台" subtitle="系统管理   用户管理   系统配置">
      {error ? (
        <div className="bg-danger/10 text-danger p-4 rounded-lg text-sm">{error}</div>
      ) : loading ? (
        <div className="text-sm text-text-muted">加载中...</div>
      ) : (
        <div className="space-y-4">
          {/* Tabs */}
          <div className="flex gap-2">
            {[
              { key: 'overview', label: '概览', icon: MessageSquare },
              { key: 'health', label: '运行健康', icon: Activity },
              { key: 'users', label: '用户管理', icon: Users },
              { key: 'bots', label: 'Bot 总览', icon: Bot },
              { key: 'plans', label: '会员方案', icon: Crown },
              { key: 'orders', label: '订单管理', icon: ShoppingCart },
              { key: 'payment', label: '支付配置', icon: CreditCard },
              { key: 'settings', label: '系统设置', icon: Settings },
              { key: 'webhook', label: 'Webhook', icon: Activity },
              { key: 'skills', label: '技能管理', icon: Shield },
              { key: 'audit', label: '审计日志', icon: History },
            ].map(t => (
              <button key={t.key} onClick={() => setTab(t.key as typeof tab)}
                className={cn('flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-colors',
                  tab === t.key ? 'bg-accent text-white' : 'bg-tertiary text-text-secondary hover:bg-hover')}>
                <t.icon className="w-3.5 h-3.5" />{t.label}
              </button>
            ))}
          </div>

          {/* Overview */}
          {tab === 'overview' && stats && (
            <div className="grid grid-cols-4 gap-4">
              {[
                { label: '总用户', value: stats.total_users, icon: Users, color: 'var(--accent)' },
                { label: ' ? Bot', value: stats.total_bots, icon: Bot, color: 'var(--telegram)' },
                { label: '总群组', value: stats.total_chats, icon: MessageSquare, color: 'var(--success)' },
                { label: '总消息', value: stats.total_messages, icon: MessageSquare, color: 'var(--violet)' },
                { label: '活跃 Bot', value: stats.active_bots, icon: Bot, color: 'var(--success)' },
                { label: '24h活跃', value: stats.active_users, icon: Users, color: 'var(--warning)' },
                { label: '试用用户', value: stats.trial_users, icon: Shield, color: 'var(--text-secondary)' },
                { label: '白银/黄金', value: stats.silver_users + stats.gold_users, icon: Crown, color: 'var(--warning)' },
              ].map(s => (
                <div key={s.label} className="bg-card border border-border rounded-card p-4">
                  <s.icon className="w-5 h-5 mb-2" style={{ color: s.color }} />
                  <div className="text-2xl font-bold">{s.value}</div>
                  <div className="text-xs text-text-muted">{s.label}</div>
                </div>
              ))}
            </div>
          )}

          {tab === 'health' && health && (
            <div className="grid grid-cols-3 gap-4">
              {[
                { label: '数据库', value: health.database.status, detail: `${health.database.open_connections} 连接` },
                { label: 'Redis', value: health.redis.status, detail: '缓存与限流' },
                { label: 'Worker', value: `${health.bots.online_workers}/${health.bots.active}`, detail: '在线/活跃 Bot' },
                { label: '注册开放', value: health.settings.registration_enabled ? '已开放' : '已关闭', detail: 'auth/register' },
                { label: 'Webhook', value: health.settings.webhook_enabled ? '已启用' : 'Long Polling', detail: health.settings.webhook_domain || '-' },
                { label: '错误 Bot', value: String(health.bots.error), detail: `暂停 ${health.bots.paused}` },
              ].map(item => (
                <div key={item.label} className="bg-card border border-border rounded-card p-4">
                  <div className="text-xs text-text-muted">{item.label}</div>
                  <div className="mt-2 text-xl font-semibold">{item.value}</div>
                  <div className="mt-1 text-xs text-text-secondary">{item.detail}</div>
                </div>
              ))}
              <div className="col-span-3 bg-card border border-border rounded-card p-4">
                <div className="text-sm font-semibold mb-2">运行状态</div>
                <div className="grid grid-cols-5 gap-3 text-sm">
                  <div>Bot 总数：{health.bots.total}</div>
                  <div>活跃：{health.bots.active}</div>
                  <div>暂停：{health.bots.paused}</div>
                  <div>错误：{health.bots.error}</div>
                  <div>更新时间：{new Date(health.time).toLocaleString()}</div>
                </div>
              </div>
            </div>
          )}

          {/* Users */}
          {tab === 'users' && (
            <div className="bg-card border border-border rounded-card overflow-hidden">
              <div className="p-3 border-b border-border flex items-center gap-2">
                <Search className="w-4 h-4 text-text-muted" />
                <input value={search} onChange={e => setSearch(e.target.value)} placeholder="搜索邮箱或姓名..."
                  className="flex-1 bg-transparent text-sm focus:outline-none" />
              </div>
              <table className="w-full">
                <thead>
                  <tr className="border-b border-border bg-tertiary">
                    {['用户', '角色', '会员', 'Bot', '创建时间', '操作'].map(h =>
                      <th key={h} className="px-4 py-2 text-left text-xs font-semibold text-text-secondary">{h}</th>)
                    }
                  </tr>
                </thead>
                <tbody>
                  {filteredUsers.map(u => (
                    <tr key={u.id} className="border-b border-border hover:bg-tertiary/30">
                      <td className="px-4 py-3">
                        <div className="text-sm font-medium">{u.name}</div>
                        <div className="text-xs text-text-muted">{u.email}</div>
                      </td>
                      <td className="px-4 py-3">
                        <select value={u.role} onChange={e => handleRoleChange(u.id, e.target.value)}
                          className="text-xs px-2 py-1 rounded border border-border bg-card">
                          <option value="user">普通用户</option>
                          <option value="admin">管理员</option>
                        </select>
                      </td>
                      <td className="px-4 py-3">
                        <select value={u.plan} onChange={e => handlePlanChange(u.id, e.target.value)}
                          className="text-xs px-2 py-1 rounded border border-border bg-card">
                          <option value="trial">试用版</option>
                          <option value="silver">白银版</option>
                          <option value="gold">黄金版</option>
                        </select>
                      </td>
                      <td className="px-4 py-3 text-sm">{u.bot_count}</td>
                      <td className="px-4 py-3 text-xs text-text-muted">{new Date(u.created_at).toLocaleDateString()}</td>
                      <td className="px-4 py-3">
                        <button onClick={() => handleDeleteUser(u.id, u.name)}
                          className="text-xs text-danger hover:underline">删除</button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {/* Bots */}
          {tab === 'bots' && (
            <div className="bg-card border border-border rounded-card overflow-hidden">
              <table className="w-full">
                <thead>
                  <tr className="border-b border-border bg-tertiary">
                    {['Bot', '群组数', '24h 消息', '进程状态', '后台 PID', '所有者系统用户', '创建时间'].map(h =>
                      <th key={h} className="px-4 py-2 text-left text-xs font-semibold text-text-secondary">{h}</th>)
                    }
                  </tr>
                </thead>
                <tbody>
                  {(bots as Record<string, any>[]).map((b, i) => (
                    <tr key={i} className="border-b border-border hover:bg-tertiary/30">
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-3">
                          <div className="w-8 h-8 rounded-lg flex items-center justify-center text-xs font-bold bg-accent text-white">
                            {(b.first_name || b.username || '?')[0]}
                          </div>
                          <div>
                            <div className="text-sm font-medium">{b.first_name || b.username || b.id}</div>
                            <div className="text-[11px] text-text-muted">{b.username ? `@${b.username}` : '-'}</div>
                          </div>
                        </div>
                      </td>
                      <td className="px-4 py-3 text-sm text-text-secondary">{b.chat_count ?? 0}</td>
                      <td className="px-4 py-3 text-sm text-text-secondary">{b.msg_count ?? 0}</td>
                      <td className="px-4 py-3">
                        <span className={cn('text-xs px-2 py-0.5 rounded-full', b.online ? 'bg-success/10 text-success' : 'bg-tertiary text-text-muted')}>
                          {b.process_status || (b.online ? 'running' : 'stopped')}
                        </span>
                      </td>
                      <td className="px-4 py-3 text-xs font-mono text-text-muted">{b.pid || '-'}</td>
                      <td className="px-4 py-3 text-sm">{b.owner_name || b.owner_email || '-'}<div className="text-xs text-text-muted">{b.owner_email || '-'}</div></td>
                      <td className="px-4 py-3 text-xs text-text-muted">{b.created_at ? new Date(b.created_at).toLocaleString() : '-'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {/* Settings */}
          {tab === 'settings' && (
            <div className="bg-card border border-border rounded-card p-4 space-y-3">
              <div className="text-sm font-semibold mb-2">系统设置</div>
              {[
                ['system_name', '系统名称'],
                ['system_description', '系统描述'],
                ['registration_enabled', '开放注册'],
                ['registration_invite_code', '注册邀请码'],
                ['login_rate_limit_ip_per_minute', '单 IP 每分钟登录次数'],
                ['login_rate_limit_email_per_15m', '单邮箱 15 分钟登录次数'],
                ['maintenance_mode', '维护模式'],
              ].map(([key, label]) => (
                <div key={key} className="flex items-center gap-3">
                  <label className="text-xs text-text-muted w-56 truncate">{label}</label>
                  {['registration_enabled','maintenance_mode'].includes(key) ? (
                    <select value={settings[key] || 'false'} onChange={e => setSettings({ ...settings, [key]: e.target.value })}
                      className="flex-1 px-2 py-1 text-sm rounded border border-border bg-tertiary focus:outline-none focus:border-accent">
                      <option value="true">是</option>
                      <option value="false">否</option>
                    </select>
                  ) : (
                    <input value={settings[key] || ''} onChange={e => setSettings({ ...settings, [key]: e.target.value })}
                      className="flex-1 px-2 py-1 text-sm rounded border border-border bg-tertiary focus:outline-none focus:border-accent" />
                  )}
                </div>
              ))}
              <button onClick={handleSaveSettings}
                className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover">
                保存设置
              </button>
            </div>
          )}

          {tab === 'webhook' && (
            <div className="bg-card border border-border rounded-card p-4 space-y-3">
              <div className="text-sm font-semibold mb-2">Telegram Webhook 配置</div>
              <div className="flex items-center gap-3">
                <label className="text-xs text-text-muted w-56">启用 Webhook</label>
                <select value={settings.bot_webhook_enabled || 'false'} onChange={e => setSettings({ ...settings, bot_webhook_enabled: e.target.value })}
                  className="flex-1 px-2 py-1 text-sm rounded border border-border bg-tertiary focus:outline-none focus:border-accent">
                  <option value="true">是</option>
                  <option value="false">否</option>
                </select>
              </div>
              <div className="flex items-center gap-3">
                <label className="text-xs text-text-muted w-56">Webhook 域名</label>
                <input value={settings.bot_webhook_domain || ''} onChange={e => setSettings({ ...settings, bot_webhook_domain: e.target.value })}
                  className="flex-1 px-2 py-1 text-sm rounded border border-border bg-tertiary focus:outline-none focus:border-accent" placeholder="example.com" />
              </div>
              <div className="flex items-center gap-3">
                <label className="text-xs text-text-muted w-56">Secret Token</label>
                <input value={settings.bot_webhook_secret || ''} onChange={e => setSettings({ ...settings, bot_webhook_secret: e.target.value })}
                  className="flex-1 px-2 py-1 text-sm rounded border border-border bg-tertiary focus:outline-none focus:border-accent font-mono" />
              </div>
              <div className="text-xs text-text-muted">保存后需要重启相关 Bot，Telegram 才会重新注册或撤销 Webhook。</div>
              <button onClick={handleSaveSettings}
                className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover">
                保存 Webhook 配置
              </button>
            </div>
          )}

          {/* Plans */}
          {tab === 'plans' && (
            <div className="bg-card border border-border rounded-card p-4">
              <div className="text-sm font-semibold mb-4">等级功能配置</div>
              <div className="grid grid-cols-3 gap-4">
                {plans.map(plan => (
                  <div key={plan.plan} className="border border-border rounded-card p-3 space-y-3">
                    <div className="text-sm font-semibold">{planLabel(plan.plan)}</div>
                    {Object.entries(plan.features).map(([key, value]) => (
                      <div key={key}>
                        <label className="text-[10px] text-text-muted">{featureLabel(key)}</label>
                        <input
                          value={value}
                          onChange={e => handlePlanFeatureChange(plan.plan, key, e.target.value)}
                          className="w-full px-2 py-1 text-xs rounded border border-border bg-tertiary focus:outline-none focus:border-accent"
                        />
                      </div>
                    ))}
                  </div>
                ))}
              </div>
              <button onClick={handleSavePlans}
                className="mt-4 px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover">
                保存会员方案
              </button>
            </div>
          )}

          {/* Orders */}
          {tab === 'orders' && (
            <div className="bg-card border border-border rounded-card overflow-hidden">
              <table className="w-full">
                <thead>
                  <tr className="border-b border-border bg-tertiary">
                    {['ID', '用户', '方案', '金额', '渠道', '状态', '时间'].map(h => <th key={h} className="px-4 py-2 text-left text-xs font-semibold text-text-secondary">{h}</th>)}
                  </tr>
                </thead>
                <tbody>
                  {orders.length === 0 ? (
                    <tr><td colSpan={7} className="px-4 py-8 text-center text-sm text-text-muted">暂无订单</td></tr>
                  ) : orders.map((o: Record<string,unknown>) => (
                    <tr key={o.id as string} className="border-b border-border hover:bg-tertiary/30">
                      <td className="px-4 py-3 text-xs font-mono">{(o.id as string)?.slice(0,8)}...</td>
                      <td className="px-4 py-3 text-sm">{String(o.user_name || o.user_email || '-')}</td>
                      <td className="px-4 py-3 text-sm capitalize">{String(o.plan)}</td>
                      <td className="px-4 py-3 text-sm"> {String(o.amount || '0')}</td>
                      <td className="px-4 py-3 text-sm">{String(o.channel)}</td>
                      <td className="px-4 py-3"><span className={cn('text-xs px-2 py-0.5 rounded-full', String(o.status) === 'paid' ? 'bg-success/10 text-success' : 'bg-warning/10 text-warning')}>{String(o.status)}</span></td>
                      <td className="px-4 py-3 text-xs text-text-muted">{new Date(o.created_at as string).toLocaleDateString()}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {/* Payment Config */}
          {tab === 'payment' && (
            <div className="bg-card border border-border rounded-card p-4">
              <div className="text-sm font-semibold mb-4">支付渠道配置</div>
              {['alipay','wechat','paypal'].map(ch => {
                const cfg = paymentConfigs.find(p => p.channel === ch);
                const payConfig = (cfg?.config || {}) as Record<string,string>;
                return (
                  <div key={ch} className="py-4 border-b border-border/50 last:border-0">
                    <div className="flex items-center justify-between mb-3">
                      <div>
                        <div className="text-sm font-medium">{ch === 'alipay' ? '支付宝' : ch === 'wechat' ? '微信支付' : 'PayPal'}</div>
                        <div className="text-xs text-text-muted">{cfg?.enabled ? '已启用' : '未启用'}</div>
                      </div>
                      <select
                        value={cfg?.enabled ? 'true' : 'false'}
                        onChange={async (e) => { await adminUpdatePaymentConfig(ch, e.target.value === 'true', payConfig); fetchData(); }}
                        className="text-xs px-2 py-1 rounded border border-border bg-card"
                      >
                        <option value="true">是</option>
                        <option value="false">否</option>
                      </select>
                    </div>
                    <div className="grid grid-cols-2 gap-3">
                      {['app_id','app_secret','merchant_id','public_key','private_key'].map(k => (
                        <div key={k}>
                          <label className="text-[10px] text-text-muted">{k}</label>
                          <input key={`${ch}-${k}`} defaultValue={payConfig[k] || ''}
                            onChange={async (e) => {
                              const newConfig = { ...payConfig, [k]: e.target.value };
                              await adminUpdatePaymentConfig(ch, cfg?.enabled || false, newConfig);
                            }}
                            className="w-full px-2 py-1 text-xs rounded border border-border bg-tertiary focus:outline-none focus:border-accent font-mono"
                            placeholder={cfg?.enabled ? '已配置' : '输入 '+k} />
                        </div>
                      ))}
                    </div>
                  </div>
                );
              })}
              <div className="mt-2 text-xs text-text-muted">回调地址：/api/payment/callback/{'{channel}'}。配置 webhook_secret 后，回调需使用请求体 HMAC-SHA256 生成 X-Payment-Signature。</div>
            </div>
          )}

          {/* Skills */}
          {tab === 'skills' && (
            <div className="bg-card border border-border rounded-card overflow-hidden">
              <table className="w-full">
                <thead>
                  <tr className="border-b border-border bg-tertiary">
                    {['技能 ID', '名称', '分类', '最低会员', '开放使用'].map(h => (
                      <th key={h} className="px-4 py-2 text-left text-xs font-semibold text-text-secondary">{h}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {skills.map(s => (
                    <tr key={s.id} className="border-b border-border hover:bg-tertiary/30">
                      <td className="px-4 py-3 text-xs font-mono">{s.id}</td>
                      <td className="px-4 py-3 text-sm">{s.name}</td>
                      <td className="px-4 py-3"><span className="text-xs px-2 py-0.5 rounded-full bg-tertiary">{s.category_name}</span></td>
                      <td className="px-4 py-3">
                        <select value={s.min_plan || 'trial'} onChange={e => handleUpdateSkill(s.id, s.enabled !== false, e.target.value)}
                          className="text-xs px-2 py-1 rounded border border-border bg-card">
                          <option value="trial">试用版及以上</option>
                          <option value="silver">白银版及以上</option>
                          <option value="gold">黄金版</option>
                        </select>
                      </td>
                      <td className="px-4 py-3">
                        <select value={s.enabled !== false ? 'true' : 'false'} onChange={e => handleUpdateSkill(s.id, e.target.value === 'true', s.min_plan || 'trial')}
                          className="text-xs px-2 py-1 rounded border border-border bg-card">
                          <option value="true">是</option>
                          <option value="false">否</option>
                        </select>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {/* Audit Logs */}
          {tab === 'audit' && (
            <div className="bg-card border border-border rounded-card overflow-hidden">
              <div className="p-3 border-b border-border flex items-center justify-between">
                <div>
                  <div className="text-sm font-semibold">审计日志</div>
                  <div className="text-xs text-text-muted mt-0.5">最近 {auditLogs.length} 条关键操作</div>
                </div>
                <button
                  onClick={fetchData}
                  className="px-3 py-1.5 rounded-lg text-xs font-medium bg-tertiary text-text-secondary hover:bg-hover"
                >
                  刷新
                </button>
              </div>
              <table className="w-full">
                <thead>
                  <tr className="border-b border-border bg-tertiary">
                    {['时间', '操作者', '动作', '目标', 'IP', '详情'].map(h => (
                      <th key={h} className="px-4 py-2 text-left text-xs font-semibold text-text-secondary">{h}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {auditLogs.length === 0 ? (
                    <tr><td colSpan={6} className="px-4 py-8 text-center text-sm text-text-muted">暂无审计记录</td></tr>
                  ) : auditLogs.map(log => (
                    <tr key={log.id} className="border-b border-border hover:bg-tertiary/30">
                      <td className="px-4 py-3 text-xs text-text-muted whitespace-nowrap">
                        {new Date(log.created_at).toLocaleString()}
                      </td>
                      <td className="px-4 py-3 text-sm">
                        <div className="max-w-[180px] truncate">{log.actor_email || '-'}</div>
                        {log.actor_id && <div className="text-[10px] text-text-muted font-mono">{log.actor_id.slice(0, 8)}...</div>}
                      </td>
                      <td className="px-4 py-3">
                        <span className="text-xs px-2 py-0.5 rounded-full bg-accent/10 text-accent font-mono">
                          {log.action}
                        </span>
                      </td>
                      <td className="px-4 py-3 text-xs">
                        <div>{log.target_type}</div>
                        <div className="text-text-muted font-mono max-w-[160px] truncate">{log.target_id || '-'}</div>
                      </td>
                      <td className="px-4 py-3 text-xs font-mono text-text-muted">{log.ip || '-'}</td>
                      <td className="px-4 py-3 text-xs font-mono text-text-muted max-w-[260px] truncate">
                        {JSON.stringify(log.detail || {})}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </AppShell>
  );
}
