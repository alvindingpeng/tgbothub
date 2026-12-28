'use client';

import { useEffect, useState } from 'react';
import { useParams } from 'next/navigation';
import { useTranslations } from 'next-intl';
import AppShell from '@/components/layout/AppShell';
import { getSkillImpact, type SkillImpact, getSkillInstances, toggleSkill, updateSkillConfig, listSkillDefinitions, getBotChats, listBots, me } from '@/lib/api';
import { cn } from '@/lib/utils';
import { useLocalized } from '@/lib/useLocalized';
import type { Chat, SkillDef, SkillInstance, ConfigField } from '@/lib/types';
import SkillVersions from '@/components/skills/SkillVersions';
import SkillCompositions from '@/components/skills/SkillCompositions';
import RichContentEditor from '@/components/RichContentEditor';
import CommerceManager from '@/components/commerce/CommerceManager';
import {
  ShieldCheck,
  Filter,
  UserCheck,
  Home,
  MessageSquare,
  AlertTriangle,
  Ban,
  BarChart3,
  Zap,
  Bell,
  Lock,
  FileText,
  Eye,
  ChevronDown,
  ChevronUp,
  Waves,
  Hand,
  Activity,
  Bot,
  X,
  CalendarCheck,
  ShoppingCart,
} from 'lucide-react';

// ── Icon mapping ──

const iconMap: Record<string, React.ElementType> = {
  'shield': ShieldCheck,
  'shield-check': ShieldCheck,
  'waves': Waves,
  'hand-wave': Hand,
  'chat': MessageSquare,
  'alert-triangle': AlertTriangle,
  'chart-bar': BarChart3,
  'bell': Bell,
  'brain': Activity,
  'lock': Lock,
  'filter': Filter,
  'file-text': FileText,
  'eye': Eye,
  'calendar-check': CalendarCheck,
  'shopping-cart': ShoppingCart,
};

const iconColors: Record<string, { bg: string; color: string }> = {
  'anti-spam': { bg: 'rgba(239,68,68,0.1)', color: 'var(--danger)' },
  'anti-flood': { bg: 'rgba(59,130,246,0.1)', color: 'var(--accent)' },
  'captcha': { bg: 'rgba(245,158,11,0.1)', color: 'var(--warning)' },
  'welcome': { bg: 'rgba(16,185,129,0.1)', color: 'var(--success)' },
  'auto-reply': { bg: 'rgba(139,92,246,0.1)', color: 'var(--violet)' },
  'warn-system': { bg: 'rgba(34,158,217,0.1)', color: 'var(--telegram)' },
  'stats': { bg: 'rgba(16,185,129,0.1)', color: 'var(--success)' },
  'alert': { bg: 'rgba(239,68,68,0.1)', color: 'var(--danger)' },
  'type-locks': { bg: 'rgba(249,115,22,0.1)', color: 'var(--warning)' },
  'content-filter': { bg: 'rgba(99,102,241,0.1)', color: 'var(--violet)' },
  'rules': { bg: 'rgba(20,184,166,0.1)', color: 'var(--success)' },
  'ai-assistant': { bg: 'rgba(168,85,247,0.1)', color: 'var(--violet)' },
  'checkin': { bg: 'rgba(16,185,129,0.1)', color: 'var(--success)' },
};

const tierBadge: Record<string, { classes: string; label: string }> = {
  free: { classes: 'bg-text-secondary/10 text-text-secondary', label: 'Free' },
  pro: { classes: 'bg-accent/10 text-accent', label: 'Pro' },
  enterprise: { classes: 'bg-violet/10 text-violet', label: 'Enterprise' },
};

const PLAN_RANK: Record<string, number> = { free: 1, pro: 2, enterprise: 3 };
const planRank = (p?: string) => PLAN_RANK[p || 'free'] || 1;

// ── Helper: build default config from schema ──

function defaultsFromSchema(schema: ConfigField[]): Record<string, unknown> {
  const cfg: Record<string, unknown> = {};
  for (const f of schema) {
    cfg[f.key] = f.default;
  }
  return cfg;
}

// ── Dynamic config field renderer ──

