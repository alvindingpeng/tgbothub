'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import AppShell from '@/components/layout/AppShell';
import { adminGetUsers, adminUpdateRole, adminUpdatePlan, adminGetStats, adminGetSettings, adminUpdateSettings, adminGetBots, adminGetOrders, adminGetPaymentConfigs, adminUpdatePaymentConfig, getPlans, adminDeleteUser, listSkillDefinitions, me } from '@/lib/api';
import type { AdminUserItem, AdminStats, PlanInfo, PaymentConfig, User, SkillDef } from '@/lib/types';
import { Users, Bot, MessageSquare, Settings, Shield, Crown, Search, CreditCard, ShoppingCart } from 'lucide-react';
import { cn } from '@/lib/utils';

export default function AdminPage() {
  const router = useRouter();
  const [tab, setTab] = useState<'overview' | 'users' | 'bots' | 'settings' | 'plans' | 'payment' | 'orders' | 'skills'>('overview');
  const [users, setUsers] = useState<AdminUserItem[]>([]);
  const [stats, setStats] = useState<AdminStats | null>(null);
  const [settings, setSettings] = useState<Record<string, string>>({});
  const [bots, setBots] = useState<unknown[]>([]);
  const [plans, setPlans] = useState<PlanInfo[]>([]);
  const [paymentConfigs, setPaymentConfigs] = useState<PaymentConfig[]>([]);
  const [orders, setOrders] = useState<Record<string, unknown>[]>([]);
  const [skills, setSkills] = useState<SkillDef[]>([]);
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const fetchData = () => {
    setLoading(true);
    Promise.all([
      adminGetUsers(), adminGetStats(), adminGetSettings(), adminGetBots(),
      adminGetOrders().catch(() => []),
      adminGetPaymentConfigs().catch(() => []),
      getPlans().catch(() => []),
      listSkillDefinitions().catch(() => []),
    ])
      .then(([u, s, set, b, o, pm, pl, sk]) => {
        setUsers(u || []);
        setStats(s);
        setSettings(set || {});
        setBots(b || []);
        setOrders(o as any[]);
        setPaymentConfigs(pm as PaymentConfig[]);
        setPlans(pl as PlanInfo[]);
        setSkills(sk as SkillDef[]);
      })
      .catch(() => setError('加载失败，请确认管理员权 ?'))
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

  const filteredUsers = search
    ? users.filter(u => u.email.includes(search) || u.name.includes(search))
    : users;

  return (
    <AppShell title="管理后台" subtitle="系统管理   用户管理   系统配置">
      {error ? (
        <div className="bg-danger/10 text-danger p-4 rounded-lg text-sm">{error}</div>
      ) : loading ? (
        <div className="text-sm text-text-muted">加载 ?...</div>
      ) : (
        <div className="space-y-4">
          {/* Tabs */}
          <div className="flex gap-2">
            {[
              { key: 'overview', label: '概览', icon: MessageSquare },
              { key: 'users', label: '用户管理', icon: Users },
              { key: 'bots', label: 'Bot 总览', icon: Bot },
              { key: 'plans', label: '会员方案', icon: Crown },
              { key: 'orders', label: '订单管理', icon: ShoppingCart },
              { key: 'payment', label: '支付配置', icon: CreditCard },
              { key: 'settings', label: '系统设置', icon: Settings },
              { key: 'skills', label: '技能管理', icon: Shield },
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
                { label: '总用 ?', value: stats.total_users, icon: Users, color: 'var(--accent)' },
                { label: ' ? Bot', value: stats.total_bots, icon: Bot, color: 'var(--telegram)' },
                { label: '总群 ?', value: stats.total_chats, icon: MessageSquare, color: 'var(--success)' },
                { label: '总消 ?', value: stats.total_messages, icon: MessageSquare, color: 'var(--violet)' },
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

          {/* Users */}
          {tab === 'users' && (
            <div className="bg-card border border-border rounded-card overflow-hidden">
              <div className="p-3 border-b border-border flex items-center gap-2">
                <Search className="w-4 h-4 text-text-muted" />
                <input value={search} onChange={e => setSearch(e.target.value)} placeholder="搜索邮箱或姓 ?..."
                  className="flex-1 bg-transparent text-sm focus:outline-none" />
              </div>
              <table className="w-full">
                <thead>
                  <tr className="border-b border-border bg-tertiary">
                    {['User', 'Role', 'Plan', 'Bots', 'Created', 'Actions'].map(h =>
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
                          <option value="user">普通用 ?</option>
                          <option value="admin">管理 ?</option>
                        </select>
                      </td>
                      <td className="px-4 py-3">
                        <select value={u.plan} onChange={e => handlePlanChange(u.id, e.target.value)}
                          className="text-xs px-2 py-1 rounded border border-border bg-card">
                          <option value="trial">试用</option>
                          <option value="silver">白银</option>
                          <option value="gold">黄金</option>
                        </select>
                      </td>
                      <td className="px-4 py-3 text-sm">{u.bot_count}</td>
                      <td className="px-4 py-3 text-xs text-text-muted">{new Date(u.created_at).toLocaleDateString()}</td>
                      <td className="px-4 py-3">
                        <button onClick={() => handleDeleteUser(u.id, u.name)}
                          className="text-xs text-danger hover:underline">Delete</button>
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
                    {['Bot名称', '用户 ?', '状 ?', '所有 ?', '创建时间'].map(h =>
                      <th key={h} className="px-4 py-2 text-left text-xs font-semibold text-text-secondary">{h}</th>)
                    }
                  </tr>
                </thead>
                <tbody>
                  {(bots as Record<string,string>[]).map((b, i) => (
                    <tr key={i} className="border-b border-border hover:bg-tertiary/30">
                      <td className="px-4 py-3 text-sm font-medium">{b.first_name}</td>
                      <td className="px-4 py-3 text-sm text-text-muted">@{b.username}</td>
                      <td className="px-4 py-3">
                        <span className={cn('text-xs px-2 py-0.5 rounded-full', b.status === 'active' ? 'bg-success/10 text-success' : 'bg-warning/10 text-warning')}>
                          {b.status === 'active' ? '运行 ?' : '已暂 ?'}
                        </span>
                      </td>
                      <td className="px-4 py-3 text-sm">{b.owner_name}<div className="text-xs text-text-muted">{b.owner_email}</div></td>
                      <td className="px-4 py-3 text-xs text-text-muted">{new Date(b.created_at).toLocaleDateString()}</td>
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
              {Object.entries(settings).map(([key, value]) => (
                <div key={key} className="flex items-center gap-3">
                  <label className="text-xs text-text-muted w-48 truncate">{key}</label>
                  <input value={value} onChange={e => setSettings({ ...settings, [key]: e.target.value })}
                    className="flex-1 px-2 py-1 text-sm rounded border border-border bg-tertiary focus:outline-none focus:border-accent" />
                </div>
              ))}
              <button onClick={handleSaveSettings}
                className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover">
                保存设置
              </button>
            </div>
          )}

          {/* Plans */}
          {tab === 'plans' && (
            <div className="bg-card border border-border rounded-card p-4">
              <div className="text-sm font-semibold mb-4">等级功能配置</div>
              <div className="text-sm text-text-muted">可在数据库中 plan_features 表配置各等级参数</div>
            </div>
          )}

          {/* Orders */}
          {tab === 'orders' && (
            <div className="bg-card border border-border rounded-card overflow-hidden">
              <table className="w-full">
                <thead>
                  <tr className="border-b border-border bg-tertiary">
                    {['ID', '用户', '方案', '金额', '渠道', '状 ?', '时间'].map(h => <th key={h} className="px-4 py-2 text-left text-xs font-semibold text-text-secondary">{h}</th>)}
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
                        <div className="text-sm font-medium">{ch === 'alipay' ? '支付 ?' : ch === 'wechat' ? '微信支付' : 'PayPal'}</div>
                        <div className="text-xs text-text-muted">{cfg?.enabled ? '已启 ?' : '未启 ?'}</div>
                      </div>
                      <button onClick={async () => { await adminUpdatePaymentConfig(ch, !cfg?.enabled, payConfig); fetchData(); }}
                        className={cn('text-xs px-3 py-1.5 rounded font-medium', cfg?.enabled ? 'bg-success/10 text-success' : 'bg-tertiary text-text-secondary')}>
                        {cfg?.enabled ? '已启 ?' : '未启 ?'}
                      </button>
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
                            placeholder={cfg?.enabled ? '已配 ?' : '输入 '+k} />
                        </div>
                      ))}
                    </div>
                  </div>
                );
              })}
              <div className="mt-2 text-xs text-text-muted">保存后自动生效。启用支付渠道后用户可在升级页面选择该方式付款 ?</div>
            </div>
          )}

          {/* Skills */}
          {tab === 'skills' && (
            <div className="bg-card border border-border rounded-card overflow-hidden">
              <table className="w-full">
                <thead>
                  <tr className="border-b border-border bg-tertiary">
                    {['Skill ID', 'Name', 'Category', 'Tier'].map(h => (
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
                      <td className="px-4 py-3"><span className={cn('text-xs px-2 py-0.5 rounded-full', s.tier === 'free' ? 'bg-success/10 text-success' : 'bg-warning/10 text-warning')}>{s.tier}</span></td>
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
