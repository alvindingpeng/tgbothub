'use client';

import { Fragment, useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import AppShell from '@/components/layout/AppShell';
import { adminGetUsers, adminUpdateRole, adminUpdatePlan, adminGetStats, adminGetHealth, adminGetAuditLogs, adminGetSettings, adminUpdateSettings, adminGetBots, adminGetOrders, adminGetPaymentConfigs, adminUpdatePaymentConfig, getPlans, adminUpdatePlanFeatures, adminDeleteUser, adminGetSkills, adminUpdateSkill, adminUpdateSkillCommand, me } from '@/lib/api';
import type { AdminUserItem, AdminStats, AdminHealth, PlanInfo, PaymentConfig, User, SkillDef, AuditLogItem, CommandMeta } from '@/lib/types';
import { PAYMENT_PROVIDERS, type PaymentProvider } from '@/lib/payment';
import { Users, Bot, MessageSquare, Settings, Shield, Crown, Search, CreditCard, ShoppingCart, History, Activity, ArrowLeft, Zap, Package, ShieldCheck, Filter, AlertTriangle, BarChart3, Bell, Lock, FileText, Eye, EyeOff, Info, Waves, Hand, Terminal, Save, CalendarCheck } from 'lucide-react';
import { cn } from '@/lib/utils';

// ============ 技能卡片样式（与技能商店一致） ============
const skillIconMap: Record<string, React.ElementType> = {
  'shield': ShieldCheck, 'shield-check': ShieldCheck, 'waves': Waves, 'hand-wave': Hand,
  'chat': MessageSquare, 'alert-triangle': AlertTriangle, 'chart-bar': BarChart3,
  'bell': Bell, 'brain': Activity, 'lock': Lock, 'filter': Filter,
  'file-text': FileText, 'eye': Eye, 'terminal': Terminal, 'calendar-check': CalendarCheck,
};
const skillIconColors: Record<string, { bg: string; color: string }> = {
  'anti-spam': { bg: 'rgba(239,68,68,0.1)', color: 'var(--danger)' },
  'anti-flood': { bg: 'rgba(59,130,246,0.1)', color: 'var(--accent)' },
  'captcha': { bg: 'rgba(59,130,246,0.1)', color: 'var(--accent)' },
  'welcome': { bg: 'rgba(16,185,129,0.1)', color: 'var(--success)' },
  'auto-reply': { bg: 'rgba(139,92,246,0.1)', color: 'var(--violet)' },
  'warn-system': { bg: 'rgba(245,158,11,0.1)', color: 'var(--warning)' },
  'stats': { bg: 'rgba(34,158,217,0.1)', color: 'var(--telegram)' },
  'alert': { bg: 'rgba(239,68,68,0.1)', color: 'var(--danger)' },
  'type-locks': { bg: 'rgba(249,115,22,0.1)', color: 'var(--warning)' },
  'content-filter': { bg: 'rgba(99,102,241,0.1)', color: 'var(--violet)' },
  'rules': { bg: 'rgba(20,184,166,0.1)', color: 'var(--success)' },
  'ai-assistant': { bg: 'rgba(168,85,247,0.1)', color: 'var(--violet)' },
  'checkin': { bg: 'rgba(16,185,129,0.1)', color: 'var(--success)' },
};
const planBadge: Record<string, { classes: string; label: string }> = {
  free: { classes: 'bg-text-secondary/10 text-text-secondary', label: 'Free' },
  pro: { classes: 'bg-accent/10 text-accent', label: 'Pro' },
  enterprise: { classes: 'bg-violet/10 text-violet', label: 'Enterprise' },
};

// ============ 命令配置卡片 ============
function CommandConfigCard({ skillId, cmd, onSaved }: { skillId: string; cmd: CommandMeta; onSaved: () => void }) {
  const [description, setDescription] = useState(cmd.description || '');
  const [usage, setUsage] = useState(cmd.usage || '');
  const [examples, setExamples] = useState((cmd.examples || []).join('\n'));
  const [richText, setRichText] = useState(!!cmd.rich_text);
  const [saving, setSaving] = useState(false);
  const [msg, setMsg] = useState('');

  const handleSave = async () => {
    setSaving(true);
    setMsg('');
    try {
      await adminUpdateSkillCommand(skillId, cmd.name, {
        description,
        usage,
        examples: examples.split('\n').map(s => s.trim()).filter(Boolean),
        rich_text: richText,
      });
      setMsg('已保存');
      onSaved();
      setTimeout(() => setMsg(''), 2000);
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string } } };
      setMsg(e?.response?.data?.error || '保存失败');
    }
    setSaving(false);
  };

  return (
    <div className="border border-border rounded-lg p-4 bg-tertiary/20">
      <div className="flex items-center justify-between mb-3">
        <div className="flex items-center gap-2 flex-wrap">
          <span className="text-sm font-mono font-semibold text-accent">/{cmd.name}</span>
          {cmd.admin_only && <span className="text-[10px] px-1.5 py-0.5 rounded bg-warning/10 text-warning">管理员</span>}
          {cmd.multi_instance && <span className="text-[10px] px-1.5 py-0.5 rounded bg-telegram/10 text-telegram">多实例</span>}
          {cmd.text_content && <span className="text-[10px] px-1.5 py-0.5 rounded bg-violet/10 text-violet">文本类</span>}
        </div>
        <div className="flex items-center gap-2">
          {msg && <span className={cn('text-xs', msg === '已保存' ? 'text-success' : 'text-danger')}>{msg}</span>}
          <button onClick={handleSave} disabled={saving}
            className="flex items-center gap-1 px-3 py-1.5 rounded-lg text-xs font-medium text-white bg-accent hover:bg-accent-hover disabled:opacity-50">
            <Save className="w-3 h-3" />{saving ? '保存中...' : '保存'}
          </button>
        </div>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <div>
          <label className="text-[11px] text-text-muted block mb-1">命令说明（Telegram 菜单与前端展示）</label>
          <input value={description} onChange={e => setDescription(e.target.value)}
            className="w-full px-2 py-1.5 text-xs rounded border border-border bg-card focus:outline-none focus:border-accent" />
        </div>
        <div>
          <label className="text-[11px] text-text-muted block mb-1">使用格式（如 /cmd &lt;参数&gt;）</label>
          <input value={usage} onChange={e => setUsage(e.target.value)} placeholder="留空使用默认"
            className="w-full px-2 py-1.5 text-xs rounded border border-border bg-card focus:outline-none focus:border-accent font-mono" />
        </div>
        <div className={cn(cmd.text_content ? 'col-span-1' : 'col-span-2')}>
          <label className="text-[11px] text-text-muted block mb-1">示例（每行一条）</label>
          <textarea value={examples} onChange={e => setExamples(e.target.value)} rows={3} placeholder="留空使用默认"
            className="w-full px-2 py-1.5 text-xs rounded border border-border bg-card focus:outline-none focus:border-accent font-mono" />
        </div>
        <div>
          <label className="text-[11px] text-text-muted block mb-1">富文本编辑器</label>
          <label className="flex items-start gap-2 p-2.5 rounded-lg border border-border bg-card cursor-pointer select-none">
            <input type="checkbox" checked={richText} onChange={e => setRichText(e.target.checked)} className="accent-accent mt-0.5" />
            <span className="text-xs leading-relaxed">
              <span className="font-medium">开启富文本编辑器</span>
              <span className="block text-[10px] text-text-muted mt-0.5">
                开启后该命令的内容编辑框升级为富文本编辑器，可添加文本、图片链接、视频链接、附件链接；发送时以真实媒体（图片/视频/文件）形式送达群组，而非纯文本。
              </span>
            </span>
          </label>
        </div>
      </div>
    </div>
  );
}