function ConfigFieldRenderer({
  field,
  secret = false,
  configured = false,
  value,
  onChange,
}: {
  field: ConfigField;
  secret?: boolean;
  configured?: boolean;
  value: unknown;
  onChange: (key: string, val: unknown) => void;
}) {
  const tr = useTranslations('skillsConfig');
  const L = useLocalized();
  const label = L(field.label, field.label_en);
  if (field.type === 'array' && field.items) {
    const rows: Record<string, unknown>[] = Array.isArray(value) ? value : [];
    return <fieldset className="min-w-0 space-y-3"><legend>{label}</legend>
      {rows.map((row, index) => <div key={index} className="space-y-2 rounded-lg border border-border p-3">
        {field.items?.map(child => <ConfigFieldRenderer key={child.key} field={child} value={row?.[child.key]}
          onChange={(key, val) => onChange(field.key, rows.map((entry, i) => i === index ? { ...entry, [key]: val } : entry))} />)}
        <button type="button" className="text-danger text-sm" onClick={() => onChange(field.key, rows.filter((_, i) => index !== i))}>{L('移除此项','Remove item')}</button>
      </div>)}
      <button type="button" className="text-sm text-accent" onClick={() => onChange(field.key, [...rows, {}])}>{L('新增一项','Add item')}</button>
    </fieldset>;
  }
  if (field.type === 'array') {
    const items = (Array.isArray(value) ? value : []) as string[];
    return (
      <div className="space-y-1.5">
        <label className="text-sm font-medium">{L(field.label, field.label_en)}</label>
        {(field.hint || field.hint_en) && <p className="text-[11px] text-text-muted">{L(field.hint, field.hint_en)}</p>}
        <div className="flex flex-wrap gap-1.5">
          {items.map((item, idx) => (
            <span
              key={idx}
              className="inline-flex items-center gap-1 px-2 py-1 rounded-md bg-tertiary text-xs"
            >
              {item}
              <button
                onClick={() => {
                  const next = items.filter((_, i) => i !== idx);
                  onChange(field.key, next);
                }}
                className="text-text-muted hover:text-danger"
              >
                <X className="w-3 h-3" />
              </button>
            </span>
          ))}
        </div>
        <input
          type="text" aria-label={label}
          placeholder={L(field.placeholder, field.placeholder_en) || tr('arrayPlaceholder')}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              const val = (e.target as HTMLInputElement).value.trim();
              if (val && !items.includes(val)) {
                onChange(field.key, [...items, val]);
                (e.target as HTMLInputElement).value = '';
              }
            }
          }}
          className="w-full px-3 py-1.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
        />
      </div>
    );
  }

  if (field.type === 'toggle') {
    return (
      <div className="flex items-center justify-between">
        <div>
          <label className="text-sm font-medium">{L(field.label, field.label_en)}</label>
          {(field.hint || field.hint_en) && <p className="text-[11px] text-text-muted mt-0.5">{L(field.hint, field.hint_en)}</p>}
        </div>
        <button
          role="switch" aria-label={label} aria-checked={!!value} onClick={() => onChange(field.key, !value)}
          className={cn(
            'relative w-10 h-[22px] rounded-[11px] transition-colors cursor-pointer',
            value ? 'bg-success' : 'bg-border-light',
          )}
        >
          <span
            className={cn(
              'absolute top-[3px] w-4 h-4 rounded-full bg-white shadow-sm transition-all',
              value ? 'left-[21px]' : 'left-[3px]',
            )}
          />
        </button>
      </div>
    );
  }

  if (field.type === 'text') {
    return (
      <div className="space-y-1.5">
        <label className="text-sm font-medium">{L(field.label, field.label_en)}</label>
        <input
          aria-label={label} type={secret ? 'password' : 'text'}
          autoComplete={secret ? 'new-password' : undefined}
          value={(value ?? '') as string}
          onChange={(e) => onChange(field.key, e.target.value)}
          placeholder={configured ? L('已配置，留空保留原值','Configured, leave blank to keep') : L(field.placeholder, field.placeholder_en)}
          className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
        />
        {(field.hint || field.hint_en) && <p className="text-[11px] text-text-muted">{L(field.hint, field.hint_en)}</p>}
      </div>
    );
  }

  if (field.type === 'textarea') {
    return (
      <div className="space-y-1.5">
        <label className="text-sm font-medium">{L(field.label, field.label_en)}</label>
        <textarea aria-label={label}
          value={(value ?? '') as string}
          onChange={(e) => onChange(field.key, e.target.value)}
          placeholder={L(field.placeholder, field.placeholder_en)}
          rows={4}
          className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent resize-none"
        />
        {(field.hint || field.hint_en) && <p className="text-[11px] text-text-muted">{L(field.hint, field.hint_en)}</p>}
      </div>
    );
  }

  if (field.type === 'number') {
    return (
      <div className="space-y-1.5">
        <label className="text-sm font-medium">{L(field.label, field.label_en)}</label>
        <input
          type="number" aria-label={label} step={field.key === 'temperature' ? 0.1 : 1}
          value={value !== undefined ? Number(value) : (field.default as number)}
          onChange={(e) => onChange(field.key, Number(e.target.value))}
          min={field.min}
          max={field.max}
          className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
        />
        {(field.hint || field.hint_en) && <p className="text-[11px] text-text-muted">{L(field.hint, field.hint_en)}</p>}
      </div>
    );
  }

  if (field.type === 'select') {
    return (
      <div className="space-y-1.5">
        <label className="text-sm font-medium">{L(field.label, field.label_en)}</label>
        <select aria-label={label}
          value={(value ?? field.default) as string}
          onChange={(e) => onChange(field.key, e.target.value)}
          className="w-full px-3 py-2 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
        >
          {field.default == null && <option value="">{L('使用默认值','Default')}</option>}
          {field.options?.map((opt) => (
            <option key={opt.value} value={opt.value}>{L(opt.label, opt.label_en)}</option>
          ))}
        </select>
        {(field.hint || field.hint_en) && <p className="text-[11px] text-text-muted">{L(field.hint, field.hint_en)}</p>}
      </div>
    );
  }

  if (field.type === 'richtext') {
    return (
      <div className="space-y-1.5">
        <label className="text-sm font-medium">{L(field.label, field.label_en)}</label>
        <RichContentEditor
          value={(value as string) || ''}
          onChange={(html) => onChange(field.key, html)}
          placeholder={L(field.placeholder, field.placeholder_en)}
          height={240}
        />
        {(field.hint || field.hint_en) && <p className="text-[11px] text-text-muted">{L(field.hint, field.hint_en)}</p>}
      </div>
    );
  }

  return null;
}

