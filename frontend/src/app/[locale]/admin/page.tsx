'use client';

import { Fragment, useEffect, useState } from 'react';
import { useRouter } from '@/i18n/navigation';
import { useTranslations, useLocale } from 'next-intl';
import AppShell from '@/components/layout/AppShell';
import { adminGetUsers, adminUpdateRole, adminUpdatePlan, adminGetStats, adminGetHealth, adminGetAuditLogs, adminGetSettings, adminUpdateSettings, adminGetBots, adminGetOrders, adminGetPaymentConfigs, adminUpdatePaymentConfig, getPlans, adminUpdatePlanFeatures, adminUpdatePlanPrices, adminDeleteUser, adminGetSkills, adminUpdateSkill, adminUpdateSkillCommand, adminUpdateSkillI18n, adminGetNodes, adminCreateNode, adminUpdateNode, adminDeleteNode, adminGetNodeBots, adminGetNode, adminMigrateBot, adminGetWireGuard, adminGetNodeWireGuard, adminAddNodePeer, adminRemoveNodePeer, adminSetDefaultNode, adminReorderNodes, adminGetMonitorAlerts, adminTestMonitorAlert, me } from '@/lib/api';
import type { AdminUserItem, AdminStats, AdminHealth, PlanInfo, PaymentConfig, User, SkillDef, AuditLogItem, CommandMeta, AdminNodeItem, WireGuardStatus, WireGuardPeerStatus, WireGuardClientConfig } from '@/lib/types';
import { PAYMENT_PROVIDERS, type PaymentProvider } from '@/lib/payment';
import { Users, Bot, MessageSquare, Settings, Shield, Crown, Search, CreditCard, ShoppingCart, History, Activity, ArrowLeft, Zap, Package, ShieldCheck, Filter, AlertTriangle, BarChart3, Bell, Lock, FileText, Eye, EyeOff, Info, Waves, Hand, Terminal, Save, CalendarCheck, Server, Copy, CheckCircle2, Loader2, RefreshCw, ArrowRight, Globe, X } from 'lucide-react';
import { cn } from '@/lib/utils';
import api from '@/lib/api';
import { useLocalized } from '@/lib/useLocalized';
import {toast} from '@/components/ToastViewport';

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

// ============ 技能多语言编辑弹窗（#171） ============
function SkillI18nModal({ skill, onSaved, onClose }: { skill: SkillDef; onSaved: () => void; onClose: () => void }) {
  const tr = useTranslations('admin');
  const [name, setName] = useState(skill.name || '');
  const [nameEn, setNameEn] = useState(skill.name_en || '');
  const [description, setDescription] = useState(skill.description || '');
  const [descriptionEn, setDescriptionEn] = useState(skill.description_en || '');
  const [categoryName, setCategoryName] = useState(skill.category_name || '');
  const [categoryNameEn, setCategoryNameEn] = useState(skill.category_name_en || '');
  const [saving, setSaving] = useState(false);
  const [msg, setMsg] = useState('');

  const handleSave = async () => {
    if (!name.trim()) {
      setMsg(tr('skillsTab.i18nRequired'));
      return;
    }
    setSaving(true);
    setMsg('');
    try {
      await adminUpdateSkillI18n(skill.id, {
        name: name.trim(),
        name_en: nameEn.trim(),
        description: description.trim(),
        description_en: descriptionEn.trim(),
        category_name: categoryName.trim(),
        category_name_en: categoryNameEn.trim(),
      });
      setMsg(tr('skillsTab.i18nSaved'));
      onSaved();
      setTimeout(() => onClose(), 1000);
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string } } };
      setMsg(e?.response?.data?.error || tr('skillsTab.i18nRequired'));
    }
    setSaving(false);
  };

  const fieldCls = 'w-full px-2 py-1.5 text-xs rounded border border-border bg-tertiary focus:outline-none focus:border-accent';

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" onClick={onClose}>
      <div
        className="bg-card border border-border rounded-card shadow-lg w-full max-w-lg max-h-[85vh] overflow-y-auto p-5"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between mb-4">
          <h3 className="text-base font-semibold">{tr('skillsTab.i18nTitle')}</h3>
          <button onClick={onClose} className="text-text-muted hover:text-text-secondary"><X className="w-4 h-4" /></button>
        </div>
        <div className="space-y-3">
          <div>
            <label className="text-xs font-medium block mb-1">{tr('skillsTab.i18nNameZh')} <span className="text-danger">*</span></label>
            <input value={name} onChange={(e) => setName(e.target.value)} className={fieldCls} />
          </div>
          <div>
            <label className="text-xs font-medium block mb-1">{tr('skillsTab.i18nNameEn')}</label>
            <input value={nameEn} onChange={(e) => setNameEn(e.target.value)} className={fieldCls} />
          </div>
          <div>
            <label className="text-xs font-medium block mb-1">{tr('skillsTab.i18nDescZh')}</label>
            <textarea value={description} onChange={(e) => setDescription(e.target.value)} rows={3} className={fieldCls} />
          </div>
          <div>
            <label className="text-xs font-medium block mb-1">{tr('skillsTab.i18nDescEn')}</label>
            <textarea value={descriptionEn} onChange={(e) => setDescriptionEn(e.target.value)} rows={3} className={fieldCls} />
          </div>
          <div>
            <label className="text-xs font-medium block mb-1">{tr('skillsTab.i18nCatZh')}</label>
            <input value={categoryName} onChange={(e) => setCategoryName(e.target.value)} className={fieldCls} />
          </div>
          <div>
            <label className="text-xs font-medium block mb-1">{tr('skillsTab.i18nCatEn')}</label>
            <input value={categoryNameEn} onChange={(e) => setCategoryNameEn(e.target.value)} className={fieldCls} />
          </div>
        </div>
        {msg && (
          <div className={cn('text-xs mt-3', msg === tr('skillsTab.i18nSaved') ? 'text-success' : 'text-danger')}>{msg}</div>
        )}
        <div className="flex justify-end gap-2 mt-4">
          <button onClick={onClose} className="px-3 py-1.5 rounded-lg text-xs font-medium bg-tertiary text-text-secondary hover:bg-hover">
            {tr('skillsTab.i18nClose')}
          </button>
          <button onClick={handleSave} disabled={saving}
            className="flex items-center gap-1 px-3 py-1.5 rounded-lg text-xs font-medium text-white bg-accent hover:bg-accent-hover disabled:opacity-50">
            {saving ? tr('skillsTab.i18nSaving') : tr('skillsTab.i18nSave')}
          </button>
        </div>
      </div>
    </div>
  );
}

// ============ 命令配置卡片 ============
function CommandConfigCard({ skillId, cmd, onSaved }: { skillId: string; cmd: CommandMeta; onSaved: () => void }) {
  const tr = useTranslations('admin');
  const [description, setDescription] = useState(cmd.description || '');
  const [descriptionEn, setDescriptionEn] = useState(cmd.description_en || '');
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
        description_en: descriptionEn,
        usage,
        examples: examples.split('\n').map(s => s.trim()).filter(Boolean),
        rich_text: richText,
      });
      setMsg(tr('cmd.saved'));
      onSaved();
      setTimeout(() => setMsg(''), 2000);
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string } } };
      setMsg(e?.response?.data?.error || tr('cmd.saveFailed'));
    }
    setSaving(false);
  };

  return (
    <div className="border border-border rounded-lg p-4 bg-tertiary/20">
      <div className="flex items-center justify-between mb-3">
        <div className="flex items-center gap-2 flex-wrap">
          <span className="text-sm font-mono font-semibold text-accent">/{cmd.name}</span>
          {cmd.admin_only && <span className="text-[10px] px-1.5 py-0.5 rounded bg-warning/10 text-warning">{tr('cmd.badgeAdmin')}</span>}
          {cmd.multi_instance && <span className="text-[10px] px-1.5 py-0.5 rounded bg-telegram/10 text-telegram">{tr('cmd.badgeMulti')}</span>}
          {cmd.text_content && <span className="text-[10px] px-1.5 py-0.5 rounded bg-violet/10 text-violet">{tr('cmd.badgeText')}</span>}
        </div>
        <div className="flex items-center gap-2">
          {msg && <span className={cn('text-xs', msg === tr('cmd.saved') ? 'text-success' : 'text-danger')}>{msg}</span>}
          <button onClick={handleSave} disabled={saving}
            className="flex items-center gap-1 px-3 py-1.5 rounded-lg text-xs font-medium text-white bg-accent hover:bg-accent-hover disabled:opacity-50">
            <Save className="w-3 h-3" />{saving ? tr('cmd.saving') : tr('cmd.save')}
          </button>
        </div>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <div>
          <label className="text-[11px] text-text-muted block mb-1">{tr('cmd.descLabel')}</label>
          <input value={description} onChange={e => setDescription(e.target.value)}
            className="w-full px-2 py-1.5 text-xs rounded border border-border bg-card focus:outline-none focus:border-accent" />
        </div>
        <div>
          <label className="text-[11px] text-text-muted block mb-1">{tr('cmd.descEnLabel')}</label>
          <input value={descriptionEn} onChange={e => setDescriptionEn(e.target.value)}
            placeholder={tr('cmd.descEnPlaceholder')}
            className="w-full px-2 py-1.5 text-xs rounded border border-border bg-card focus:outline-none focus:border-accent" />
        </div>
        <div>
          <label className="text-[11px] text-text-muted block mb-1">{tr('cmd.usageLabel')}</label>
          <input value={usage} onChange={e => setUsage(e.target.value)} placeholder={tr('cmd.leaveEmpty')}
            className="w-full px-2 py-1.5 text-xs rounded border border-border bg-card focus:outline-none focus:border-accent font-mono" />
        </div>
        <div className={cn(cmd.text_content ? 'col-span-1' : 'col-span-2')}>
          <label className="text-[11px] text-text-muted block mb-1">{tr('cmd.examplesLabel')}</label>
          <textarea value={examples} onChange={e => setExamples(e.target.value)} rows={3} placeholder={tr('cmd.leaveEmpty')}
            className="w-full px-2 py-1.5 text-xs rounded border border-border bg-card focus:outline-none focus:border-accent font-mono" />
        </div>
        <div>
          <label className="text-[11px] text-text-muted block mb-1">{tr('cmd.richLabel')}</label>
          <label className="flex items-start gap-2 p-2.5 rounded-lg border border-border bg-card cursor-pointer select-none">
            <input type="checkbox" checked={richText} onChange={e => setRichText(e.target.checked)} className="accent-accent mt-0.5" />
            <span className="text-xs leading-relaxed">
              <span className="font-medium">{tr('cmd.richToggle')}</span>
              <span className="block text-[10px] text-text-muted mt-0.5">
                {tr('cmd.richHint')}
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
  const tr = useTranslations('admin');
  const tp = useTranslations('payment');
  const [enabled, setEnabled] = useState(initialEnabled);
  const [config, setConfig] = useState<Record<string, string>>(initialConfig || {});
  const [showSecret, setShowSecret] = useState<Record<string, boolean>>({});
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [expanded, setExpanded] = useState(false);

  const missingRequired = provider.fields
    .filter((f) => f.required && !(config[f.key] || '').trim())
    .map((f) => tp(`field.${provider.channel}.${f.key}.label`));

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
      /* Errors are surfaced by the global handler */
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
            <span className="text-sm font-semibold">{tp(`channel.${provider.channel}`)}</span>
            <span className={cn('text-[10px] px-1.5 py-0.5 rounded', enabled ? 'bg-success/10 text-success' : 'bg-tertiary text-text-muted')}>
              {enabled ? tr('pay.enabled') : tr('pay.disabled')}
            </span>
          </div>
          <div className="text-xs text-text-muted mt-1">{tp(`desc.${provider.channel}`)}</div>
        </div>
        <label className="flex items-center gap-2 cursor-pointer shrink-0">
          <span className="text-xs text-text-muted">{tr('pay.enable')}</span>
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => { setEnabled(e.target.checked); setSaved(false); }}
            className="accent-accent"
          />
        </label>
      </div>

      {missingRequired.length > 0 && (
        <div className="mb-3 text-[11px] text-warning">{tr('pay.missingRequired', { fields: missingRequired.join(tr('pay.sep')) })}</div>
      )}

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        {provider.fields.map((f) => (
          <div key={f.key}>
            <div className="flex items-center justify-between">
              <label className="text-[11px] text-text-secondary">
                {tp(`field.${provider.channel}.${f.key}.label`)}{f.required && <span className="text-danger"> *</span>}
              </label>
              {f.secret && (
                <button
                  type="button"
                  onClick={() => setShowSecret((s) => ({ ...s, [f.key]: !s[f.key] }))}
                  className="text-[10px] text-text-muted hover:text-accent flex items-center gap-0.5"
                >
                  {showSecret[f.key] ? <EyeOff className="w-3 h-3" /> : <Eye className="w-3 h-3" />}
                  {showSecret[f.key] ? tr('pay.hide') : tr('pay.show')}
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
            {f.hint && <div className="text-[10px] text-text-muted mt-0.5 leading-snug">{tp(`field.${provider.channel}.${f.key}.hint`)}</div>}
          </div>
        ))}
      </div>

      <div className="flex items-center justify-between mt-4">
        <button
          type="button"
          onClick={() => setExpanded((e) => !e)}
          className="text-xs text-accent hover:underline flex items-center gap-1"
        >
          <Info className="w-3.5 h-3.5" />{expanded ? tr('pay.collapseHelp') : tr('pay.expandHelp')}
        </button>
        <button
          type="button"
          onClick={save}
          disabled={saving}
          className="px-4 py-1.5 rounded-lg text-xs font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50 flex items-center gap-1"
        >
          <Save className="w-3.5 h-3.5" />{saving ? tr('cmd.saving') : tr('pay.saveConfig')}
        </button>
      </div>

      {saved && <div className="text-[11px] text-success mt-2">{'\u2705 ' + tr('cmd.saved')}</div>}

      {expanded && (
        <div className="mt-3 p-3 rounded-lg bg-tertiary text-[11px] text-text-secondary leading-relaxed space-y-1">
          <div><strong className="text-text-primary">{tr('pay.fieldHelp')}</strong></div>
          {provider.fields.map((f) => (
            <div key={f.key}>
              • <span className="font-mono text-text-primary">{f.key}</span>{tr('pay.colon')}{tp(`field.${provider.channel}.${f.key}.label`)}
              {f.required ? tr('pay.requiredMark') : ''}{f.hint ? ` — ${tp(`field.${provider.channel}.${f.key}.hint`)}` : ''}
            </div>
          ))}
          <div className="pt-1"><strong className="text-text-primary">{tr('pay.callback')}</strong>{tp(`callbackHint.${provider.channel}`)}</div>
          <div>{tr('pay.callbackUrl')}<code className="font-mono">/api/payment/callback/{provider.channel}</code></div>
        </div>
      )}
    </div>
  );
}