// ============ 支付渠道配置卡片 ============
function PaymentProviderCard({ provider, initialEnabled, initialConfig, onSaved }: {
  provider: PaymentProvider;
  initialEnabled: boolean;
  initialConfig: Record<string, string>;
  onSaved: () => void;
}) {
  const [enabled, setEnabled] = useState(initialEnabled);
  const [config, setConfig] = useState<Record<string, string>>(initialConfig || {});
  const [showSecret, setShowSecret] = useState<Record<string, boolean>>({});
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [expanded, setExpanded] = useState(false);

  const missingRequired = provider.fields
    .filter((f) => f.required && !(config[f.key] || '').trim())
    .map((f) => f.label);

  const onChange = (key: string, val: string) => {
    setConfig((prev) => ({ ...prev, [key]: val }));
    setSaved(false);
  };

  const save = async () => {
    setSaving(true);
    try {
      await adminUpdatePaymentConfig(provider.channel, enabled, config);
      setSaved(true);
      onSaved();
    } catch {
      /* 错误由全局提示处理 */
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="bg-card border border-border rounded-card p-4">
      <div className="flex items-start justify-between gap-3 mb-3">
        <div>
          <div className="flex items-center gap-2">
            <CreditCard className="w-4 h-4 text-accent" />
            <span className="text-sm font-semibold">{provider.label}</span>
            <span className={cn('text-[10px] px-1.5 py-0.5 rounded', enabled ? 'bg-success/10 text-success' : 'bg-tertiary text-text-muted')}>
              {enabled ? '已启用' : '未启用'}
            </span>
          </div>
          <div className="text-xs text-text-muted mt-1">{provider.desc}</div>
        </div>
        <label className="flex items-center gap-2 cursor-pointer shrink-0">
          <span className="text-xs text-text-muted">启用</span>
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => { setEnabled(e.target.checked); setSaved(false); }}
            className="accent-accent"
          />
        </label>
      </div>

      {missingRequired.length > 0 && (
        <div className="mb-3 text-[11px] text-warning">未填写必填项：{missingRequired.join('、')}</div>
      )}

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        {provider.fields.map((f) => (
          <div key={f.key}>
            <div className="flex items-center justify-between">
              <label className="text-[11px] text-text-secondary">
                {f.label}{f.required && <span className="text-danger"> *</span>}
              </label>
              {f.secret && (
                <button
                  type="button"
                  onClick={() => setShowSecret((s) => ({ ...s, [f.key]: !s[f.key] }))}
                  className="text-[10px] text-text-muted hover:text-accent flex items-center gap-0.5"
                >
                  {showSecret[f.key] ? <EyeOff className="w-3 h-3" /> : <Eye className="w-3 h-3" />}
                  {showSecret[f.key] ? '隐藏' : '显示'}
                </button>
              )}
            </div>
            <input
              type={f.secret && !showSecret[f.key] ? 'password' : 'text'}
              value={config[f.key] || ''}
              onChange={(e) => onChange(f.key, e.target.value)}
              placeholder={f.placeholder}
              className="w-full px-2 py-1.5 text-xs rounded border border-border bg-tertiary focus:outline-none focus:border-accent font-mono"
            />
            {f.hint && <div className="text-[10px] text-text-muted mt-0.5 leading-snug">{f.hint}</div>}
          </div>
        ))}
      </div>

      <div className="flex items-center justify-between mt-4">
        <button
          type="button"
          onClick={() => setExpanded((e) => !e)}
          className="text-xs text-accent hover:underline flex items-center gap-1"
        >
          <Info className="w-3.5 h-3.5" />{expanded ? '收起配置说明' : '查看配置说明'}
        </button>
        <button
          type="button"
          onClick={save}
          disabled={saving}
          className="px-4 py-1.5 rounded-lg text-xs font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50 flex items-center gap-1"
        >
          <Save className="w-3.5 h-3.5" />{saving ? '保存中...' : '保存配置'}
        </button>
      </div>

      {saved && <div className="text-[11px] text-success mt-2">✅ 已保存</div>}

      {expanded && (
        <div className="mt-3 p-3 rounded-lg bg-tertiary text-[11px] text-text-secondary leading-relaxed space-y-1">
          <div><strong className="text-text-primary">字段说明：</strong></div>
          {provider.fields.map((f) => (
            <div key={f.key}>
              • <span className="font-mono text-text-primary">{f.key}</span>：{f.label}
              {f.required ? '（必填）' : ''}{f.hint ? ` — ${f.hint}` : ''}
            </div>
          ))}
          <div className="pt-1"><strong className="text-text-primary">回调：</strong>{provider.callbackHint}</div>
          <div>统一回调地址：<code className="font-mono">/api/payment/callback/{provider.channel}</code></div>
        </div>
      )}
    </div>
  );
}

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
  const [selectedSkillId, setSelectedSkillId] = useState<string | null>(null);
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
    let expiresAt: string | undefined;
    if (plan !== 'free') {
      const def = new Date(Date.now() + 30 * 86400000).toISOString().slice(0, 10);
      const input = prompt('请输入会员到期日期（YYYY-MM-DD，留空表示长期有效）：', def);
      if (input === null) { fetchData(); return; } // 取消操作
      const trimmed = input.trim();
      if (trimmed) {
        if (!/^\d{4}-\d{2}-\d{2}$/.test(trimmed)) { alert('日期格式无效，应为 YYYY-MM-DD'); fetchData(); return; }
        expiresAt = trimmed + 'T23:59:59+08:00';
      }
    }
    try { await adminUpdatePlan(userId, plan, expiresAt); fetchData(); } catch {}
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

  const planLabel = (plan: string) => ({ free: '免费版', pro: '专业版', enterprise: '企业版' }[plan] || plan);

  // 会员方案配置项元数据：分组 + 类型（quota 支持 -1 不限）
  type FeatureMeta = { key: string; label: string; group: string; type: 'price' | 'quota' | 'select'; hint?: string };
  const FEATURE_META: FeatureMeta[] = [
    { key: 'price_monthly', label: '月付价格 (¥)', group: '定价', type: 'price' },
    { key: 'price_yearly', label: '年付价格 (¥)', group: '定价', type: 'price' },
    { key: 'max_bots', label: '机器人数量上限', group: '基础配额', type: 'quota' },
    { key: 'max_chats', label: '群组数量上限', group: '基础配额', type: 'quota' },
    { key: 'max_scheduled_messages', label: '定时消息条数上限（每群）', group: '定时消息配额', type: 'quota', hint: '0=禁用该功能' },
    { key: 'max_daily_scheduled_sends', label: '每日定时发送次数上限（每机器人）', group: '定时消息配额', type: 'quota', hint: '超额自动顺延' },
    { key: 'ai_assistant', label: 'AI 助手模型', group: 'AI 功能', type: 'select' },
  ];
  const featureLabel = (key: string) => FEATURE_META.find(m => m.key === key)?.label || key;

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
                { label: '免费用户', value: stats.free_users, icon: Shield, color: 'var(--text-secondary)' },
                { label: '专业/企业', value: stats.pro_users + stats.enterprise_users, icon: Crown, color: 'var(--warning)' },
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
                          <option value="free">免费版</option>
                          <option value="pro">专业版</option>
                          <option value="enterprise">企业版</option>
                        </select>
                        {u.plan !== 'free' && (
                          <div className={cn('text-[11px] mt-1',
                            u.plan_expires_at && new Date(u.plan_expires_at).getTime() < Date.now() + 7 * 86400000 ? 'text-danger' : 'text-text-muted')}>
                            {u.plan_expires_at ? `${new Date(u.plan_expires_at).toLocaleDateString('zh-CN')} 到期` : '长期有效'}
                          </div>
                        )}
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
              <div className="text-sm font-semibold mb-1">等级功能配置</div>
              <div className="text-xs text-text-muted mb-4">配额类填 <code className="px-1 bg-tertiary rounded">-1</code> 表示不限，<code className="px-1 bg-tertiary rounded">0</code> 表示禁用；修改后点击底部「保存会员方案」生效。</div>
              {plans.length === 0 || plans.every(p => Object.keys(p.features).length === 0) ? (
                <div className="py-8 text-center text-sm text-warning">未获取到方案配置数据，请检查后端 /api/plans 接口与 plan_features 表。</div>
              ) : (
              <div className="overflow-x-auto">
                <table className="w-full min-w-[560px]">
                  <thead>
                    <tr className="border-b border-border bg-tertiary">
                      <th className="px-3 py-2 text-left text-xs font-semibold text-text-secondary w-[240px]">配置项</th>
                      {plans.map(p => (
                        <th key={p.plan} className="px-3 py-2 text-left text-xs font-semibold text-text-secondary">{planLabel(p.plan)}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {(() => {
                      // 按元数据顺序渲染已知项，未知键追加在最后
                      const knownKeys = FEATURE_META.map(m => m.key);
                      const allKeys = Array.from(new Set(plans.flatMap(p => Object.keys(p.features))));
                      const extraKeys = allKeys.filter(k => !knownKeys.includes(k));
                      const rows: { meta: FeatureMeta; groupStart: boolean }[] = [];
                      let lastGroup = '';
                      for (const m of FEATURE_META) {
                        if (!allKeys.includes(m.key)) continue;
                        rows.push({ meta: m, groupStart: m.group !== lastGroup });
                        lastGroup = m.group;
                      }
                      for (const k of extraKeys) {
                        rows.push({ meta: { key: k, label: k, group: '其他', type: 'quota' }, groupStart: lastGroup !== '其他' });
                        lastGroup = '其他';
                      }
                      return rows.map(({ meta, groupStart }) => (
                        <Fragment key={meta.key}>
                          {groupStart && (
                            <tr className="bg-tertiary/40">
                              <td colSpan={plans.length + 1} className="px-3 py-1.5 text-[11px] font-semibold text-text-secondary">{meta.group}</td>
                            </tr>
                          )}
                          <tr className="border-b border-border/60">
                            <td className="px-3 py-2">
                              <div className="text-xs font-medium">{meta.label}</div>
                              {meta.hint && <div className="text-[10px] text-text-muted mt-0.5">{meta.hint}</div>}
                            </td>
                            {plans.map(plan => {
                              const value = plan.features[meta.key] ?? '';
                              const unlimited = meta.type === 'quota' && value === '-1';
                              return (
                                <td key={plan.plan} className="px-3 py-2">
                                  {meta.type === 'select' ? (
                                    <select
                                      value={value}
                                      onChange={e => handlePlanFeatureChange(plan.plan, meta.key, e.target.value)}
                                      className="w-full px-2 py-1 text-xs rounded border border-border bg-tertiary focus:outline-none focus:border-accent"
                                    >
                                      <option value="none">关闭</option>
                                      <option value="gpt-4o-mini">GPT-4o-mini</option>
                                      <option value="gpt-4o">GPT-4o</option>
                                    </select>
                                  ) : meta.type === 'quota' ? (
                                    <div className="flex items-center gap-2">
                                      <input
                                        type="number"
                                        value={unlimited ? '' : value}
                                        disabled={unlimited}
                                        placeholder={unlimited ? '不限' : ''}
                                        min={-1}
                                        onChange={e => handlePlanFeatureChange(plan.plan, meta.key, e.target.value)}
                                        className="w-20 px-2 py-1 text-xs rounded border border-border bg-tertiary focus:outline-none focus:border-accent disabled:opacity-60"
                                      />
                                      <label className="flex items-center gap-1 text-[10px] text-text-muted cursor-pointer select-none whitespace-nowrap">
                                        <input
                                          type="checkbox"
                                          checked={unlimited}
                                          onChange={e => handlePlanFeatureChange(plan.plan, meta.key, e.target.checked ? '-1' : '0')}
                                          className="accent-accent"
                                        />
                                        不限
                                      </label>
                                    </div>
                                  ) : (
                                    <input
                                      type="number"
                                      step="0.1"
                                      min={0}
                                      value={value}
                                      onChange={e => handlePlanFeatureChange(plan.plan, meta.key, e.target.value)}
                                      className="w-24 px-2 py-1 text-xs rounded border border-border bg-tertiary focus:outline-none focus:border-accent"
                                    />
                                  )}
                                </td>
                              );
                            })}
                          </tr>
                        </Fragment>
                      ));
                    })()}
                  </tbody>
                </table>
              </div>
              )}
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
            <div className="space-y-4">
              <div className="bg-card border border-border rounded-card p-4">
                <div className="text-sm font-semibold mb-1">支付渠道配置</div>
                <p className="text-xs text-text-muted leading-relaxed">
                  在此填写各支付服务商的 API 凭证。保存后，系统将在后续接入阶段使用这些凭证调用对应支付接口完成收款与回调验签。
                  回调地址统一为 <code className="font-mono">/api/payment/callback/{'{channel}'}</code>，需由服务商后台指向该地址；
                  配置 <code className="font-mono">webhook_secret</code> 的渠道将使用 HMAC-SHA256（请求体 → <code className="font-mono">X-Payment-Signature</code>）校验回调。
                </p>
              </div>

              {PAYMENT_PROVIDERS.map((provider) => {
                const cfg = paymentConfigs.find((p) => p.channel === provider.channel);
                return (
                  <PaymentProviderCard
                    key={provider.channel}
                    provider={provider}
                    initialEnabled={cfg?.enabled || false}
                    initialConfig={(cfg?.config || {}) as Record<string, string>}
                    onSaved={fetchData}
                  />
                );
              })}
            </div>
          )}

          {/* Skills：卡片列表 + 详情配置 */}
          {tab === 'skills' && (() => {
            const selected = selectedSkillId ? skills.find(s => s.id === selectedSkillId) : null;

            // ---- 详情视图 ----
            if (selected) {
              const Icon = skillIconMap[selected.icon] || Package;
              const colors = skillIconColors[selected.id] || { bg: 'rgba(100,116,139,0.1)', color: 'var(--text-secondary)' };
              const badge = planBadge[selected.min_plan || 'free'] || planBadge.free;
              return (
                <div className="space-y-4">
                  {/* 返回 + 技能头部 */}
                  <div className="bg-card border border-border rounded-card p-4">
                    <button onClick={() => setSelectedSkillId(null)}
                      className="flex items-center gap-1 text-xs text-text-secondary hover:text-accent mb-3">
                      <ArrowLeft className="w-3.5 h-3.5" />返回技能列表
                    </button>
                    <div className="flex items-start gap-4">
                      <div className="w-12 h-12 rounded-xl flex items-center justify-center shrink-0" style={{ background: colors.bg }}>
                        <Icon className="w-6 h-6" style={{ color: colors.color }} />
                      </div>
                      <div className="flex-1 min-w-0">
                        <div className="flex items-center gap-2 flex-wrap">
                          <span className="text-base font-semibold">{selected.name}</span>
                          <span className={`text-[10px] px-1.5 py-0.5 rounded font-medium ${badge.classes}`}>{badge.label}</span>
                          <span className="text-[10px] px-1.5 py-0.5 rounded bg-tertiary text-text-secondary">{selected.category_name}</span>
                          <span className={cn('text-[10px] px-1.5 py-0.5 rounded',
                            selected.enabled !== false ? 'bg-success/10 text-success' : 'bg-danger/10 text-danger')}>
                            {selected.enabled !== false ? '已开放' : '已关闭'}
                          </span>
                        </div>
                        <div className="text-xs text-text-secondary mt-1">{selected.description}</div>
                        <div className="text-[10px] text-text-muted mt-1 font-mono">{selected.id} · v{selected.version}</div>
                      </div>
                    </div>
                    {/* 技能级配置 */}
                    <div className="flex items-center gap-6 mt-4 pt-4 border-t border-border/60">
                      <div className="flex items-center gap-2">
                        <label className="text-xs text-text-muted">最低会员等级</label>
                        <select value={selected.min_plan || 'free'}
                          onChange={e => handleUpdateSkill(selected.id, selected.enabled !== false, e.target.value)}
                          className="text-xs px-2 py-1 rounded border border-border bg-card">
                          <option value="free">免费版及以上</option>
                          <option value="pro">专业版及以上</option>
                          <option value="enterprise">企业版</option>
                        </select>
                      </div>
                      <div className="flex items-center gap-2">
                        <label className="text-xs text-text-muted">开放使用</label>
                        <select value={selected.enabled !== false ? 'true' : 'false'}
                          onChange={e => handleUpdateSkill(selected.id, e.target.value === 'true', selected.min_plan || 'free')}
                          className="text-xs px-2 py-1 rounded border border-border bg-card">
                          <option value="true">是</option>
                          <option value="false">否</option>
                        </select>
                      </div>
                    </div>
                  </div>

                  {/* 命令配置 */}
                  <div className="bg-card border border-border rounded-card p-4">
                    <div className="text-sm font-semibold mb-1">命令配置（{selected.commands_meta?.length || 0}）</div>
                    <div className="text-xs text-text-muted mb-4">
                      修改说明/格式/示例后全站生效（前端展示与 Telegram 命令菜单，菜单需在群组命令页重新同步）；留空表示使用系统默认文案。
                      标记为「文本类」的命令可开启富文本模式。
                    </div>
                    {(selected.commands_meta || []).length === 0 ? (
                      <div className="py-6 text-center text-sm text-text-muted">该技能无命令（事件驱动型技能）</div>
                    ) : (
                      <div className="space-y-3">
                        {(selected.commands_meta || []).map(cmd => (
                          <CommandConfigCard key={cmd.name} skillId={selected.id} cmd={cmd} onSaved={fetchData} />
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              );
            }

            // ---- 卡片列表视图 ----
            return (
              <div className="grid grid-cols-4 gap-3">
                {skills.map(s => {
                  const Icon = skillIconMap[s.icon] || Package;
                  const colors = skillIconColors[s.id] || { bg: 'rgba(100,116,139,0.1)', color: 'var(--text-secondary)' };
                  const badge = planBadge[s.min_plan || 'free'] || planBadge.free;
                  const cmdCount = s.commands_meta?.length || 0;
                  const richCount = (s.commands_meta || []).filter(c => c.rich_text).length;
                  return (
                    <div key={s.id} onClick={() => setSelectedSkillId(s.id)}
                      className={cn('bg-card border border-border rounded-card shadow-sm p-4 hover:border-accent hover:shadow-md hover:-translate-y-0.5 transition-all cursor-pointer',
                        s.enabled === false && 'opacity-60')}>
                      <div className="flex items-start justify-between mb-2">
                        <div className="w-9 h-9 rounded-lg flex items-center justify-center" style={{ background: colors.bg }}>
                          <Icon className="w-4.5 h-4.5" style={{ color: colors.color }} />
                        </div>
                        <div className="flex items-center gap-1">
                          <span className={`text-[9px] px-1.5 py-0.5 rounded font-medium ${badge.classes}`}>{badge.label}</span>
                          <span className={cn('text-[9px] px-1.5 py-0.5 rounded font-medium',
                            s.enabled !== false ? 'bg-success/10 text-success' : 'bg-danger/10 text-danger')}>
                            {s.enabled !== false ? '开放' : '关闭'}
                          </span>
                        </div>
                      </div>
                      <div className="text-sm font-semibold mb-1">{s.name}</div>
                      <div className="text-[11px] text-text-secondary mb-2 leading-relaxed line-clamp-2">{s.description}</div>
                      <div className="flex items-center gap-3 text-[10px] text-text-secondary">
                        <span className="flex items-center gap-1"><Zap className="w-3 h-3" />{cmdCount} 个命令</span>
                        {richCount > 0 && <span className="flex items-center gap-1 text-violet"><FileText className="w-3 h-3" />{richCount} 富文本</span>}
                        <span className="px-1.5 py-0.5 rounded bg-tertiary">{s.category_name}</span>
                      </div>
                    </div>
                  );
                })}
              </div>
            );
          })()}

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