// ── Main Page ──

export default function SkillConfigPage() {
  const tr = useTranslations('skillsConfig');
  const L = useLocalized();
  const params = useParams();
  const botId = params.botId as string;
  const chatId = params.chatId as string;

  const [defs, setDefs] = useState<SkillDef[]>([]);
  const [chats, setChats] = useState<Chat[]>([]);
  const [instances, setInstances] = useState<SkillInstance[]>([]);
  const [chatName, setChatName] = useState('');
  const [botName, setBotName] = useState('');
  const [expanded, setExpanded] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState<string | null>(null);
  const [impact, setImpact] = useState<(SkillImpact & {id: string}) | null>(null);
  const [busy, setBusy] = useState(false);

  const requirement = (key: string) => ({
    can_delete_messages: L('删除消息', 'Delete messages'),
    can_restrict_members: L('限制成员', 'Restrict members'),
    'skill:warn-system': L('请先启用警告系统', 'Enable the warning system first'),
    'credential:api_key': L('请先填写 API 密钥', 'Enter an API key first'),
    telegram_unavailable: L('无法核验 Telegram 权限，请稍后重试', 'Cannot verify Telegram permissions. Try again later.'),
  }[key] || key);

  const previewToggle = async (id: string) => {
    setBusy(true);
    setImpact(null);
    try {
      const existing = instances.some(i => i.skill_id === id);
      const config = existing ? undefined : { ...localConfigs[id] };
      // Only presence is needed for preview. Send credentials on explicit save only.
      if (config) for (const key of defs.find(d => d.id === id)?.secret_fields || []) {
        config[key] = String(config[key] || '').trim() ? 'configured' : '';
      }
      setImpact({ ...await getSkillImpact(botId, chatId, id, config), id });
    } catch {
      // The API interceptor reports the failure. Do not toggle without a preview.
    } finally {
      setBusy(false);
    }
  };

  const [userPlan, setUserPlan] = useState<string>('free');
  const [isAdmin, setIsAdmin] = useState(false);

  const [localConfigs, setLocalConfigs] = useState<Record<string, Record<string, unknown>>>({});

  useEffect(() => {
    Promise.all([
      listSkillDefinitions(),
      getSkillInstances(botId, chatId),
      listBots(),
      getBotChats(botId),
      me().catch(() => ({ plan: 'free', role: 'user' })),
    ])
      .then(([defsData, instData, botsData, chatsData, meData]) => {
        const meUser = meData as { plan?: string; role?: string };
        if (meUser?.plan) setUserPlan(meUser.plan);
        if (meUser?.role === 'admin') setIsAdmin(true);
        setDefs(defsData || []);
        setChats(chatsData || []);
        setInstances(instData || []);
        const bot = botsData.find((b: { id: string; first_name: string }) => b.id === botId);
        setBotName(bot?.first_name || '');
        const chat = chatsData.find((c: { id: number | string; title: string }) => String(c.id) === chatId);
        setChatName(chat?.title || '');

        const configs: Record<string, Record<string, unknown>> = {};
        for (const def of defsData || []) {
          const inst = instData?.find((i: SkillInstance) => i.skill_id === def.id);
          const instConfig = inst?.config;
          const schema = def.config_schema || [];
          if (instConfig && typeof instConfig === 'object' && Object.keys(instConfig).length > 0) {
            const merged = defaultsFromSchema(schema);
            Object.assign(merged, instConfig);
            configs[def.id] = merged;
          } else {
            configs[def.id] = defaultsFromSchema(schema);
          }
        }
        setLocalConfigs(configs);
      })
      .catch(() => {
        setError(tr('loadFailed'));
      })
      .finally(() => setLoading(false));
  }, [botId, chatId]);

  const handleToggle = async (skillId: string, currentEnabled: boolean) => {
    const newEnabled = !currentEnabled;
    const config = localConfigs[skillId] || defaultsFromSchema(
      defs.find((d) => d.id === skillId)?.config_schema || []
    );
    let saved: SkillInstance;
    setBusy(true);
    try {
      saved = await toggleSkill(botId, chatId, skillId, newEnabled, newEnabled && !instances.some(i => i.skill_id === skillId) ? config : undefined);
      setImpact(null);
      window.dispatchEvent(new Event('tbh:skills'));
    } catch {
      return; // The API interceptor shows the failure and request ID.
    } finally {
      setBusy(false);
    }
    setInstances((prev) => {
      const exists = prev.find((i) => i.skill_id === skillId);
      if (exists) {
        return prev.map((i) => i.skill_id === skillId ? saved : i);
      }
      return [...prev, saved];
    });
    const fields = defs.find(d => d.id === skillId)?.config_schema || [];
    setLocalConfigs(prev => ({ ...prev, [skillId]: { ...defaultsFromSchema(fields), ...saved.config } }));
  };

  const handleConfigChange = (skillId: string, key: string, value: unknown) => {
    setImpact(null);
    setLocalConfigs((prev) => ({
      ...prev,
      [skillId]: { ...prev[skillId], [key]: value },
    }));
  };

  const handleSaveConfig = async (skillId: string) => {
    const config = localConfigs[skillId];
    setSaving(skillId);
    let response;
    try {
      response = await updateSkillConfig(botId, chatId, skillId, config);
    } catch {
      return;
    } finally {
      setSaving(null);
    }
    const savedConfig = { ...config };
    for (const key of defs.find(d => d.id === skillId)?.secret_fields || []) delete savedConfig[key];
    setLocalConfigs((prev) => ({ ...prev, [skillId]: savedConfig }));
    setInstances((prev) => prev.map((i) => i.skill_id === skillId ? { ...i, config: savedConfig, has_secret: response.has_secret } : i));
  };

  const userPlanLabel = (p: string) =>
    ({ free: tr('plan.free'), pro: tr('plan.pro'), enterprise: tr('plan.enterprise') }[p] || p);

  // 按当前用户会员等级过滤：管理员可见全部；普通用户仅显示 min_plan 不高于自身等级的技能
  const visibleDefs = isAdmin
    ? defs
    : defs.filter((d) => planRank(d.min_plan) <= planRank(userPlan));
  const hiddenCount = defs.length - visibleDefs.length;

  if (loading) {
    return <AppShell title={tr('title')}><div className="text-sm text-text-muted">{tr('loading')}</div></AppShell>;
  }

  if (error) {
    return (
      <AppShell title={tr('title')} subtitle={`${botName} · ${chatName}`}>
        <div className="bg-card border border-border rounded-card p-8 text-center">
          <div className="text-4xl mb-3">⚙️</div>
          <p className="text-sm text-text-secondary">{error}</p>
        </div>
      </AppShell>
    );
  }

  return (
    <AppShell title={tr('title')} subtitle={`${botName} · ${chatName} · ${tr('tagline')}`}>
      {/* Header info */}
      <div className="mb-6 flex items-center justify-between">
        <div>
          <h2 className="text-base font-semibold flex items-center gap-2">
            {chatName || tr('groupFallback')}
            <span className="text-[10px] px-2 py-0.5 rounded-full bg-accent/10 text-accent">{tr('badgeModular')}</span>
          </h2>
          <p className="text-xs text-text-muted mt-0.5">
            {botName} · {chatName || tr('groupFallback')} · {tr('subtitleDesc')}
          </p>
        </div>
      </div>

      <SkillCompositions key={botId+':'+chatId} botId={botId} chatId={chatId} definitions={defs} onConfigure={id => {
        setExpanded(id);
        document.getElementById('skill-'+id)?.scrollIntoView({block:'start'});
      }} onChanged={async () => {
        setImpact(null);
        window.dispatchEvent(new Event('tbh:skills'));
        const updated = await getSkillInstances(botId, chatId);
        setInstances(updated);
        setLocalConfigs(prev => {
          const next = {...prev};
          for (const item of updated) {
            if (!instances.some(existing => existing.skill_id === item.skill_id)) {
              next[item.skill_id] = {...next[item.skill_id], ...item.config};
            }
          }
          return next;
        });
      }} />

      {/* Skill cards grid */}
      <div className="space-y-3">
        {hiddenCount > 0 && (
          <div className="text-[11px] text-text-muted">
            {tr('hiddenNotice', { plan: userPlanLabel(userPlan), count: hiddenCount })}
          </div>
        )}
        {visibleDefs.length === 0 ? (
          <div className="bg-card border border-border rounded-card p-8 text-center">
            <p className="text-sm text-text-secondary">{tr('noSkills')}</p>
          </div>
        ) : (
          visibleDefs.map((def) => {
            const Icon = iconMap[def.icon] || Zap;
            const colors = iconColors[def.id] || { bg: 'rgba(100,116,139,0.1)', color: 'var(--text-secondary)' };
            const instance = instances.find((i) => i.skill_id === def.id);
            const isEnabled = instance?.enabled || false;
            const isExpanded = expanded === def.id;
            const schema = def.config_schema || [];
            const commands = def.commands_meta || [];
            const localCfg = localConfigs[def.id] || {};

            return (
              <div key={def.id} id={'skill-'+def.id} className="scroll-mt-20">
                {/* Skill card */}
                <div
                  className={cn(
                    'bg-card border rounded-card shadow-sm p-4 transition-all cursor-pointer',
                    isEnabled ? 'border-success bg-success/3' : 'border-border',
                  )}
                  onClick={() => setExpanded(isExpanded ? null : def.id)}
                >
                  <div className="flex items-start justify-between">
                    <div className="flex items-center gap-3">
                      <div className="w-9 h-9 rounded-lg flex items-center justify-center" style={{ background: colors.bg }}>
                        <Icon className="w-4.5 h-4.5" style={{ color: colors.color }} />
                      </div>
                      <div>
                        <div className="text-sm font-semibold">{L(def.name, def.name_en)}</div>
                        <div className="text-[11px] text-text-secondary">{L(def.description, def.description_en)}</div>
                      </div>
                    </div>
                    <div className="flex items-center gap-3">
                      <span className={`text-[9px] px-1.5 py-0.5 rounded ${tierBadge[def.tier]?.classes || tierBadge.free.classes}`}>
                        {tierBadge[def.tier]?.label || tierBadge.free.label}
                      </span>
                      <button
                        role="switch"
                        aria-label={L(def.name, def.name_en)}
                        aria-checked={isEnabled}
                        disabled={busy}
                        onClick={(e) => { e.stopPropagation(); void previewToggle(def.id); }}
                        className={cn(
                          'relative w-10 h-[22px] rounded-[11px] transition-colors cursor-pointer',
                          isEnabled ? 'bg-success' : 'bg-border-light',
                        )}
                      >
                        <span
                          className={cn(
                            'absolute top-[3px] w-4 h-4 rounded-full bg-white shadow-sm transition-all',
                            isEnabled ? 'left-[21px]' : 'left-[3px]',
                          )}
                        />
                      </button>
                      {isExpanded ? <ChevronUp className="w-4 h-4 text-text-muted" /> : <ChevronDown className="w-4 h-4 text-text-muted" />}
                    </div>
                  </div>
                </div>

                {impact?.id === def.id && (
                  <section className="mt-2 rounded-card border border-border bg-card p-4 text-sm space-y-2 break-words" aria-live="polite">
                    <h3 className="font-semibold">{L('变更影响', 'Impact')} · {L(def.name, def.name_en)}</h3>
                    <p>{L('技能命令', 'Skill commands')} · {impact.commands.join(' · ') || '—'}</p>
                    <p>{L('Studio 草稿引用', 'Studio draft references')} · {impact.draft?.join(' · ') || '—'}</p>
                    <p>{L('Studio 已发布引用', 'Published Studio references')} · {impact.published?.join(' · ') || '—'}</p>
                    <p>{L('关联的启用规则', 'Active automations')} · {impact.automations?.join(' · ') || '—'}</p>
                    {impact.incomplete && <p role="alert">{L('部分编排无法解析，请先检查自动化和 Studio。', 'Some references could not be resolved. Check automations and Studio.')}</p>}
                    {impact.orchestration_24h && <p>{L('24 小时内编排投递', 'Orchestration · 24h')} · {L('成功', 'Sent')} {impact.orchestration_24h.sent} · {L('失败', 'Failed')} {impact.orchestration_24h.failed}</p>}
                    <p>{L('已开启的命令实例', 'Active command instances')} · {impact.tasks}</p>
                    {!!impact.preflight?.permissions?.length && <p>{L('所需 Telegram 权限', 'Telegram permissions')} · {impact.preflight.permissions.map(requirement).join(' · ')}</p>}
                    {!!impact.preflight?.missing.length && <p role="alert" className="font-semibold">{L('未满足的启用条件', 'Missing requirements')} · {impact.preflight.missing.map(requirement).join(' · ')}</p>}
                    <p className="text-text-secondary">{L('保留配置和菜单布局。已发布的 Telegram 命令将在后台同步。', 'Settings and layout are kept. Published Telegram commands sync in the background.')}</p>
                    <div className="flex flex-wrap gap-3">
                      <button disabled={busy || (!isEnabled && !!impact.preflight?.missing.length)} className="rounded-lg bg-accent text-white px-4 py-2" onClick={() => void handleToggle(def.id, isEnabled)}>
                        {isEnabled ? L('确认暂停', 'Pause skill') : L('确认启用', 'Enable skill')}
                      </button>
                      <button disabled={busy} onClick={() => setImpact(null)}>{L('取消', 'Cancel')}</button>
                    </div>
                  </section>
                )}
                {/* Expanded config panel */}
                {isExpanded && (
                  <div className="bg-card border border-t-0 border-border rounded-b-card p-4 -mt-1">
                    {schema.length > 0 ? (
                      <div className="space-y-4">
                        {schema.map((field) => (
                          <ConfigFieldRenderer
                            key={field.key}
                            field={field}
                            secret={def.secret_fields?.includes(field.key)}
                            configured={!!instance?.has_secret?.[field.key]}
                            value={localCfg[field.key]}
                            onChange={(key, val) => handleConfigChange(def.id, key, val)}
                          />
                        ))}
                      </div>
                    ) : (
                      <div className="text-sm text-text-muted">
                        {tr('noConfigurable')}
                      </div>
                    )}

                    {schema.length > 0 && (
                      <div className="mt-4">
                        <button
                          onClick={() => instance ? handleSaveConfig(def.id) : previewToggle(def.id)}
                          disabled={saving === def.id}
                          className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50"
                        >
                          {saving === def.id ? tr('saving') : instance ? tr('saveConfig') : L('预览并启用', 'Preview and enable')}
                        </button>
                      </div>
                    )}

                    {schema.length > 0 && <SkillVersions botId={botId} chatId={chatId} skill={def} config={localCfg} chats={chats} load={value => {
                      setImpact(null);
                      setLocalConfigs(prev => ({...prev, [def.id]: {...defaultsFromSchema(schema), ...value}}));
                    }} />}
                    {commands.length > 0 && (
                      <div className="mt-4 pt-4 border-t border-border">
                        <h4 className="text-sm font-semibold mb-2">{tr('availableCommands')}</h4>
                        <div className="space-y-1">
                          {commands.map((cmd) => (
                            <div key={cmd.name} className="text-[12px] text-text-secondary">
                              <span className="font-mono text-accent">/{cmd.name}</span>
                              <span className="mx-1">—</span>
                              <span>{L(cmd.description, cmd.description_en)}</span>
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
                    {def.id === 'commerce' && isEnabled && <CommerceManager botId={botId} chatId={chatId} />}
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>
    </AppShell>
  );
}