// ============ 迁移 Bot 行组件 ============
function MigrateAwayRow({ bot, targets, onMigrate }: { bot: any; targets: AdminNodeItem[]; onMigrate: (botId: string, target: string) => void }) {
  const tr = useTranslations('admin');
  const [target, setTarget] = useState('');
  // targets 可能异步加载；就绪后默认选中第一个「非当前节点」的有效目标，
  // 避免误发 '' 或 'local' 触发后端 no-op（old==req.NodeID 提前返回，迁移其实没发生）
  useEffect(() => {
    const opts = (targets || []).filter((nd) => nd.id !== bot.node_id);
    if (!target && opts.length) setTarget(opts[0].id);
  }, [target, targets, bot.node_id]);
  const options = (targets || []).filter((nd) => nd.id !== bot.node_id);
  const disabled = !target || target === bot.node_id;
  return (
    <div className="flex items-center gap-2 text-xs">
      <span className="font-mono">@{bot.username || bot.id}</span>
      <span className="text-text-muted flex-1 truncate">· {bot.status} · {bot.process_status}</span>
      <select value={target} onChange={(e) => setTarget(e.target.value)}
        disabled={options.length === 0}
        className="text-xs px-2 py-1 rounded border border-border bg-tertiary focus:outline-none focus:border-accent max-w-[140px]">
        {options.map((nd) => (
          <option key={nd.id} value={nd.id}>{nd.id === 'local' ? tr('nodes.controlPlaneLocal') : (nd.name || nd.id)}</option>
        ))}
      </select>
      <button onClick={() => onMigrate(bot.id, target)} disabled={disabled} className="text-xs text-warning hover:underline whitespace-nowrap disabled:opacity-40 disabled:no-underline">{tr('nodes.migrateAway')}</button>
    </div>
  );
}

function MigrateToRow({ bot, onMigrate }: { bot: any; onMigrate: (botId: string) => void }) {
  const tr = useTranslations('admin');
  return (
    <div className="flex items-center gap-2 text-xs">
      <span className="font-mono">@{bot.username || bot.id}</span>
      <span className="text-text-muted flex-1 truncate">· {bot.status}</span>
      <button onClick={() => onMigrate(bot.id)} className="text-xs text-accent hover:underline whitespace-nowrap">{tr('nodes.migrateHere')}</button>
    </div>
  );
}

export default function AdminPage() {
  const tr = useTranslations('admin');
  const tc = useTranslations('common');
  const locale = useLocale();
  const L = useLocalized();
  const router = useRouter();
  const [tab, setTab] = useState<'overview' | 'health' | 'users' | 'bots' | 'settings' | 'webhook' | 'plans' | 'payment' | 'orders' | 'skills' | 'audit' | 'nodes' | 'monitor' | 'marketplace'>('overview');
	const [marketplacePackages,setMarketplacePackages]=useState<Array<{id:string;slug:string;version:string;status:string;artifact_sha256:string;scan_report?:{safe?:boolean;findings?:string[]}}>>([]);
	const loadMarketplace=()=>api.get('/marketplace/packages/review').then(r=>setMarketplacePackages(Array.isArray(r.data)?r.data:[]));
	const reviewPackage=async(id:string,status:'approved'|'rejected')=>{await api.put(`/marketplace/packages/${id}/review`,{status});await loadMarketplace();};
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
  const [showI18n, setShowI18n] = useState(false);
  const [auditLogs, setAuditLogs] = useState<AuditLogItem[]>([]);
  const [nodes, setNodes] = useState<AdminNodeItem[]>([]);
  const [wizard, setWizard] = useState<{
    step: 1 | 2;
    name: string;
    capacity: number;
    wireguard: boolean;
    token: string;
    nodeId: string;
    node: AdminNodeItem | null;
    status: 'idle' | 'creating' | 'waiting' | 'online' | 'error';
  } | null>(null);
  const [migrateNode, setMigrateNode] = useState<AdminNodeItem | null>(null);
  const [migrateOnNode, setMigrateOnNode] = useState<any[]>([]);
  const [migrateLoading, setMigrateLoading] = useState(false);
  const [migrateMsg, setMigrateMsg] = useState('');
  const [migrateErr, setMigrateErr] = useState(false);
  const [editing, setEditing] = useState<AdminNodeItem | null>(null);
  const [editForm, setEditForm] = useState({ name: '', capacity: 50, address: '' });
  const [expanded, setExpanded] = useState<string | null>(null);
  const [nodeBots, setNodeBots] = useState<Record<string, any[]>>({});
  const [nodeMsg, setNodeMsg] = useState('');
  const [nodeErr, setNodeErr] = useState(false);

  // WireGuard 控制面状态 + 节点级 WG 配置
  const [wgStatus, setWgStatus] = useState<WireGuardStatus | null>(null);
  const [wgLoading, setWgLoading] = useState(false);
  const [wgNode, setWgNode] = useState<AdminNodeItem | null>(null);
  const [wgNodeDetail, setWgNodeDetail] = useState<{ config: WireGuardClientConfig | null; status: WireGuardPeerStatus | null } | null>(null);
  const [wgAddForm, setWgAddForm] = useState({ node_id: '', public_key: '', endpoint: '', node_ip: '' });
  const [wgMsg, setWgMsg] = useState('');
  const [wgErr, setWgErr] = useState(false);

  // 监控与告警
  const [monitorAlerts, setMonitorAlerts] = useState<any>({ dead_nodes: [], down_bots: [], alerts: [] });
  const [monitorLoading, setMonitorLoading] = useState(false);
  const [monitorMsg, setMonitorMsg] = useState('');
  const [monitorTesting, setMonitorTesting] = useState(false);

  const loadWireGuard = async () => {
    setWgLoading(true);
    try {
      const st = await adminGetWireGuard();
      setWgStatus(st as WireGuardStatus);
    } catch { setWgStatus(null); } finally { setWgLoading(false); }
  };
  const openWgNode = async (n: AdminNodeItem) => {
    setWgNode(n);
    setWgNodeDetail(null);
    setWgMsg(''); setWgErr(false);
    try {
      const d = await adminGetNodeWireGuard(n.id);
      setWgNodeDetail(d);
    } catch { setWgNodeDetail(null); }
  };
  const addWgPeer = async () => {
    if (!wgAddForm.node_id || !wgAddForm.public_key) { setWgErr(true); setWgMsg(tr('msg.wgNeedNodeKey')); return; }
    setWgMsg(''); setWgErr(false);
    try {
      const d = await adminAddNodePeer(wgAddForm.node_id, { public_key: wgAddForm.public_key, endpoint: wgAddForm.endpoint, node_ip: wgAddForm.node_ip });
      setWgErr(false); setWgMsg(tr('msg.wgPeerAdded'));
      setWgAddForm({ node_id: '', public_key: '', endpoint: '', node_ip: '' });
      loadWireGuard();
      fetchData();
      if (wgNode) setWgNodeDetail(d);
    } catch (e: unknown) {
      const err = e as { response?: { data?: { error?: string } } };
      setWgErr(true); setWgMsg(err?.response?.data?.error || tr('msg.wgAddFailed'));
    }
  };
  const removeWgPeer = async (id: string) => {
    setWgMsg(''); setWgErr(false);
    try {
      await adminRemoveNodePeer(id);
      setWgErr(false); setWgMsg(tr('msg.wgPeerRemoved'));
      if (wgNode && wgNode.id === id) { setWgNode(null); setWgNodeDetail(null); }
      loadWireGuard();
      fetchData();
    } catch { setWgErr(true); setWgMsg(tr('msg.wgRemoveFailed')); }
  };

  // 控制面公网地址（用于生成节点安装命令；Agent 运行在远程机器，需用浏览器访问的站点域名）
  const apiBase = typeof window !== 'undefined' ? window.location.origin : 'https://www.telegrambothub.com';
  const copyText = (text: string) => {
    if (typeof navigator !== 'undefined' && navigator.clipboard) {
      navigator.clipboard.writeText(text).catch(() => {});
    }
  };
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
      adminGetNodes().catch(() => []),
    ])
      .then(([u, s, set, b, h, o, audit, pm, pl, sk, nd]) => {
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
        setNodes(nd as AdminNodeItem[]);
      })
      .catch(() => setError(tr('msg.loadFailedAdmin')))
      .finally(() => setLoading(false));
  };

  // 节点相关操作
  const openWizard = () => {
    setWizard({ step: 1, name: tr('msg.defaultNodeName'), capacity: 50, wireguard: false, token: '', nodeId: '', node: null, status: 'idle' });
  };
  const createNodeStep = async () => {
    if (!wizard) return;
    setWizard({ ...wizard, status: 'creating' });
    try {
      const res = await adminCreateNode(wizard.name.trim() || tr('msg.defaultNodeName'), wizard.capacity || 50, wizard.wireguard);
      setWizard({ step: 2, name: wizard.name, capacity: wizard.capacity, wireguard: wizard.wireguard, token: (res as any).token, nodeId: (res as any).node?.id || '', node: (res as any).node || null, status: 'waiting' });
      fetchData();
    } catch {
      if (wizard) setWizard({ ...wizard, status: 'error' });
    }
  };
  const closeWizard = () => setWizard(null);
  const finishWizard = () => { setWizard(null); fetchData(); };
  const pollNodeOnce = async () => {
    if (!wizard || !wizard.nodeId) return;
    try {
      const n = await adminGetNode(wizard.nodeId);
      setWizard((w) => (w ? { ...w, node: n as AdminNodeItem, status: (n as any).status === 'online' ? 'online' : 'waiting' } : w));
    } catch { /* ignore */ }
  };
  const openMigrate = async (n: AdminNodeItem) => {
    setMigrateNode(n);
    setMigrateMsg(''); setMigrateErr(false);
    setMigrateLoading(true);
    try {
      const onNode = await adminGetNodeBots(n.id);
      setMigrateOnNode(onNode || []);
    } catch {
      setMigrateOnNode([]);
    } finally {
      setMigrateLoading(false);
    }
  };
  const doMigrate = async (botId: string, targetNodeId: string) => {
    setMigrateMsg(''); setMigrateErr(false);
    try {
      await adminMigrateBot(botId, targetNodeId);
      setMigrateErr(false); setMigrateMsg(tr('msg.migrateDispatched'));
      if (migrateNode) {
        const onNode = await adminGetNodeBots(migrateNode.id);
        setMigrateOnNode(onNode || []);
      }
      fetchData();
    } catch (e: unknown) {
      const err = e as { response?: { data?: { error?: string } } };
      setMigrateErr(true); setMigrateMsg(err?.response?.data?.error || tr('msg.migrateFailed'));
    }
  };
  const handleDrainNode = async (n: AdminNodeItem) => {
	try { await adminUpdateNode(n.id, { draining: n.status !== 'draining' }); fetchData(); } catch { toast(tr('msg.opFailed'),{kind:'error'}); }
  };
  const handleDeleteNode = async (n: AdminNodeItem) => {
    if (!confirm(tr('msg.revokeConfirm', { name: n.name }))) return;
	try { await adminDeleteNode(n.id); fetchData(); } catch { toast(tr('msg.revokeFailed'),{kind:'error'}); }
  };
  // 部署顺序编排：设置默认子节点
  const handleSetDefaultNode = async (n: AdminNodeItem) => {
    setNodeMsg(''); setNodeErr(false);
    try {
      await adminSetDefaultNode(n.id);
      setNodeErr(false); setNodeMsg(tr('msg.setDefaultOk', { name: n.name }));
      fetchData();
    } catch (e: unknown) {
      const err = e as { response?: { data?: { error?: string } } };
      setNodeErr(true); setNodeMsg(err?.response?.data?.error || tr('msg.setDefaultFailed'));
    }
  };
  // 部署顺序编排：上移/下移子节点（仅作用于子节点，控制面 local 不参与排序）
  const handleReorderNode = async (n: AdminNodeItem, dir: 'up' | 'down') => {
    setNodeMsg(''); setNodeErr(false);
    const childs = (nodes as AdminNodeItem[]).filter((x) => x.id !== 'local');
    const idx = childs.findIndex((x) => x.id === n.id);
    if (idx < 0) return;
    if (dir === 'up' && idx === 0) return;
    if (dir === 'down' && idx === childs.length - 1) return;
    const next = [...childs];
    const swapWith = dir === 'up' ? idx - 1 : idx + 1;
    [next[idx], next[swapWith]] = [next[swapWith], next[idx]];
    try {
      await adminReorderNodes(next.map((x) => x.id));
      setNodeErr(false); setNodeMsg(tr('msg.orderUpdated'));
      fetchData();
    } catch (e: unknown) {
      const err = e as { response?: { data?: { error?: string } } };
      setNodeErr(true); setNodeMsg(err?.response?.data?.error || tr('msg.orderFailed'));
    }
  };
  const formatMB = (mb: number) => {
    if (mb >= 1024) return (mb / 1024).toFixed(1) + ' GB';
    return mb + ' MB';
  };
  const formatBytes = (b: number) => {
    if (!b || b <= 0) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.min(units.length - 1, Math.floor(Math.log(b) / Math.log(1024)));
    return (b / Math.pow(1024, i)).toFixed(i === 0 ? 0 : 1) + ' ' + units[i];
  };
  const openEdit = (n: AdminNodeItem) => {
    setEditForm({ name: n.name, capacity: n.capacity, address: n.address || '' });
    setEditing(n);
  };
  const handleSaveEdit = async () => {
    if (!editing) return;
    const capacity = parseInt(String(editForm.capacity)) || editing.capacity;
    try {
      await adminUpdateNode(editing.id, {
        name: editForm.name.trim() || editing.name,
        capacity,
        address: editForm.address.trim(),
        draining: editing.status === 'draining',
      });
      setEditing(null);
      fetchData();
	} catch { toast(tr('msg.saveFailed'),{kind:'error'}); }
  };
  const toggleDetail = async (n: AdminNodeItem) => {
    if (expanded === n.id) { setExpanded(null); return; }
    setExpanded(n.id);
    if (!nodeBots[n.id]) {
      try {
        const bs = await adminGetNodeBots(n.id);
        setNodeBots((prev) => ({ ...prev, [n.id]: bs }));
      } catch { /* ignore */ }
    }
  };
  const timeAgo = (iso?: string) => {
    if (!iso) return '-';
    const diff = Math.floor((Date.now() - new Date(iso).getTime()) / 1000);
    if (diff < 0) return tr('time.justNow');
    if (diff < 60) return tr('time.secAgo', { n: diff });
    if (diff < 3600) return tr('time.minAgo', { n: Math.floor(diff / 60) });
    return tr('time.hourAgo', { n: Math.floor(diff / 3600) });
  };
  const heartbeatStale = (iso?: string) => {
    if (!iso) return true;
    return (Date.now() - new Date(iso).getTime()) / 1000 > 45;
  };

  useEffect(() => {
    me().then((u: User) => {
      if (u.role !== 'admin') {
        setError(tr('msg.noPermission'));
        setLoading(false);
      } else {
        fetchData();
      }
    }).catch(() => {
      setError(tr('msg.pleaseLogin'));
      setLoading(false);
    });
  }, []);

  // 引导式添加节点：步骤 2 轮询节点上线状态
  useEffect(() => {
    if (!wizard || wizard.step !== 2 || wizard.status === 'online') return;
    const t = setInterval(pollNodeOnce, 2000);
    return () => clearInterval(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [wizard?.step, wizard?.nodeId, wizard?.status]);

  // 进入节点管理页时拉取 WireGuard 控制面状态；进入监控告警页时拉取监控数据
  useEffect(() => {
    if (tab === 'nodes') loadWireGuard();
    if (tab === 'monitor') loadMonitor();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab]);

  const handleRoleChange = async (userId: string, role: string) => {
    try { await adminUpdateRole(userId, role); fetchData(); } catch {}
  };
  const handlePlanChange = async (userId: string, plan: string) => {
    let expiresAt: string | undefined;
    if (plan !== 'free') {
      const def = new Date(Date.now() + 30 * 86400000).toISOString().slice(0, 10);
      const input = prompt(tr('msg.expiryPrompt'), def);
      if (input === null) { fetchData(); return; } // 取消操作
      const trimmed = input.trim();
      if (trimmed) {
		if (!/^\d{4}-\d{2}-\d{2}$/.test(trimmed)) { toast(tr('msg.invalidDate'),{kind:'error'}); fetchData(); return; }
        expiresAt = trimmed + 'T23:59:59+08:00';
      }
    }
    try { await adminUpdatePlan(userId, plan, expiresAt); fetchData(); } catch {}
  };
  const handleDeleteUser = async (userId: string, userName: string) => {
    if (!confirm(tr('msg.deleteUserConfirm', { name: userName }))) return;
	try { await adminDeleteUser(userId); fetchData(); } catch { toast(tr('msg.deleteFailed'),{kind:'error'}); }
  };
  const handleSaveSettings = async () => {
    const arr = Object.entries(settings).map(([key, value]) => ({ key, value }));
	try { await adminUpdateSettings(arr); toast(tr('msg.settingsSaved'),{kind:'success'}); } catch { toast(tr('msg.saveFailed'),{kind:'error'}); }
  };

  // 监控与告警
  const setMonitorSetting = (key: string, value: string) =>
    setSettings((prev) => ({ ...prev, [key]: value }));
  const loadMonitor = async () => {
    setMonitorLoading(true);
    try {
      const d = await adminGetMonitorAlerts();
      setMonitorAlerts(d || { dead_nodes: [], down_bots: [], alerts: [] });
    } catch {
      /* ignore */
    } finally {
      setMonitorLoading(false);
    }
  };
  const saveMonitor = async () => {
    setMonitorMsg('');
    try {
      await adminUpdateSettings(Object.entries(settings).map(([key, value]) => ({ key, value })));
      setMonitorMsg(tr('msg.monitorSaved'));
      loadMonitor();
    } catch {
      setMonitorMsg(tr('msg.saveFailed'));
    }
  };
  const testMonitor = async () => {
    setMonitorTesting(true);
    setMonitorMsg('');
    try {
      const r = await adminTestMonitorAlert();
      setMonitorMsg(tr('msg.testSent', { msg: r?.message || JSON.stringify(r) }));
    } catch (e: unknown) {
      const err = e as { response?: { data?: { error?: string } } };
      setMonitorMsg(tr('msg.testFailed', { msg: err?.response?.data?.error || tr('msg.unknownError') }));
    } finally {
      setMonitorTesting(false);
    }
  };
  const handlePlanFeatureChange = (plan: string, key: string, value: string) => {
    setPlans(prev => prev.map(p => p.plan === plan ? { ...p, features: { ...p.features, [key]: value } } : p));
  };
  const handleSavePlans = async () => {
    const features = plans.flatMap(p => Object.entries(p.features).filter(([key]) => !key.startsWith('price_') && key !== 'currency').map(([feature_key, feature_value]) => ({
      plan: p.plan,
      feature_key,
      feature_value,
    })));
    const prices = plans.flatMap(p => (['monthly', 'yearly'] as const).map(period => ({
      plan: p.plan, period, currency: p.features.currency || 'CNY',
      amount: Number(p.features[`price_${period}`] || 0), active: true,
    })));
	try { await Promise.all([adminUpdatePlanFeatures(features), adminUpdatePlanPrices(prices)]); toast(tr('msg.plansSaved'),{kind:'success'}); fetchData(); } catch { toast(tr('msg.saveFailed'),{kind:'error'}); }
  };
  const handleUpdateSkill = async (skillId: string, enabled: boolean, minPlan?: string) => {
	try { await adminUpdateSkill(skillId, enabled, minPlan); fetchData(); } catch { toast(tr('msg.updateFailed'),{kind:'error'}); }
  };

  const planLabel = (plan: string) => ({ free: tr('plan.free'), pro: tr('plan.pro'), enterprise: tr('plan.enterprise') }[plan] || plan);

  // 会员方案配置项元数据：分组 + 类型（quota 支持 -1 不限）
  type FeatureMeta = { key: string; label: string; group: string; type: 'price' | 'quota' | 'select'; hint?: string };
  const FEATURE_META: FeatureMeta[] = [
    { key: 'price_monthly', label: tr('feature.label.price_monthly'), group: tr('feature.group.pricing'), type: 'price' },
    { key: 'price_yearly', label: tr('feature.label.price_yearly'), group: tr('feature.group.pricing'), type: 'price' },
    { key: 'max_bots', label: tr('feature.label.max_bots'), group: tr('feature.group.baseQuota'), type: 'quota' },
    { key: 'max_chats', label: tr('feature.label.max_chats'), group: tr('feature.group.baseQuota'), type: 'quota' },
    { key: 'max_scheduled_messages', label: tr('feature.label.max_scheduled_messages'), group: tr('feature.group.scheduledQuota'), type: 'quota', hint: tr('feature.hint.max_scheduled_messages') },
    { key: 'max_daily_scheduled_sends', label: tr('feature.label.max_daily_scheduled_sends'), group: tr('feature.group.scheduledQuota'), type: 'quota', hint: tr('feature.hint.max_daily_scheduled_sends') },
    { key: 'ai_assistant', label: tr('feature.label.ai_assistant'), group: tr('feature.group.ai'), type: 'select' },
  ];
  const featureLabel = (key: string) => FEATURE_META.find(m => m.key === key)?.label || key;

  // 监控开关读取：settings 中存字符串 'true'/'false'，未设置视为开启
  const mBool = (k: string) => settings[k] !== 'false';

  const filteredUsers = search
    ? users.filter(u => u.email.includes(search) || u.name.includes(search))
    : users;

  return (
    <AppShell title={tr('title')} subtitle={tr('subtitle')}>
      {error ? (
        <div className="bg-danger/10 text-danger p-4 rounded-lg text-sm">{error}</div>
      ) : loading ? (
        <div className="text-sm text-text-muted">{tc('loading')}</div>
      ) : (
        <div className="space-y-4">
          {/* Tabs */}
          <div className="flex gap-2">
            {[
              { key: 'overview', icon: MessageSquare },
              { key: 'health', icon: Activity },
              { key: 'users', icon: Users },
              { key: 'bots', icon: Bot },
              { key: 'plans', icon: Crown },
              { key: 'orders', icon: ShoppingCart },
              { key: 'payment', icon: CreditCard },
              { key: 'settings', icon: Settings },
              { key: 'webhook', icon: Activity },
              { key: 'skills', icon: Shield },
              { key: 'nodes', icon: Server },
              { key: 'monitor', icon: Bell },
              { key: 'audit', icon: History },
			  { key: 'marketplace', icon: Package },
            ].map(t => (
              <button key={t.key} onClick={() => setTab(t.key as typeof tab)}
                className={cn('flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-colors',
                  tab === t.key ? 'bg-accent text-white' : 'bg-tertiary text-text-secondary hover:bg-hover')}>
                <t.icon className="w-3.5 h-3.5" />{t.key === 'marketplace' ? 'Plugin review' : tr(`tabs.${t.key}`)}
              </button>
            ))}
          </div>

		  {tab === 'marketplace' && (
			<div className="bg-card border border-border rounded-card p-4"><div className="flex justify-between mb-3"><div><div className="font-semibold">Plugin review</div><div className="text-xs text-text-muted">Signed and statically scanned quarantine packages</div></div><button onClick={loadMarketplace} className="px-3 py-1.5 rounded bg-tertiary text-xs">Refresh</button></div><div className="space-y-2">{marketplacePackages.map(p=><div key={p.id} className="border border-border rounded p-3 flex justify-between gap-3"><div><div className="font-medium">{p.slug} <span className="text-text-muted">v{p.version}</span></div><div className="text-xs text-text-muted font-mono">{p.artifact_sha256}</div><div className="text-xs">Status: {p.status} · Scan: {p.scan_report?.safe ? 'safe' : 'review'}</div></div><div className="flex gap-2"><button onClick={()=>reviewPackage(p.id,'approved')} className="px-3 py-1 rounded bg-success text-white text-xs">Approve</button><button onClick={()=>reviewPackage(p.id,'rejected')} className="px-3 py-1 rounded bg-danger text-white text-xs">Reject</button></div></div>)}</div></div>
		  )}

          {/* Overview */}
          {tab === 'overview' && stats && (
            <div className="grid grid-cols-4 gap-4">
              {[
                { key: 'totalUsers', value: stats.total_users, icon: Users, color: 'var(--accent)' },
                { key: 'totalBots', value: stats.total_bots, icon: Bot, color: 'var(--telegram)' },
                { key: 'totalChats', value: stats.total_chats, icon: MessageSquare, color: 'var(--success)' },
                { key: 'totalMessages', value: stats.total_messages, icon: MessageSquare, color: 'var(--violet)' },
                { key: 'activeBots', value: stats.active_bots, icon: Bot, color: 'var(--success)' },
                { key: 'activeUsers', value: stats.active_users, icon: Users, color: 'var(--warning)' },
                { key: 'freeUsers', value: stats.free_users, icon: Shield, color: 'var(--text-secondary)' },
                { key: 'paidUsers', value: stats.pro_users + stats.enterprise_users, icon: Crown, color: 'var(--warning)' },
              ].map(s => (
                <div key={s.key} className="bg-card border border-border rounded-card p-4">
                  <s.icon className="w-5 h-5 mb-2" style={{ color: s.color }} />
                  <div className="text-2xl font-bold">{s.value}</div>
                  <div className="text-xs text-text-muted">{tr(`stats.${s.key}`)}</div>
                </div>
              ))}
            </div>
          )}

          {tab === 'health' && health && (
            <div className="grid grid-cols-3 gap-4">
              {[
                { label: tr('health.database'), value: health.database.status, detail: tr('health.connections', { n: health.database.open_connections }) },
                { label: 'Redis', value: health.redis.status, detail: tr('health.cacheAndLimit') },
                { label: 'Worker', value: `${health.bots.online_workers}/${health.bots.active}`, detail: tr('health.onlineActive') },
                { label: tr('health.registration'), value: health.settings.registration_enabled ? tr('health.open') : tr('health.closed'), detail: 'auth/register' },
                { label: 'Webhook', value: health.settings.webhook_enabled ? tr('health.on') : 'Long Polling', detail: health.settings.webhook_domain || '-' },
                { label: tr('health.errorBots'), value: String(health.bots.error), detail: tr('health.paused', { n: health.bots.paused }) },
              ].map(item => (
                <div key={item.label} className="bg-card border border-border rounded-card p-4">
                  <div className="text-xs text-text-muted">{item.label}</div>
                  <div className="mt-2 text-xl font-semibold">{item.value}</div>
                  <div className="mt-1 text-xs text-text-secondary">{item.detail}</div>
                </div>
              ))}
              <div className="col-span-3 bg-card border border-border rounded-card p-4">
                <div className="text-sm font-semibold mb-2">{tr('health.runtimeTitle')}</div>
                <div className="grid grid-cols-5 gap-3 text-sm">
                  <div>{tr('health.botTotal')}{health.bots.total}</div>
                  <div>{tr('health.botActive')}{health.bots.active}</div>
                  <div>{tr('health.botPaused')}{health.bots.paused}</div>
                  <div>{tr('health.botError')}{health.bots.error}</div>
                  <div>{tr('health.updatedAt')}{new Date(health.time).toLocaleString(locale)}</div>
                </div>
              </div>
            </div>
          )}

          {/* Users */}
          {tab === 'users' && (
            <div className="bg-card border border-border rounded-card overflow-hidden">
              <div className="p-3 border-b border-border flex items-center gap-2">
                <Search className="w-4 h-4 text-text-muted" />
                <input value={search} onChange={e => setSearch(e.target.value)} placeholder={tr('users.searchPlaceholder')}
                  className="flex-1 bg-transparent text-sm focus:outline-none" />
              </div>
              <table className="w-full">
                <thead>
                  <tr className="border-b border-border bg-tertiary">
                    {[tr('users.colUser'), tr('users.colRole'), tr('users.colPlan'), 'Bot', tc('createdAt'), tc('actions')].map(h =>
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
                          <option value="user">{tr('users.roleUser')}</option>
                          <option value="admin">{tr('users.roleAdmin')}</option>
                        </select>
                      </td>
                      <td className="px-4 py-3">
                        <select value={u.plan} onChange={e => handlePlanChange(u.id, e.target.value)}
                          className="text-xs px-2 py-1 rounded border border-border bg-card">
                          <option value="free">{tr('plan.free')}</option>
                          <option value="pro">{tr('plan.pro')}</option>
                          <option value="enterprise">{tr('plan.enterprise')}</option>
                        </select>
                        {u.plan === 'free' ? (
                          <div className="text-[11px] mt-1">
                            {u.plan_expires_at && new Date(u.plan_expires_at).getTime() < Date.now() ? (
                              <span className="text-danger font-semibold">{tr('users.frozen')}</span>
                            ) : u.plan_expires_at ? (
                              <span className="text-text-muted">{tr('users.trialEndsOn', { date: new Date(u.plan_expires_at).toLocaleDateString(locale) })}</span>
                            ) : (
                              <span className="text-text-muted">{tr('users.lifetime')}</span>
                            )}
                          </div>
                        ) : (
                          <div className={cn('text-[11px] mt-1',
                            u.plan_expires_at && new Date(u.plan_expires_at).getTime() < Date.now() + 7 * 86400000 ? 'text-danger' : 'text-text-muted')}>
                            {u.plan_expires_at ? tr('users.expiresOn', { date: new Date(u.plan_expires_at).toLocaleDateString(locale) }) : tr('users.lifetime')}
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-3 text-sm">{u.bot_count}</td>
                      <td className="px-4 py-3 text-xs text-text-muted">{new Date(u.created_at).toLocaleDateString()}</td>
                      <td className="px-4 py-3">
                        <button onClick={() => handleDeleteUser(u.id, u.name)}
                          className="text-xs text-danger hover:underline">{tc('delete')}</button>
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
                    {['Bot', tr('botsTab.colChats'), tr('botsTab.colMessages'), tr('botsTab.colProcess'), tr('botsTab.colPid'), tr('botsTab.colOwner'), tc('createdAt')].map(h =>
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

          {/* Nodes（节点管理） */}
          {tab === 'nodes' && (
            <div className="space-y-4">
              <div className="flex items-center justify-between">
                <div className="text-sm text-text-muted">{tr('nodes.intro')}</div>
                <button onClick={openWizard} className="flex items-center gap-1 px-3 py-1.5 rounded-lg text-xs font-medium text-white bg-accent hover:bg-accent-hover">
                  <Server className="w-3.5 h-3.5" />{tr('nodes.addNode')}
                </button>
              </div>

              {/* WireGuard 内网组网（控制面状态 + 对等管理） */}
              <div className="bg-card border border-border rounded-card p-4 space-y-3">
                <div className="flex items-center justify-between">
                  <div className="text-sm font-semibold text-text-secondary flex items-center gap-2"><Shield className="w-4 h-4 text-accent" />{tr('wg.title')}</div>
                  <button onClick={loadWireGuard} className="text-xs text-accent hover:underline flex items-center gap-1"><RefreshCw className="w-3 h-3" />{tr('wg.refresh')}</button>
                </div>
                {wgLoading && <div className="text-xs text-text-muted">{tr('wg.loading')}</div>}
                {wgStatus && !wgStatus.enabled && (
                  <div className="text-xs text-text-muted">{tr('wg.disabled')}</div>
                )}
                {wgStatus && wgStatus.enabled && (
                  <div className="space-y-3">
                    <div className="flex flex-wrap items-center gap-2 text-xs">
                      <span className={cn('px-2 py-0.5 rounded-full', wgStatus.available ? 'bg-success/10 text-success' : 'bg-warning/10 text-warning')}>
                        {wgStatus.available ? tr('wg.running') : tr('wg.ifaceNotReady')}
                      </span>
                      <span className="text-text-muted">{tr('wg.iface')} <span className="font-mono">{wgStatus.interface}</span></span>
                      <span className="text-text-muted">{tr('wg.internal')} <span className="font-mono">{wgStatus.control_plane_ip}/{wgStatus.subnet.split('/')[1]}</span></span>
                      <span className="text-text-muted">{tr('wg.publicEndpoint')} <span className="font-mono">{wgStatus.public_endpoint}</span></span>
                    </div>
                    <div className="text-xs">
                      <span className="text-text-muted">{tr('wg.controlPublicKey')}</span>
                      <span className="font-mono break-all">{wgStatus.public_key || '-'}</span>
                    </div>
                    <div>
                      <div className="text-xs font-medium text-text-secondary mb-1">{tr('wg.peersTitle', { n: (wgStatus.peers ?? []).length })}</div>
                      {(wgStatus.peers ?? []).length === 0 ? (
                        <div className="text-xs text-text-muted">{tr('wg.noPeers')}</div>
                      ) : (
                        <div className="overflow-x-auto">
                          <table className="w-full text-xs">
                            <thead><tr className="border-b border-border text-text-secondary">
                              <th className="text-left py-1 pr-2">{tr('wg.colNode')}</th><th className="text-left py-1 pr-2">{tr('wg.colInternalIp')}</th><th className="text-left py-1 pr-2">{tr('wg.colEndpoint')}</th><th className="text-left py-1 pr-2">{tr('wg.colHandshake')}</th><th className="text-left py-1 pr-2">{tr('wg.colTraffic')}</th><th className="text-left py-1 pr-2">{tr('wg.colActions')}</th>
                            </tr></thead>
                            <tbody>
                              {(wgStatus.peers ?? []).map((p) => (
                                <tr key={p.node_id} className="border-b border-border/60">
                                  <td className="py-1 pr-2 font-mono">{p.node_id}</td>
                                  <td className="py-1 pr-2 font-mono">{p.internal_ip}</td>
                                  <td className="py-1 pr-2 font-mono">{p.endpoint || '-'}</td>
                                  <td className={cn('py-1 pr-2', p.handshake_sec > 0 && p.handshake_sec < 180 ? 'text-success' : 'text-warning')}>{p.latest_handshake}</td>
                                  <td className="py-1 pr-2 font-mono">{formatBytes(p.transfer_rx)} / {formatBytes(p.transfer_tx)}</td>
                                  <td className="py-1 pr-2 whitespace-nowrap">
                                    <button onClick={() => openWgNode({ id: p.node_id } as AdminNodeItem)} className="text-xs text-accent hover:underline">{tr('wg.configure')}</button>
                                    <button onClick={() => removeWgPeer(p.node_id)} className="text-xs text-danger hover:underline ml-2">{tr('wg.remove')}</button>
                                  </td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                        </div>
                      )}
                    </div>
                    <div className="border-t border-border pt-3 space-y-2">
                      <div className="text-xs font-medium text-text-secondary">{tr('wg.manualTitle')}</div>
                      <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                        <select value={wgAddForm.node_id} onChange={(e) => setWgAddForm({ ...wgAddForm, node_id: e.target.value })} className="rounded-lg border border-border bg-tertiary px-2 py-1.5 text-xs outline-none focus:border-accent">
                          <option value="">{tr('wg.selectNode')}</option>
                          {(nodes as AdminNodeItem[]).filter((n) => n.id !== 'local').map((n) => (
                            <option key={n.id} value={n.id} disabled={!!n.wg_internal_ip}>{n.name || n.id}{n.wg_internal_ip ? tr('wg.joined') : ''}</option>
                          ))}
                        </select>
                        <input placeholder={tr('wg.phPublicKey')} value={wgAddForm.public_key} onChange={(e) => setWgAddForm({ ...wgAddForm, public_key: e.target.value })} className="rounded-lg border border-border bg-tertiary px-2 py-1.5 text-xs font-mono outline-none focus:border-accent" />
                        <input placeholder={tr('wg.phEndpoint')} value={wgAddForm.endpoint} onChange={(e) => setWgAddForm({ ...wgAddForm, endpoint: e.target.value })} className="rounded-lg border border-border bg-tertiary px-2 py-1.5 text-xs font-mono outline-none focus:border-accent" />
                        <input placeholder={tr('wg.phInternalIp')} value={wgAddForm.node_ip} onChange={(e) => setWgAddForm({ ...wgAddForm, node_ip: e.target.value })} className="rounded-lg border border-border bg-tertiary px-2 py-1.5 text-xs font-mono outline-none focus:border-accent" />
                      </div>
                      <div className="flex items-center gap-2">
                        <button onClick={addWgPeer} className="px-3 py-1.5 rounded-lg text-xs font-medium text-white bg-accent hover:bg-accent-hover">{tr('wg.addPeer')}</button>
                        {wgMsg && <span className={cn('text-xs', wgErr ? 'text-danger' : 'text-success')}>{wgMsg}</span>}
                      </div>
                    </div>
                  </div>
                )}
              </div>

              <div className="bg-card border border-border rounded-card overflow-hidden">
                <table className="w-full">
                  <thead>
                    <tr className="border-b border-border bg-tertiary">
                      {['colName', 'colStatus', 'colOrder', 'colCapacity', 'colCpu', 'colMem', 'colLoad', 'colVersion', 'colHeartbeat', 'colActions'].map((h) =>
                        <th key={h} className="px-4 py-2 text-left text-xs font-semibold text-text-secondary">{tr(`nodes.${h}`)}</th>)}
                    </tr>
                  </thead>
                  <tbody>
                    {(nodes as AdminNodeItem[]).map((n) => {
                      const stale = heartbeatStale(n.last_heartbeat);
                      const wgPeer = (wgStatus?.peers ?? []).find((p) => p.node_id === n.id);
                      const wgConnected = !!wgPeer && wgPeer.latest_handshake !== 'never' && wgPeer.latest_handshake !== 'unknown' && wgPeer.handshake_sec < 180;
                      const capPct = Math.min(100, (n.running_workers / Math.max(1, n.capacity)) * 100);
                      const available = Math.max(0, n.capacity - n.running_workers);
                      return (
                      <Fragment key={n.id}>
                        <tr className="border-b border-border hover:bg-tertiary/30">
                          <td className="px-4 py-3">
                            <div className="text-sm font-medium flex items-center gap-2">{n.name || n.id}{n.is_default && <span className="text-[10px] px-1.5 py-0.5 rounded bg-accent/10 text-accent">{tr('nodes.badgeDefault')}</span>}{n.wg_enabled && <span className="text-[10px] px-1.5 py-0.5 rounded bg-accent/10 text-accent">WG</span>}</div>
                            <div className="text-[11px] text-text-muted">{n.id === 'local' ? tr('nodes.controlPlaneLocal') : (n.address || n.wg_internal_ip || '-')}</div>
                          </td>
                          <td className="px-4 py-3">
                            <div className="flex flex-col items-start gap-1">
                              <span className={cn('text-xs px-2 py-0.5 rounded-full',
                                n.status === 'online' ? 'bg-success/10 text-success' :
                                n.status === 'draining' ? 'bg-warning/10 text-warning' : 'bg-danger/10 text-danger')}>
                                {n.status === 'online' ? tr('nodes.statusAgentOnline') : n.status === 'draining' ? tr('nodes.statusDraining') : tr('nodes.statusAgentOffline')}
                              </span>
                              {n.wg_enabled && (
                                <span className={cn('text-[11px] px-2 py-0.5 rounded-full', wgConnected ? 'bg-success/10 text-success' : 'bg-warning/10 text-warning')}>
                                  {wgConnected ? tr('nodes.statusWGConnected') : tr('nodes.statusWGStale')}
                                </span>
                              )}
                            </div>
                          </td>
                          <td className="px-4 py-3">
                            {n.id === 'local' ? (
                              <span className="text-[11px] text-text-muted">{tr('nodes.fallbackLast')}</span>
                            ) : (
                              <div className="flex items-center gap-1.5">
                                <span className="text-xs text-text-secondary">#{n.order_index + 1}</span>
                                {!n.is_default ? (
                                  <button onClick={() => handleSetDefaultNode(n)} className="text-[11px] text-accent hover:underline">{tr('nodes.setDefault')}</button>
                                ) : null}
                                <div className="flex flex-col leading-none">
                                  <button onClick={() => handleReorderNode(n, 'up')} className="text-[10px] text-text-secondary hover:text-accent" title={tr('nodes.moveUp')}>▲</button>
                                  <button onClick={() => handleReorderNode(n, 'down')} className="text-[10px] text-text-secondary hover:text-accent" title={tr('nodes.moveDown')}>▼</button>
                                </div>
                              </div>
                            )}
                          </td>
                          <td className="px-4 py-3 text-sm text-text-secondary">
                            <div>{n.running_workers}/{n.capacity}</div>
                            <div className="mt-1 h-1.5 w-24 rounded-full bg-tertiary overflow-hidden">
                              <div className={cn('h-full', n.running_workers >= n.capacity ? 'bg-warning' : 'bg-success')} style={{ width: `${capPct}%` }} />
                            </div>
                            <div className="text-[11px] text-text-muted">{tr('nodes.available', { n: available })}</div>
                          </td>
                          <td className="px-4 py-3 text-sm text-text-secondary">{n.cpu_percent.toFixed(1)}%</td>
                          <td className="px-4 py-3 text-sm text-text-secondary">{n.mem_percent.toFixed(1)}% <span className="text-[11px] text-text-muted">({formatMB(n.mem_used_mb)}/{formatMB(n.mem_total_mb)})</span></td>
                          <td className="px-4 py-3 text-sm text-text-secondary">{n.load1.toFixed(2)}</td>
                          <td className="px-4 py-3 text-xs font-mono text-text-muted">{n.version || '-'}</td>
                          <td className="px-4 py-3 text-xs">
                            <span className={stale ? 'text-danger' : 'text-text-muted'}>{tr('nodes.agentHeartbeat')}{timeAgo(n.last_heartbeat)}{stale ? tr('nodes.lost') : ''}</span>
                          </td>
                          <td className="px-4 py-3">
                            <div className="flex flex-wrap gap-3">
                              <button onClick={() => openMigrate(n)} className="text-xs text-accent hover:underline">{tr('nodes.migrateBot')}</button>
                              {n.id !== 'local' ? (
                                <>
                                  <button onClick={() => openWgNode(n)} className="text-xs text-accent hover:underline">WireGuard</button>
                                  <button onClick={() => openEdit(n)} className="text-xs text-accent hover:underline">{tr('nodes.edit')}</button>
                                  <button onClick={() => toggleDetail(n)} className="text-xs text-text-secondary hover:underline">{expanded === n.id ? tr('nodes.collapse') : tr('nodes.detail')}</button>
                                  <button onClick={() => handleDrainNode(n)} className="text-xs text-warning hover:underline">{n.status === 'draining' ? tr('nodes.resume') : tr('nodes.drain')}</button>
                                  <button onClick={() => handleDeleteNode(n)} className="text-xs text-danger hover:underline">{tr('nodes.revoke')}</button>
                                </>
                              ) : <span className="text-xs text-text-muted">{tr('nodes.controlPlane')}</span>}
                            </div>
                          </td>
                        </tr>
                        {expanded === n.id && (
                          <tr key={n.id + '-detail'} className="border-b border-border bg-tertiary/20">
                            <td colSpan={10} className="px-4 py-4">
                              <div className="grid grid-cols-2 md:grid-cols-4 gap-4 text-xs">
                                <div><div className="text-text-muted">{tr('nodes.dNodeId')}</div><div className="font-mono break-all">{n.id}</div></div>
                                <div><div className="text-text-muted">{tr('nodes.dAddress')}</div><div className="font-mono">{n.address || '-'}</div></div>
                                <div><div className="text-text-muted">{tr('nodes.dVersion')}</div><div className="font-mono">{n.version || '-'}</div></div>
                                <div><div className="text-text-muted">{tr('nodes.dRegisteredAt')}</div><div>{n.created_at ? new Date(n.created_at).toLocaleString(locale) : '-'}</div></div>
                                <div><div className="text-text-muted">{tr('nodes.dHeartbeat')}</div><div className={stale ? 'text-danger' : 'text-success'}>{timeAgo(n.last_heartbeat)}{stale ? tr('nodes.lost') : ''}</div></div>
                                <div><div className="text-text-muted">{tr('nodes.dCapacity')}</div><div>{tr('nodes.capacityDetail', { running: n.running_workers, cap: n.capacity, avail: available })}</div></div>
                              </div>
                              <div className="mt-3">
                                <div className="text-text-muted mb-1">{tr('nodes.runningBots', { n: nodeBots[n.id]?.length ?? 0 })}</div>
                                {nodeBots[n.id] && nodeBots[n.id].length > 0 ? (
                                  <div className="space-y-1">
                                    {nodeBots[n.id].map((b: any) => (
                                      <div key={b.id} className="flex items-center gap-2 text-xs">
                                        <span className="font-mono">@{b.username || b.id}</span>
                                        <span className="text-text-muted">·</span>
                                        <span>{b.status}</span>
                                        <span className="text-text-muted">{tr('nodes.processLabel')} {b.process_status}</span>
                                      </div>
                                    ))}
                                  </div>
                                ) : <div className="text-text-muted">{tr('nodes.noRunningBots')}</div>}
                              </div>
                            </td>
                          </tr>
                        )}
                      </Fragment>
                      );
                    })}
                  </tbody>
                </table>
                {nodeMsg && (
                  <div className={cn('mt-2 text-xs', nodeErr ? 'text-danger' : 'text-success')}>{nodeMsg}</div>
                )}
              </div>

              {editing && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" onClick={() => setEditing(null)}>
                  <div className="w-full max-w-md bg-card border border-border rounded-card p-5 space-y-3" onClick={(e) => e.stopPropagation()}>
                    <div className="text-sm font-semibold text-text-secondary">{tr('nodes.editTitle')}</div>
                    <div className="space-y-1">
                      <label className="text-xs text-text-muted">{tr('nodes.editName')}</label>
                      <input className="w-full rounded-lg border border-border bg-tertiary px-3 py-2 text-sm outline-none focus:border-accent" value={editForm.name} onChange={(e) => setEditForm({ ...editForm, name: e.target.value })} />
                    </div>
                    <div className="space-y-1">
                      <label className="text-xs text-text-muted">{tr('nodes.editCapacity')}</label>
                      <input type="number" min={1} className="w-full rounded-lg border border-border bg-tertiary px-3 py-2 text-sm outline-none focus:border-accent" value={editForm.capacity} onChange={(e) => setEditForm({ ...editForm, capacity: parseInt(e.target.value) || 0 })} />
                    </div>
                    <div className="space-y-1">
                      <label className="text-xs text-text-muted">{tr('nodes.editAddress')}</label>
                      <input className="w-full rounded-lg border border-border bg-tertiary px-3 py-2 text-sm font-mono outline-none focus:border-accent" placeholder={tr('nodes.editAddressPh')} value={editForm.address} onChange={(e) => setEditForm({ ...editForm, address: e.target.value })} />
                    </div>
                    <div className="flex justify-end gap-2 pt-2">
                      <button onClick={() => setEditing(null)} className="px-3 py-1.5 rounded-lg text-xs text-text-muted hover:bg-tertiary">{tc('cancel')}</button>
                      <button onClick={handleSaveEdit} className="px-3 py-1.5 rounded-lg text-xs font-medium text-white bg-accent hover:bg-accent-hover">{tc('save')}</button>
                    </div>
                  </div>
                </div>
              )}

              {/* 引导式添加节点向导 */}
              {wizard && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" onClick={closeWizard}>
                  <div className="w-full max-w-lg bg-card border border-border rounded-card p-5 space-y-4" onClick={(e) => e.stopPropagation()}>
                    <div className="flex items-center justify-between">
                      <div className="text-sm font-semibold text-text-secondary">{tr('wizard.title')}</div>
                      <div className="text-xs text-text-muted">{tr('wizard.step', { cur: wizard.step })}</div>
                    </div>

                    {wizard.step === 1 && (
                      <div className="space-y-3">
                        <div className="text-xs text-text-muted leading-relaxed">{tr('wizard.intro')}</div>
                        <div className="space-y-1">
                          <label className="text-xs text-text-muted">{tr('wizard.nameLabel')}</label>
                          <input className="w-full rounded-lg border border-border bg-tertiary px-3 py-2 text-sm outline-none focus:border-accent"
                            value={wizard.name} onChange={(e) => setWizard({ ...wizard, name: e.target.value })} />
                        </div>
                        <div className="space-y-1">
                          <label className="text-xs text-text-muted">{tr('wizard.capacityLabel')}</label>
                          <input type="number" min={0} className="w-full rounded-lg border border-border bg-tertiary px-3 py-2 text-sm outline-none focus:border-accent"
                            value={wizard.capacity} onChange={(e) => setWizard({ ...wizard, capacity: parseInt(e.target.value) || 0 })} />
                        </div>
                        <div className="flex items-center justify-between rounded-lg border border-border bg-tertiary px-3 py-2">
                          <div className="pr-3">
                            <div className="text-xs font-medium text-text-secondary">{tr('wizard.wgTitle')}</div>
                            <div className="text-[11px] text-text-muted leading-relaxed">{tr('wizard.wgDesc')}</div>
                          </div>
                          <button type="button" onClick={() => setWizard({ ...wizard, wireguard: !wizard.wireguard })}
                            className={cn('relative shrink-0 w-10 h-5 rounded-full transition-colors', wizard.wireguard ? 'bg-accent' : 'bg-border')}>
                            <span className={cn('absolute top-0.5 left-0.5 w-4 h-4 rounded-full bg-white transition-transform', wizard.wireguard && 'translate-x-5')} />
                          </button>
                        </div>
                        {wizard.status === 'error' && <div className="text-xs text-danger">{tr('wizard.createFailed')}</div>}
                        <div className="flex justify-end gap-2 pt-2">
                          <button onClick={closeWizard} className="px-3 py-1.5 rounded-lg text-xs text-text-muted hover:bg-tertiary">{tc('cancel')}</button>
                          <button onClick={createNodeStep} disabled={wizard.status === 'creating'}
                            className="px-3 py-1.5 rounded-lg text-xs font-medium text-white bg-accent hover:bg-accent-hover disabled:opacity-50 flex items-center gap-1">
                            {wizard.status === 'creating' ? <><Loader2 className="w-3.5 h-3.5 animate-spin" />{tr('wizard.creating')}</> : tr('wizard.genToken')}
                          </button>
                        </div>
                      </div>
                    )}

                    {wizard.step === 2 && (
                      <div className="space-y-3">
                        <div className="flex items-center gap-2 text-xs">
                          <span className={cn('w-2 h-2 rounded-full', wizard.status === 'online' ? 'bg-success' : 'bg-warning animate-pulse')} />
                          <span className={wizard.status === 'online' ? 'text-success' : 'text-text-secondary'}>
                            {wizard.status === 'online' ? tr('wizard.onlineOk') : tr('wizard.waiting')}
                          </span>
                        </div>
                        <div className="space-y-1">
                          <div className="flex items-center justify-between">
                            <label className="text-xs text-text-muted">{tr('wizard.cmdLabel')}</label>
                            <button onClick={() => copyText(`curl -sSL ${apiBase}/setup-node.sh | bash -s -- --token=${wizard.token} --server=${apiBase}${wizard.wireguard ? ' --wireguard' : ''}`)} className="text-xs text-accent hover:underline flex items-center gap-1"><Copy className="w-3 h-3" />{tr('wizard.copy')}</button>
                          </div>
                          <pre className="text-xs bg-tertiary border border-border rounded p-3 overflow-x-auto whitespace-pre-wrap font-mono">{`curl -sSL ${apiBase}/setup-node.sh | bash -s -- --token=${wizard.token} --server=${apiBase}${wizard.wireguard ? ' --wireguard' : ''}`}</pre>
                        </div>
                        <div className="text-[11px] text-text-muted leading-relaxed">{tr('wizard.prereq')}</div>
                        <div className="flex justify-between items-center pt-2">
                          <button onClick={pollNodeOnce} className="text-xs text-text-secondary hover:underline flex items-center gap-1"><RefreshCw className="w-3 h-3" />{tr('wizard.manualRefresh')}</button>
                          <div className="flex gap-2">
                            <button onClick={closeWizard} className="px-3 py-1.5 rounded-lg text-xs text-text-muted hover:bg-tertiary">{tr('wizard.close')}</button>
                            {wizard.status === 'online' && (
                              <button onClick={finishWizard} className="px-3 py-1.5 rounded-lg text-xs font-medium text-white bg-accent hover:bg-accent-hover flex items-center gap-1"><CheckCircle2 className="w-3.5 h-3.5" />{tr('wizard.finish')}</button>
                            )}
                          </div>
                        </div>
                      </div>
                    )}
                  </div>
                </div>
              )}

              {/* 节点间迁移 Bot */}
              {migrateNode && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" onClick={() => setMigrateNode(null)}>
                  <div className="w-full max-w-xl bg-card border border-border rounded-card p-5 space-y-4 max-h-[80vh] overflow-y-auto" onClick={(e) => e.stopPropagation()}>
                    <div className="flex items-center justify-between">
                      <div className="text-sm font-semibold text-text-secondary">{tr('migrate.title', { name: migrateNode.name })}</div>
                      <button onClick={() => setMigrateNode(null)} className="text-xs text-text-muted hover:underline">{tr('migrate.close')}</button>
                    </div>
                    {migrateMsg && (
                      <div className={cn('text-xs px-3 py-2 rounded', migrateErr ? 'bg-danger/10 text-danger' : 'bg-success/10 text-success')}>{migrateMsg}</div>
                    )}
                    {migrateLoading ? (
                      <div className="text-xs text-text-muted">{tr('migrate.loading')}</div>
                    ) : (
                      <>
                        <div>
                          <div className="text-xs font-medium text-text-secondary mb-2">{tr('migrate.onNodeTitle', { n: migrateOnNode.length })}</div>
                          {migrateOnNode.length === 0 ? (
                            <div className="text-xs text-text-muted">{tr('migrate.noRunningBots')}</div>
                          ) : (
                            <div className="space-y-1.5">
                              {migrateOnNode.map((b: any) => (
                                <MigrateAwayRow key={b.id} bot={b} targets={nodes.filter((x) => x.id !== migrateNode.id)} onMigrate={doMigrate} />
                              ))}
                            </div>
                          )}
                        </div>
                        <div className="border-t border-border pt-3">
                          <div className="text-xs font-medium text-text-secondary mb-2">{tr('migrate.canMigrateTitle')}</div>
                          {(() => {
                            const onIds = new Set(migrateOnNode.map((b: any) => b.id));
                            const candidates = (bots as any[]).filter((b: any) => !onIds.has(b.id));
                            if (candidates.length === 0) return <div className="text-xs text-text-muted">{tr('migrate.noCandidates')}</div>;
                            return (
                              <div className="space-y-1.5">
                                {candidates.map((b: any) => (
                                  <MigrateToRow key={b.id} bot={b} onMigrate={(id: string) => doMigrate(id, migrateNode.id)} />
                                ))}
                              </div>
                            );
                          })()}
                        </div>
                      </>
                    )}
                  </div>
                </div>
              )}

              {/* 节点级 WireGuard 配置弹窗 */}
              {wgNode && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" onClick={() => { setWgNode(null); setWgNodeDetail(null); }}>
                  <div className="w-full max-w-lg bg-card border border-border rounded-card p-5 space-y-3" onClick={(e) => e.stopPropagation()}>
                    <div className="flex items-center justify-between">
                      <div className="text-sm font-semibold text-text-secondary">{tr('wg.nodeCfgTitle', { name: wgNode.name || wgNode.id })}</div>
                      <button onClick={() => { setWgNode(null); setWgNodeDetail(null); }} className="text-xs text-text-muted hover:underline">{tr('wg.close')}</button>
                    </div>
                    {wgMsg && (
                      <div className={cn('text-xs px-3 py-2 rounded', wgErr ? 'bg-danger/10 text-danger' : 'bg-success/10 text-success')}>{wgMsg}</div>
                    )}
                    {wgNodeDetail ? (
                      <>
                        <div className="grid grid-cols-2 gap-3 text-xs">
                          <div className="col-span-2"><div className="text-text-muted">{tr('wg.lblPublicKey')}</div><div className="font-mono break-all">{wgNodeDetail.status?.public_key || wgNode.wg_public_key || '-'}</div></div>
                          <div><div className="text-text-muted">{tr('wg.dInternalIp')}</div><div className="font-mono">{wgNodeDetail.config?.node_ip || wgNode.wg_internal_ip || '-'}</div></div>
                          <div><div className="text-text-muted">{tr('wg.dHandshake')}</div><div className={cn(wgNodeDetail.status?.handshake_sec && wgNodeDetail.status.handshake_sec < 180 ? 'text-success' : 'text-warning')}>{wgNodeDetail.status?.latest_handshake || tr('wg.notHandshaked')}</div></div>
                          <div><div className="text-text-muted">{tr('wg.dEndpoint')}</div><div className="font-mono break-all">{wgNodeDetail.status?.endpoint || wgNode.wg_endpoint || '-'}</div></div>
                          <div><div className="text-text-muted">{tr('wg.dTraffic')}</div><div className="font-mono">{formatBytes(wgNodeDetail.status?.transfer_rx || 0)} / {formatBytes(wgNodeDetail.status?.transfer_tx || 0)}</div></div>
                        </div>
                        <div className="space-y-1">
                          <div className="flex items-center justify-between">
                            <label className="text-xs text-text-muted">{tr('wg.clientConfLabel')}</label>
                            <button onClick={() => copyText(wgNodeDetail.config?.config_text || '')} className="text-xs text-accent hover:underline flex items-center gap-1"><Copy className="w-3 h-3" />{tr('wg.copy')}</button>
                          </div>
                          <pre className="text-xs bg-tertiary border border-border rounded p-3 overflow-x-auto whitespace-pre-wrap font-mono">{wgNodeDetail.config?.config_text || ''}</pre>
                        </div>
                        <div className="flex justify-end pt-1">
                          <button onClick={() => removeWgPeer(wgNode.id)} className="px-3 py-1.5 rounded-lg text-xs font-medium text-white bg-danger hover:bg-danger/80">{tr('wg.removePeer')}</button>
                        </div>
                      </>
                    ) : (
                      <div className="space-y-3">
                        <div className="text-xs text-text-muted">{tr('wg.notConfigured')}</div>
                        <div className="space-y-1">
                          <label className="text-xs text-text-muted">{tr('wg.lblPublicKey')}</label>
                          <input placeholder={tr('wg.phPublicKey')} value={wgAddForm.public_key} onChange={(e) => setWgAddForm({ ...wgAddForm, public_key: e.target.value })} className="w-full rounded-lg border border-border bg-tertiary px-3 py-2 text-xs font-mono outline-none focus:border-accent" />
                        </div>
                        <div className="space-y-1">
                          <label className="text-xs text-text-muted">{tr('wg.lblEndpoint')}</label>
                          <input placeholder={tr('wg.phEndpoint2')} value={wgAddForm.endpoint} onChange={(e) => setWgAddForm({ ...wgAddForm, endpoint: e.target.value })} className="w-full rounded-lg border border-border bg-tertiary px-3 py-2 text-xs font-mono outline-none focus:border-accent" />
                        </div>
                        <div className="flex justify-end gap-2">
                          <button onClick={() => { setWgNode(null); setWgNodeDetail(null); }} className="px-3 py-1.5 rounded-lg text-xs text-text-muted hover:bg-tertiary">{tc('cancel')}</button>
                          <button onClick={() => { setWgAddForm({ ...wgAddForm, node_id: wgNode.id }); addWgPeer(); }} className="px-3 py-1.5 rounded-lg text-xs font-medium text-white bg-accent hover:bg-accent-hover">{tr('wg.addPeer')}</button>
                        </div>
                      </div>
                    )}
                  </div>
                </div>
              )}

            </div>
          )}

          {/* Settings */}
          {tab === 'settings' && (
            <div className="bg-card border border-border rounded-card p-4 space-y-3">
              <div className="text-sm font-semibold mb-2">{tr('settings.title')}</div>
              {[
                'system_name',
                'system_description',
                'default_timezone',
                'registration_enabled',
                'registration_invite_code',
                'trial_days',
                'login_rate_limit_ip_per_minute',
                'login_rate_limit_email_per_15m',
                'maintenance_mode',
              ].map((key) => (
                <div key={key} className="flex items-center gap-3">
                  <label className="text-xs text-text-muted w-56 truncate">{tr(`settings.k.${key}`)}</label>
                  {['registration_enabled','maintenance_mode'].includes(key) ? (
                    <label className="inline-flex items-center cursor-pointer select-none">
                      <input type="checkbox" className="sr-only peer" checked={settings[key] === 'true'}
                        onChange={e => setSettings({ ...settings, [key]: e.target.checked ? 'true' : 'false' })} />
                      <div className="relative w-9 h-5 bg-tertiary rounded-full peer-checked:bg-accent after:content-[''] after:absolute after:top-0.5 after:left-0.5 after:bg-white after:rounded-full after:h-4 after:w-4 after:transition-all peer-checked:after:translate-x-4"></div>
                      <span className="ml-2 text-xs text-text-secondary">{settings[key] === 'true' ? tr('settings.on') : tr('settings.off')}</span>
                    </label>
                  ) : key === 'trial_days' ? (
                    <input type="number" min={1} value={settings[key] || '30'} onChange={e => setSettings({ ...settings, [key]: e.target.value })}
                      className="flex-1 px-2 py-1 text-sm rounded border border-border bg-tertiary focus:outline-none focus:border-accent" />
                  ) : (
                    <input value={settings[key] || ''} onChange={e => setSettings({ ...settings, [key]: e.target.value })}
                      className="flex-1 px-2 py-1 text-sm rounded border border-border bg-tertiary focus:outline-none focus:border-accent" />
                  )}
                </div>
              ))}
              <button onClick={handleSaveSettings}
                className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover">
                {tr('settings.saveBtn')}
              </button>
            </div>
          )}

          {tab === 'webhook' && (
            <div className="bg-card border border-border rounded-card p-4 space-y-3">
              <div className="text-sm font-semibold mb-2">{tr('webhook.title')}</div>
              <div className="flex items-center gap-3">
                <label className="text-xs text-text-muted w-56">{tr('webhook.enableLabel')}</label>
                <select value={settings.bot_webhook_enabled || 'false'} onChange={e => setSettings({ ...settings, bot_webhook_enabled: e.target.value })}
                  className="flex-1 px-2 py-1 text-sm rounded border border-border bg-tertiary focus:outline-none focus:border-accent">
                  <option value="true">{tr('webhook.yes')}</option>
                  <option value="false">{tr('webhook.no')}</option>
                </select>
              </div>
              <div className="flex items-center gap-3">
                <label className="text-xs text-text-muted w-56">{tr('webhook.domainLabel')}</label>
                <input value={settings.bot_webhook_domain || ''} onChange={e => setSettings({ ...settings, bot_webhook_domain: e.target.value })}
                  className="flex-1 px-2 py-1 text-sm rounded border border-border bg-tertiary focus:outline-none focus:border-accent" placeholder="example.com" />
              </div>
              <div className="flex items-center gap-3">
                <label className="text-xs text-text-muted w-56">Secret Token</label>
                <input value={settings.bot_webhook_secret || ''} onChange={e => setSettings({ ...settings, bot_webhook_secret: e.target.value })}
                  className="flex-1 px-2 py-1 text-sm rounded border border-border bg-tertiary focus:outline-none focus:border-accent font-mono" />
              </div>
              <div className="text-xs text-text-muted">{tr('webhook.note')}</div>
              <button onClick={handleSaveSettings}
                className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover">
                {tr('webhook.saveBtn')}
              </button>
            </div>
          )}

          {/* Plans */}
          {tab === 'plans' && (
            <div className="bg-card border border-border rounded-card p-4">
              <div className="text-sm font-semibold mb-1">{tr('plans.title')}</div>
              <div className="text-xs text-text-muted mb-4">{tr('plans.desc1')}<code className="px-1 bg-tertiary rounded">-1</code>{tr('plans.desc2')}<code className="px-1 bg-tertiary rounded">0</code>{tr('plans.desc3')}</div>
              {plans.length === 0 || plans.every(p => Object.keys(p.features).length === 0) ? (
                <div className="py-8 text-center text-sm text-warning">{tr('plans.noData')}</div>
              ) : (
              <div className="overflow-x-auto">
                <table className="w-full min-w-[560px]">
                  <thead>
                    <tr className="border-b border-border bg-tertiary">
                      <th className="px-3 py-2 text-left text-xs font-semibold text-text-secondary w-[240px]">{tr('plans.colItem')}</th>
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
                        rows.push({ meta: { key: k, label: k, group: tr('feature.group.other'), type: 'quota' }, groupStart: lastGroup !== tr('feature.group.other') });
                        lastGroup = tr('feature.group.other');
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
                                      <option value="none">{tr('plans.aiOff')}</option>
                                      <option value="gpt-4o-mini">GPT-4o-mini</option>
                                      <option value="gpt-4o">GPT-4o</option>
                                    </select>
                                  ) : meta.type === 'quota' ? (
                                    <div className="flex items-center gap-2">
                                      <input
                                        type="number"
                                        value={unlimited ? '' : value}
                                        disabled={unlimited}
                                        placeholder={unlimited ? tr('plans.unlimited') : ''}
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
                                        {tr('plans.unlimited')}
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
                {tr('plans.saveBtn')}
              </button>
            </div>
          )}

          {/* Orders */}
          {tab === 'orders' && (
            <div className="bg-card border border-border rounded-card overflow-hidden">
              <table className="w-full">
                <thead>
                  <tr className="border-b border-border bg-tertiary">
                    {['colId', 'colUser', 'colPlan', 'colAmount', 'colChannel', 'colStatus', 'colTime'].map(h => <th key={h} className="px-4 py-2 text-left text-xs font-semibold text-text-secondary">{tr(`orders.${h}`)}</th>)}
                  </tr>
                </thead>
                <tbody>
                  {orders.length === 0 ? (
                    <tr><td colSpan={7} className="px-4 py-8 text-center text-sm text-text-muted">{tr('orders.empty')}</td></tr>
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
                <div className="text-sm font-semibold mb-1">{tr('payTab.title')}</div>
                <p className="text-xs text-text-muted leading-relaxed">
                  {tr('payTab.d1')}
                  {tr('payTab.d2a')}<code className="font-mono">/api/payment/callback/{'{channel}'}</code>{tr('payTab.d2b')}
                  {tr('payTab.d3a')}<code className="font-mono">webhook_secret</code>{tr('payTab.d3b')}<code className="font-mono">X-Payment-Signature</code>{tr('payTab.d3c')}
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
                    <div className="flex items-center justify-between mb-3">
                      <button onClick={() => setSelectedSkillId(null)}
                        className="flex items-center gap-1 text-xs text-text-secondary hover:text-accent">
                        <ArrowLeft className="w-3.5 h-3.5" />{tr('skillsTab.back')}
                      </button>
                      <button onClick={() => setShowI18n(true)}
                        className="flex items-center gap-1 text-xs px-2.5 py-1 rounded-lg bg-accent/10 text-accent hover:bg-accent/20 font-medium">
                        <Globe className="w-3.5 h-3.5" />{tr('skillsTab.i18nBtn')}
                      </button>
                    </div>
                    <div className="flex items-start gap-4">
                      <div className="w-12 h-12 rounded-xl flex items-center justify-center shrink-0" style={{ background: colors.bg }}>
                        <Icon className="w-6 h-6" style={{ color: colors.color }} />
                      </div>
                      <div className="flex-1 min-w-0">
                        <div className="flex items-center gap-2 flex-wrap">
                          <span className="text-base font-semibold">{L(selected.name, selected.name_en)}</span>
                          <span className={`text-[10px] px-1.5 py-0.5 rounded font-medium ${badge.classes}`}>{badge.label}</span>
                          <span className="text-[10px] px-1.5 py-0.5 rounded bg-tertiary text-text-secondary">{L(selected.category_name, selected.category_name_en)}</span>
                          <span className={cn('text-[10px] px-1.5 py-0.5 rounded',
                            selected.enabled !== false ? 'bg-success/10 text-success' : 'bg-danger/10 text-danger')}>
                            {selected.enabled !== false ? tr('skillsTab.opened') : tr('skillsTab.closedState')}
                          </span>
                        </div>
                        <div className="text-xs text-text-secondary mt-1">{L(selected.description, selected.description_en)}</div>
                        <div className="text-[10px] text-text-muted mt-1 font-mono">{selected.id} · v{selected.version}</div>
                      </div>
                    </div>
                    {/* 技能级配置 */}
                    <div className="flex items-center gap-6 mt-4 pt-4 border-t border-border/60">
                      <div className="flex items-center gap-2">
                        <label className="text-xs text-text-muted">{tr('skillsTab.minPlanLabel')}</label>
                        <select value={selected.min_plan || 'free'}
                          onChange={e => handleUpdateSkill(selected.id, selected.enabled !== false, e.target.value)}
                          className="text-xs px-2 py-1 rounded border border-border bg-card">
                          <option value="free">{tr('skillsTab.planFreeUp')}</option>
                          <option value="pro">{tr('skillsTab.planProUp')}</option>
                          <option value="enterprise">{tr('skillsTab.planEnterprise')}</option>
                        </select>
                      </div>
                      <div className="flex items-center gap-2">
                        <label className="text-xs text-text-muted">{tr('skillsTab.openLabel')}</label>
                        <select value={selected.enabled !== false ? 'true' : 'false'}
                          onChange={e => handleUpdateSkill(selected.id, e.target.value === 'true', selected.min_plan || 'free')}
                          className="text-xs px-2 py-1 rounded border border-border bg-card">
                          <option value="true">{tr('skillsTab.yes')}</option>
                          <option value="false">{tr('skillsTab.no')}</option>
                        </select>
                      </div>
                    </div>
                  </div>

                  {/* 命令配置 */}
                  <div className="bg-card border border-border rounded-card p-4">
                    <div className="text-sm font-semibold mb-1">{tr('skillsTab.cmdTitle', { n: selected.commands_meta?.length || 0 })}</div>
                    <div className="text-xs text-text-muted mb-4">
                      {tr('skillsTab.cmdDesc1')}
                      {tr('skillsTab.cmdDesc2')}
                    </div>
                    {(selected.commands_meta || []).length === 0 ? (
                      <div className="py-6 text-center text-sm text-text-muted">{tr('skillsTab.noCommands')}</div>
                    ) : (
                      <div className="space-y-3">
                        {(selected.commands_meta || []).map(cmd => (
                          <CommandConfigCard key={cmd.name} skillId={selected.id} cmd={cmd} onSaved={fetchData} />
                        ))}
                      </div>
                    )}
                  </div>
                  {showI18n && selected && (
                    <SkillI18nModal skill={selected} onSaved={fetchData} onClose={() => setShowI18n(false)} />
                  )}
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
                            {s.enabled !== false ? tr('skillsTab.badgeOpen') : tr('skillsTab.badgeClosed')}
                          </span>
                        </div>
                      </div>
                      <div className="text-sm font-semibold mb-1">{L(s.name, s.name_en)}</div>
                      <div className="text-[11px] text-text-secondary mb-2 leading-relaxed line-clamp-2">{L(s.description, s.description_en)}</div>
                      <div className="flex items-center gap-3 text-[10px] text-text-secondary">
                        <span className="flex items-center gap-1"><Zap className="w-3 h-3" />{tr('skillsTab.cmdCount', { n: cmdCount })}</span>
                        {richCount > 0 && <span className="flex items-center gap-1 text-violet"><FileText className="w-3 h-3" />{tr('skillsTab.richCount', { n: richCount })}</span>}
                        <span className="px-1.5 py-0.5 rounded bg-tertiary">{L(s.category_name, s.category_name_en)}</span>
                      </div>
                    </div>
                  );
                })}
              </div>
            );
          })()}

          {/* 监控与告警 */}
          {tab === 'monitor' && (
            <div className="space-y-4">
              {/* 配置 */}
              <div className="bg-card border border-border rounded-card p-4 space-y-4">
                <div className="flex items-center justify-between">
                  <div className="text-sm font-semibold flex items-center gap-2">
                    <Bell className="w-4 h-4 text-accent" />{tr('monitor.cfgTitle')}
                  </div>
                  <button onClick={loadMonitor} className="text-xs text-accent hover:underline flex items-center gap-1">
                    <RefreshCw className="w-3 h-3" />{tr('monitor.refreshStatus')}
                  </button>
                </div>

                <label className="flex items-center gap-2 text-sm cursor-pointer">
                  <input type="checkbox" checked={mBool('monitor.enabled')} onChange={(e) => setMonitorSetting('monitor.enabled', e.target.checked ? 'true' : 'false')} />
                  {tr('monitor.enable')}
                </label>

                <div>
                  <label className="text-xs text-text-muted">{tr('monitor.webhookLabel')}</label>
                  <input
                    value={settings['monitor.alert_webhook_url'] || ''}
                    onChange={(e) => setMonitorSetting('monitor.alert_webhook_url', e.target.value)}
                    placeholder="https://your-system/webhook"
                    className="mt-1 w-full bg-tertiary border border-border rounded-lg px-3 py-2 text-sm focus:outline-none focus:border-accent"
                  />
                </div>

                <div className="grid grid-cols-2 gap-4">
                  <div>
                    <label className="text-xs text-text-muted">{tr('monitor.cooldownLabel')}</label>
                    <input type="number" min={1} value={settings['monitor.cooldown_min'] || '30'} onChange={(e) => setMonitorSetting('monitor.cooldown_min', e.target.value)} className="mt-1 w-full bg-tertiary border border-border rounded-lg px-3 py-2 text-sm focus:outline-none focus:border-accent" />
                  </div>
                  <div>
                    <label className="text-xs text-text-muted">{tr('monitor.deadAfterLabel')}</label>
                    <input type="number" min={10} value={settings['monitor.node_stale_sec'] || '120'} onChange={(e) => setMonitorSetting('monitor.node_stale_sec', e.target.value)} className="mt-1 w-full bg-tertiary border border-border rounded-lg px-3 py-2 text-sm focus:outline-none focus:border-accent" />
                  </div>
                </div>

                <div className="space-y-2">
                  <label className="flex items-center gap-2 text-sm cursor-pointer">
                    <input type="checkbox" checked={mBool('monitor.failover_enabled')} onChange={(e) => setMonitorSetting('monitor.failover_enabled', e.target.checked ? 'true' : 'false')} />
                    {tr('monitor.autoFailover')}
                  </label>
                  <label className="flex items-center gap-2 text-sm cursor-pointer">
                    <input type="checkbox" checked={mBool('monitor.node_offline_alert')} onChange={(e) => setMonitorSetting('monitor.node_offline_alert', e.target.checked ? 'true' : 'false')} />
                    {tr('monitor.alertNodeOffline')}
                  </label>
                  <label className="flex items-center gap-2 text-sm cursor-pointer">
                    <input type="checkbox" checked={mBool('monitor.bot_down_alert')} onChange={(e) => setMonitorSetting('monitor.bot_down_alert', e.target.checked ? 'true' : 'false')} />
                    {tr('monitor.alertBotDown')}
                  </label>
                </div>

                <div className="flex items-center gap-2">
                  <button onClick={saveMonitor} className="px-3 py-1.5 rounded-lg bg-accent text-white text-xs font-medium flex items-center gap-1"><Save className="w-3.5 h-3.5" />{tr('monitor.saveBtn')}</button>
                  <button onClick={testMonitor} disabled={monitorTesting} className="px-3 py-1.5 rounded-lg bg-tertiary text-text-secondary text-xs font-medium flex items-center gap-1 hover:bg-hover disabled:opacity-50">{monitorTesting ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Bell className="w-3.5 h-3.5" />}{tr('monitor.testBtn')}</button>
                </div>
                {monitorMsg && <div className="text-xs text-accent">{monitorMsg}</div>}
              </div>

              {/* 实时状态 */}
              <div className="grid grid-cols-2 gap-4">
                <div className="bg-card border border-border rounded-card p-4">
                  <div className="text-sm font-semibold mb-2 flex items-center gap-2"><Server className="w-4 h-4 text-danger" />{tr('monitor.offlineNodesTitle')}</div>
                  {monitorLoading ? <Loader2 className="w-4 h-4 animate-spin" /> :
                    monitorAlerts.dead_nodes.length === 0 ? <div className="text-xs text-text-muted">{tr('monitor.noOfflineNodes')}</div> :
                    <ul className="space-y-1">
                      {monitorAlerts.dead_nodes.map((n: any) => (
                        <li key={n.id} className="text-xs flex items-center gap-2"><AlertTriangle className="w-3.5 h-3.5 text-danger" />{n.name} <span className="text-text-muted">({n.status})</span></li>
                      ))}
                    </ul>}
                </div>
                <div className="bg-card border border-border rounded-card p-4">
                  <div className="text-sm font-semibold mb-2 flex items-center gap-2"><Bot className="w-4 h-4 text-danger" />{tr('monitor.downBotsTitle')}</div>
                  {monitorLoading ? <Loader2 className="w-4 h-4 animate-spin" /> :
                    monitorAlerts.down_bots.length === 0 ? <div className="text-xs text-text-muted">{tr('monitor.noDownBots')}</div> :
                    <ul className="space-y-1">
                      {monitorAlerts.down_bots.map((d: any) => (
                        <li key={d.bot_id} className="text-xs flex items-center gap-2"><AlertTriangle className="w-3.5 h-3.5 text-danger" />@{d.username || d.bot_id} <span className="text-text-muted">· {tr('monitor.nodeWord')} {d.node_id}</span></li>
                      ))}
                    </ul>}
                </div>
              </div>

              {/* 近期告警 */}
              <div className="bg-card border border-border rounded-card p-4">
                <div className="text-sm font-semibold mb-2 flex items-center gap-2"><Bell className="w-4 h-4 text-accent" />{tr('monitor.recentTitle')}</div>
                {monitorAlerts.alerts.length === 0 ? (
                  <div className="text-xs text-text-muted">{tr('monitor.recentEmpty')}</div>
                ) : (
                  <table className="w-full text-xs">
                    <thead>
                      <tr className="border-b border-border text-text-secondary">
                        <th className="px-2 py-1 text-left">{tr('monitor.colKey')}</th>
                        <th className="px-2 py-1 text-left">{tr('monitor.colLast')}</th>
                        <th className="px-2 py-1 text-left">{tr('monitor.colCount')}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {monitorAlerts.alerts.map((a: any) => (
                        <tr key={a.key} className="border-b border-border">
                          <td className="px-2 py-1 font-mono">{a.key}</td>
                          <td className="px-2 py-1">{new Date(a.last_sent).toLocaleString()}</td>
                          <td className="px-2 py-1">{a.count}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
            </div>
          )}

          {/* Audit Logs */}
          {tab === 'audit' && (
            <div className="bg-card border border-border rounded-card overflow-hidden">
              <div className="p-3 border-b border-border flex items-center justify-between">
                <div>
                  <div className="text-sm font-semibold">{tr('audit.title')}</div>
                  <div className="text-xs text-text-muted mt-0.5">{tr('audit.subtitle', { n: auditLogs.length })}</div>
                </div>
                <button
                  onClick={fetchData}
                  className="px-3 py-1.5 rounded-lg text-xs font-medium bg-tertiary text-text-secondary hover:bg-hover"
                >
                {tr('audit.refresh')}
                </button>
              </div>
              <table className="w-full">
                <thead>
                  <tr className="border-b border-border bg-tertiary">
                    {['colTime', 'colActor', 'colAction', 'colTarget', 'colIp', 'colDetail'].map(h => (
                      <th key={h} className="px-4 py-2 text-left text-xs font-semibold text-text-secondary">{tr(`audit.${h}`)}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {auditLogs.length === 0 ? (
                    <tr><td colSpan={6} className="px-4 py-8 text-center text-sm text-text-muted">{tr('audit.empty')}</td></tr>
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
