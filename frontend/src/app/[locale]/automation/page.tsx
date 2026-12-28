'use client';

import { useEffect, useState, useMemo } from 'react';
import AppShell from '@/components/layout/AppShell';
import RuleFlowEditor from './RuleFlowEditor';
import RuleVersions, {type Revision} from './RuleVersions';
import StudioLab from '@/components/automation/StudioLab';
import ActionListEditor, {
  newAction as makeAction,
  serializeActions,
  countActions,
  type Action,
  type ActionEditorCtx,
} from './ActionListEditor';
import { skillDiagnostic } from '@/lib/skillDiagnostics';
import api, { listBots, me, getRuleSchemas, getSkillInstances } from '@/lib/api';
import type { RuleSchemas, SchemaParamSpec, SkillInstance } from '@/lib/types';
import { cn } from '@/lib/utils';
import { TIMEZONE_OPTIONS, detectBrowserTimezone } from '@/lib/timezones';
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
  Key,
} from 'lucide-react';
import { useTranslations, useLocale } from 'next-intl';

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
// Action 类型统一由 ActionListEditor 导出（含 M3 on_error / M4 branch）
export interface Rule {
  lifecycle_status?:string;
  published_version?:number;
  has_pending?: boolean;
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

interface Credential {
  id: string;
  name: string;
  kind: string;
  preview: string;
  has_value: boolean;
}



export default function AutomationPage() {
  const tr = useTranslations('automation');
  const locale = useLocale();
  const zh = locale === 'zh-CN';
  const [schemas, setSchemas] = useState<RuleSchemas | null>(null);
  const [visualMode, setVisualMode] = useState(false);

  // i18n 文案解析：优先用既有语言包 key（切换语言即时生效），缺失回退后端双语文案。
  const pickLabel = (key: string | undefined, zh: string | undefined, en: string | undefined): string => {
    const fallback = locale === 'zh-CN' ? (zh || en || '') : (en || zh || '');
    if (!key) return fallback;
    const t = tr(key);
    return t === key ? fallback : t;
  };

  // ---- 兜底常量：仅 schemas 未加载完成时使用，保证表单在加载间隙不崩 ----
  const FALLBACK_TRIGGERS = [
    { value: 'message', label: tr('trig.message'), desc: tr('trig.messageDesc') },
    { value: 'member_join', label: tr('trig.memberJoin'), desc: tr('trig.memberJoinDesc') },
    { value: 'member_leave', label: tr('trig.memberLeave'), desc: tr('trig.memberLeaveDesc') },
    { value: 'scheduled', label: tr('trig.scheduled'), desc: tr('trig.scheduledDesc') },
    { value: 'callback_query', label: tr('trig.callbackQuery'), desc: tr('trig.callbackQueryDesc') },
    { value: 'edited_message', label: tr('trig.editedMessage'), desc: tr('trig.editedMessageDesc') },
    { value: 'poll', label: tr('trig.poll'), desc: tr('trig.pollDesc') },
  ];
  const FALLBACK_FIELDS = [
    { value: 'text', label: tr('field.text') },
    { value: 'caption', label: tr('field.caption') },
    { value: 'username', label: tr('field.username') },
    { value: 'user_id', label: tr('field.userId') },
    { value: 'first_name', label: tr('field.firstName') },
    { value: 'last_name', label: tr('field.lastName') },
    { value: 'message_type', label: tr('field.messageType') },
  ];
  const FALLBACK_OPERATORS = [
    { value: 'contains', label: tr('op.contains'), needsValue: true },
    { value: 'equals', label: tr('op.equals'), needsValue: true },
    { value: 'regex', label: tr('op.regex'), needsValue: true },
    { value: 'starts_with', label: tr('op.startsWith'), needsValue: true },
    { value: 'ends_with', label: tr('op.endsWith'), needsValue: true },
    { value: 'is_empty', label: tr('op.isEmpty'), needsValue: false },
    { value: 'is_not_empty', label: tr('op.isNotEmpty'), needsValue: false },
  ];
  const FALLBACK_ACTIONS: { value: string; label: string; desc: string; params: SchemaParamSpec[]; is_branch?: boolean }[] = [
    { value: 'delete_message', label: tr('act.delete'), desc: tr('act.deleteDesc'), params: [] },
    { value: 'reply', label: tr('act.reply'), desc: tr('act.replyDesc'), params: [{ key: 'text', type: 'text', label_zh: tr('cfg.replyText'), label_en: tr('cfg.replyText'), placeholder_zh: tr('cfg.replyPlaceholder'), placeholder_en: tr('cfg.replyPlaceholder') }] },
    { value: 'send_to_chat', label: tr('act.sendToChat'), desc: tr('act.sendToChatDesc'), params: [{ key: 'text', type: 'text', label_zh: tr('cfg.sendText'), label_en: tr('cfg.sendText'), placeholder_zh: tr('cfg.sendPlaceholder'), placeholder_en: tr('cfg.sendPlaceholder') }] },
    { value: 'mute', label: tr('act.mute'), desc: tr('act.muteDesc'), params: [{ key: 'duration', type: 'number', label_zh: tr('cfg.muteDuration'), label_en: tr('cfg.muteDuration'), default: 3600 }] },
    { value: 'warn', label: tr('act.warn'), desc: tr('act.warnDesc'), params: [{ key: 'reason', type: 'text', label_zh: tr('cfg.warnReason'), label_en: tr('cfg.warnReason'), default: tr('cfg.warnReasonDefault') }] },
    { value: 'kick', label: tr('act.kick'), desc: tr('act.kickDesc'), params: [] },
    { value: 'ban', label: tr('act.ban'), desc: tr('act.banDesc'), params: [] },
    { value: 'forward', label: tr('act.forward'), desc: tr('act.forwardDesc'), params: [{ key: 'target_chat', type: 'text', label_zh: tr('cfg.forwardTarget'), label_en: tr('cfg.forwardTarget'), placeholder_zh: tr('cfg.forwardPlaceholder'), placeholder_en: tr('cfg.forwardPlaceholder') }] },
    { value: 'webhook', label: tr('act.webhook'), desc: tr('act.webhookDesc'), params: [
      { key: 'url', type: 'text', label_zh: tr('cfg.webhookUrl'), label_en: tr('cfg.webhookUrl'), placeholder_zh: tr('cfg.webhookUrlPlaceholder'), placeholder_en: tr('cfg.webhookUrlPlaceholder') },
      { key: 'method', type: 'text', label_zh: tr('cfg.webhookMethod'), label_en: tr('cfg.webhookMethod'), default: tr('cfg.webhookMethodDefault') },
      { key: 'sign_secret', type: 'text', label_zh: tr('cfg.webhookSecret'), label_en: tr('cfg.webhookSecret'), placeholder_zh: tr('cfg.webhookSecretPlaceholder'), placeholder_en: tr('cfg.webhookSecretPlaceholder') },
      { key: 'body_template', type: 'text', label_zh: tr('cfg.webhookBody'), label_en: tr('cfg.webhookBody'), placeholder_zh: tr('cfg.webhookBodyPlaceholder'), placeholder_en: tr('cfg.webhookBodyPlaceholder') },
    ] },
  ];

  // 由后端 /rule-schemas 派生的唯一数据源（加载完成后即覆盖兜底常量）
  const schemaTriggers = useMemo(() => (schemas?.triggers || []).map((t) => ({
    value: t.type,
    label: pickLabel(t.i18n_key, t.label_zh, t.label_en),
    desc: pickLabel(t.desc_i18n_key, t.desc_zh, t.desc_en),
    variables: t.template_variables || [],
  })), [schemas, locale]);
  const schemaFields = useMemo(() => (schemas?.fields || []).map((f) => ({
    value: f.value,
    label: pickLabel(f.i18n_key, f.label_zh, f.label_en),
  })), [schemas, locale]);
  const schemaOperators = useMemo(() => (schemas?.operators || []).map((o) => ({
    value: o.value,
    label: pickLabel(o.i18n_key, o.label_zh, o.label_en),
    needsValue: o.needs_value,
  })), [schemas, locale]);
  const schemaActions = useMemo(() => (schemas?.actions || []).map((a) => ({
    value: a.type,
    label: pickLabel(a.i18n_key, a.label_zh, a.label_en),
    desc: pickLabel(a.desc_i18n_key, a.desc_zh, a.desc_en),
    params: a.params || [],
    is_branch: !!a.is_branch,
  })), [schemas, locale]);

  const TRIGGERS = schemas ? schemaTriggers : FALLBACK_TRIGGERS;
  const FIELDS = schemas ? schemaFields : FALLBACK_FIELDS;
  const OPERATORS = schemas ? schemaOperators : FALLBACK_OPERATORS;
  const ACTIONS = schemas ? schemaActions : FALLBACK_ACTIONS;


  const TEMPLATES: { name: string; desc: string; rule: Omit<Rule, 'id' | 'enabled' | 'created_at'> & { priority: number } }[] = [
    ...[
      ['skill.captcha.passed', 'rules', zh ? '验证后展示群规' : 'Show rules after verification', zh ? '需要入群验证和群规。仅展示内容，不会要求再次确认。' : 'Requires captcha and rules. Displays the rules without a second acceptance prompt.'],
      ['skill.rules.accepted', 'checkin_rank', zh ? '确认群规后展示积分榜' : 'Welcome with the leaderboard', zh ? '需要强制确认群规和签到系统。' : 'Requires mandatory acceptance and check-in.'],
      ['skill.checkin.completed', 'lottery_status', zh ? '签到后查看抽奖' : 'Show lottery after check-in', zh ? '入账后展示抽奖状态，不会自动报名。' : 'Shows lottery status after crediting points. Does not enroll anyone.'],
      ['skill.rules.accepted', 'poll_list', zh ? '确认群规后展示投票' : 'Show polls after acceptance', zh ? '需要强制确认群规和投票系统。只展示列表，不会代为投票。' : 'Requires mandatory acceptance and polls. Lists polls without voting.'],
    ].filter(([type]) => schemaTriggers.some(t => t.value === type)).map(([type, command, name, desc]) => ({
      name, desc, rule: { name, description: desc, trigger: { type, config: {} }, conditions: [], priority: 0,
        actions: [{ type: 'call_skill', config: { command }, on_error: 'stop' }] },
    })),
    {
      name: tr('tmpl.advLinkName'),
      desc: tr('tmpl.advLinkDesc'),
      rule: {
        name: tr('tmpl.advLinkRuleName'),
        description: tr('tmpl.advLinkRuleDesc'),
        trigger: { type: 'message', config: {} },
        conditions: [{ field: 'text', operator: 'contains', value: 'http', negate: false }],
        actions: [{ type: 'delete_message', config: {} }],
        priority: 10,
      },
    },
    {
      name: tr('tmpl.welcomeName'),
      desc: tr('tmpl.welcomeDesc'),
      rule: {
        name: tr('tmpl.welcomeRuleName'),
        description: tr('tmpl.welcomeRuleDesc'),
        trigger: { type: 'member_join', config: {} },
        conditions: [],
        actions: [{ type: 'send_to_chat', config: { text: tr('tmpl.welcomeText') } }],
        priority: 0,
      },
    },
    {
      name: tr('tmpl.banWordName'),
      desc: tr('tmpl.banWordDesc'),
      rule: {
        name: tr('tmpl.banWordRuleName'),
        description: tr('tmpl.banWordRuleDesc'),
        trigger: { type: 'message', config: {} },
        conditions: [{ field: 'text', operator: 'contains', value: tr('tmpl.banWordKeyword'), negate: false }],
        actions: [
          { type: 'ban', config: {} },
          { type: 'warn', config: { reason: tr('tmpl.banWordReason') } },
        ],
        priority: 20,
      },
    },
    {
      name: tr('tmpl.linkRemindName'),
      desc: tr('tmpl.linkRemindDesc'),
      rule: {
        name: tr('tmpl.linkRemindRuleName'),
        description: tr('tmpl.linkRemindRuleDesc'),
        trigger: { type: 'message', config: {} },
        conditions: [{ field: 'text', operator: 'contains', value: 'http', negate: false }],
        actions: [{ type: 'reply', config: { text: tr('tmpl.linkRemindText') } }],
        priority: 5,
      },
    },
  ];

  const fieldLabel = (v: string) => FIELDS.find((f) => f.value === v)?.label || v;
  const opLabel = (v: string) => OPERATORS.find((o) => o.value === v)?.label || v;
  const actionLabel = (v: string) => ACTIONS.find((a) => a.value === v)?.label || v;
  const triggerLabel = (v: string) => TRIGGERS.find((t) => t.value === v)?.label || v;

  const describeCondition = (c: Condition) => {
    const op = OPERATORS.find((o) => o.value === c.operator);
    const field = fieldLabel(c.field);
    const opL = opLabel(c.operator);
    let s = c.value
      ? tr('cond.formatWithValue', { field, op: opL, value: c.value })
      : tr('cond.formatNoValue', { field, op: opL });
    return c.negate ? tr('cond.negatePrefix') + s : s;
  };

  const describeAction = (a: Action): string => {
    const base = actionLabel(a.type);
    // M4：分支动作展示「条件 → Then N / Else M」摘要，而非普通参数
    if (a.type === 'branch' && a.branch) {
      const c = a.branch.if || { source: 'message', key: '', operator: '', value: '' };
      const keyLabel = c.source === 'var' ? `$${c.key}` : fieldLabel(c.key);
      const cond = `${c.negate ? tr('cond.negatePrefix') : ''}${keyLabel} ${opLabel(c.operator)}${c.value ? ` "${c.value}"` : ''}`;
      return `${base}: ${cond} → ${tr('m4.thenLabel')} ${countActions(a.branch.then || [])} / ${tr('m4.elseLabel')} ${countActions(a.branch.else || [])}`;
    }
    const parts: string[] = [base];
    if (a.type === 'call_skill' && a.config?.command) parts.push('/' + a.config.command);
    if (a.config?.text) parts.push(tr('actDetail.detailText', { text: String(a.config.text) }));
    if (a.config?.reason) parts.push(tr('actDetail.detailReason', { reason: String(a.config.reason) }));
    if (a.config?.duration) parts.push(tr('actDetail.detailDuration', { duration: String(a.config.duration) }));
    if (a.config?.target_chat) parts.push(tr('actDetail.detailTarget', { target: String(a.config.target_chat) }));
    if (a.config?.url) parts.push(tr('actDetail.detailUrl', { url: String(a.config.url) }));
    // M3：非默认失败策略在摘要里显式标注，避免"静默中断"难以排查
    if (a.on_error === 'stop') parts.push(tr('m3.onErrorStopBadge'));
    return parts.join(' ');
  };

  const [rules, setRules] = useState<Rule[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [bots, setBots] = useState<Bot[]>([]);
  const [schemasLoading, setSchemasLoading] = useState(true);

  // Modal 状态
  const [showModal, setShowModal] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const [draftVersion, setDraftVersion] = useState<number | null>(null);
  const [versions,setVersions]=useState<Revision[]>([]);
  const [revision, setRevision] = useState(0);
  const [versionsFailed, setVersionsFailed] = useState(false);
  const [writing,setWriting]=useState('');
  const [logsFailed,setLogsFailed]=useState(false);
  const [pendingOnly,setPendingOnly]=useState(false);
  const [comments, setComments] = useState<Array<{id:string;body:string;author_name?:string;resolved:boolean}>>([]);
  const [commentBody, setCommentBody] = useState('');
  const [debugResult, setDebugResult] = useState<{issues?: Array<Record<string, unknown>>; steps?: Array<Record<string, unknown>>} | null>(null);
  const [visibleSteps, setVisibleSteps] = useState(0);
  const [debugging, setDebugging] = useState(false);
  const [focusNodeId, setFocusNodeId] = useState('');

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
  const [scheduleTz, setScheduleTz] = useState(''); // empty = inherit user base timezone
  const [userTz, setUserTz] = useState('Asia/Shanghai'); // user base timezone (from profile)
  const [chats, setChats] = useState<{ id: number; title: string }[]>([]);

  // 其它弹层
  const [showHelp, setShowHelp] = useState(false);
  const [showLogs, setShowLogs] = useState(false);
  const [logRule, setLogRule] = useState<Rule | null>(null);
  const [logs, setLogs] = useState<unknown[]>([]);
  const [logsLoading, setLogsLoading] = useState(false);

  // ============ 凭据库（M1） ============
  const [credentials, setCredentials] = useState<Credential[]>([]);
  const [credLoading, setCredLoading] = useState(false);
  const [showCredModal, setShowCredModal] = useState(false);
  const [credForm, setCredForm] = useState({ name: '', kind: 'secret', value: '' });
  const [credError, setCredError] = useState('');

  const fetchCredentials = async () => {
    setCredLoading(true);
    try {
      const res = await api.get('/credentials');
      setCredentials(Array.isArray(res.data) ? res.data : []);
    } catch {
      setCredentials([]);
    } finally {
      setCredLoading(false);
    }
  };

  const createCredential = async () => {
    setCredError('');
    if (!credForm.name.trim() || !credForm.value) {
      setCredError(tr('credNameValueRequired'));
      return;
    }
    try {
      await api.post('/credentials', { name: credForm.name.trim(), kind: credForm.kind, value: credForm.value });
      setCredForm({ name: '', kind: 'secret', value: '' });
      setShowCredModal(false);
      await fetchCredentials();
    } catch (e) {
      setCredError(tr('credCreateFailed') + (e instanceof Error ? e.message : ''));
    }
  };

  const deleteCredential = async (id: string) => {
    if (!confirm(tr('credDeleteConfirm'))) return;
    try {
      await api.delete(`/credentials/${id}`);
      setCredentials((prev) => prev.filter((c) => c.id !== id));
    } catch {
      /* ignore */
    }
  };

  useEffect(() => {
    fetchRules();
    listBots()
      .then((b) => setBots(Array.isArray(b) ? b : []))
      .catch(() => setBots([]));
    // 拉取用户基准时区，用于定时触发的默认时区
    me()
      .then((u) => setUserTz(u.timezone || detectBrowserTimezone()))
      .catch(() => setUserTz(detectBrowserTimezone()));
    // 拉取规则编辑器元数据（注册表驱动，新增动作自动出现）
    getRuleSchemas()
      .then((s) => setSchemas(s))
      .catch(() => setSchemas(null))
      .finally(() => setSchemasLoading(false));
    // 拉取凭据库（M1）：供 call_api 经 {{credential.名称}} 引用
    fetchCredentials();
  }, []);

  useEffect(() => {
    setChats([]);
    if (!scopeBot || !showModal) return;
    let current = true;
    api.get(`/bots/${scopeBot}/chats`)
      .then(res => { if (current) setChats(Array.isArray(res.data) ? res.data : []); })
      .catch(() => { if (current) setError(zh ? '无法加载群组' : 'Cannot load groups'); });
    return () => { current = false; };
  }, [showModal, scopeBot, zh]);

  const [groupSkills, setGroupSkills] = useState<SkillInstance[]>([]);
  useEffect(() => {
    setGroupSkills([]);
    if (!showModal || !scopeBot || !targetChat || !triggerType.startsWith('skill.')) return;
    let current = true;
    getSkillInstances(scopeBot, targetChat).then(rows => {
      if (current && Array.isArray(rows)) setGroupSkills(rows.filter(s => s.enabled));
    }).catch(() => { if (current) setError(zh ? '无法读取群技能' : 'Cannot load group skills'); });
    return () => { current = false; };
  }, [showModal, scopeBot, targetChat, triggerType, zh]);

  const recommendations = TEMPLATES.filter(t => {
    if (!triggerType.startsWith('skill.') || t.rule.trigger.type !== triggerType) return false;
    const source = groupSkills.find(s => s.skill_id === triggerType.split('.')[1]);
    if (!source || (source.skill_id === 'rules' && (!source.config?.force_accept || source.config?.show_on_join === false))) return false;
    const command = t.rule.actions[0].config?.command;
    const options = ACTIONS.find(a => a.value === 'call_skill')?.params?.[0]?.options;
    const target = options?.find(o => o.value === command)?.skill_id;
    return groupSkills.some(s => s.skill_id === target && (target !== 'rules' || s.config?.show_on_join === false))
      && !actions.some(a => a.type === 'call_skill' && a.config?.command === command);
  });
  useEffect(() => { setDebugResult(null); }, [triggerType, scopeBot, targetChat, conditions, actions]);

  const fetchRules = async () => {
    setLoading(true);
    try {
      setLoadError('');
      const res = await api.get('/rules');
      setRules(Array.isArray(res.data) ? res.data : []);
    } catch (e) {
      setLoadError(tr('loadFailed') + (e instanceof Error ? e.message : tr('loadFailedHint')));
      setRules([]);
    } finally {
      setLoading(false);
    }
  };

  // 动作编辑器共享上下文（表单模式与可视化 inspector 共用同一份，避免两套逻辑漂移）
  const actionCtx: ActionEditorCtx = useMemo(
    () => ({ ACTIONS, FIELDS, OPERATORS, credentials, pickLabel, tr, locale }),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [ACTIONS, FIELDS, OPERATORS, credentials, locale],
  );

  // ============ 条件/动作 编辑辅助 ============
  const updateCondition = (idx: number, patch: Partial<Condition>) => {
    setConditions((prev) => prev.map((c, i) => (i === idx ? { ...c, ...patch } : c)));
  };
  const addCondition = () =>
    setConditions((prev) => [...prev, { field: 'text', operator: 'contains', value: '', negate: false }]);
  const removeCondition = (idx: number) => setConditions((prev) => prev.filter((_, i) => i !== idx));

  const changeTrigger = (type: string) => {
    setTriggerType(type);
    if (type.startsWith('skill.') && !editingId) {
      if (conditions.length === 1 && conditions[0].field === 'text' && conditions[0].operator === 'contains' && !conditions[0].value) setConditions([]);
      if (actions.length === 1 && actions[0].type === 'delete_message') setActions([]);
    }
  };

  const runAnalysis = async () => {
    setDebugging(true);
    try {
      const res = await api.post('/automations/analyze', { definition: buildPayload(), schema_version: 2 });
      setDebugResult(res.data);
      setVisibleSteps(0);
    } finally {
      setDebugging(false);
    }
  };

  const runSimulation = async () => {
    setDebugging(true);
    try {
      const event = {
        event_type: triggerType, chat_id: Number(targetChat) || undefined,
        ...(triggerType !== 'scheduled' && { user_id: 1, username: 'preview' }),
        ...(triggerType === 'skill.commerce.paid'
          ? { order_number: 'DEMO-001', product_name: zh ? '示例商品' : 'Sample product', amount: '5.00', currency: 'USD' }
          : triggerType !== 'scheduled' && { message_id: 1, text: 'preview' }),
      };
      const res = await api.post('/automations/simulate', { definition: buildPayload(), event });
      setDebugResult(res.data);
      setVisibleSteps((res.data.steps || []).length ? 1 : 0);
    } finally {
      setDebugging(false);
    }
  };

  // 动作的增删改 / 排序 / 凭据插入已下沉到 ActionListEditor（递归支持分支内动作）

  const resetForm = () => {
    setFocusNodeId('');
    setName('');
    setDescription('');
    setScopeBot('');
    setTriggerType('message');
    setConditions([{ field: 'text', operator: 'contains', value: '', negate: false }]);
    setActions([makeAction(actionCtx)]);
    setPriority(0);
    setTargetChat('');
    setScheduleMode('interval');
    setScheduleInterval('1h');
    setScheduleAt('09:00');
    setScheduleTz('');
    setEditingId(null);
    setDraftVersion(null);
    setVersions([]);
    setComments([]);
    setCommentBody('');
    setError('');
  };

  const openCreate = () => {
    resetForm();
    setShowModal(true);
  };

  useEffect(() => {
    if (!editingId) return;
    let current = true;
    const base = '/automations/' + editingId;
    setVersionsFailed(false);
    api.get(base + '/versions').then(({data}) => {
      if (current) setVersions(Array.isArray(data) ? data : []);
    }).catch(() => { if (current) setVersionsFailed(true); });
    api.get(base + '/comments').then(({data}) => {
      if (current) setComments(Array.isArray(data) ? data : []);
    }).catch(() => { /* shared error toast */ });
    return () => { current = false; };
  }, [editingId, revision]);

  const refreshVersions = () => {
    setVersions([]);
    setRevision(n => n + 1);
    void fetchRules();
  };
  const openEdit = (rule: Rule, focus = '') => {
    setEditingId(rule.id);
    loadDefinition(rule, rule.published_version ?? (rule.lifecycle_status === 'draft' ? 1 : null), focus);
    setShowModal(true);
  };
  const loadDefinition = (rule: Revision['definition'], version: number | null, focus = '') => {
    setDraftVersion(version);
    setFocusNodeId(focus);
    if (focus) setVisualMode(true);
    setName(rule.name);
    setDescription(rule.description || '');
    setScopeBot(rule.bot_id || '');
    setTriggerType(rule.trigger?.type || 'message');
    setConditions(
      Array.isArray(rule.conditions)
        ? rule.conditions.map((c) => ({ ...c }))
        : [],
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
    setScheduleTz((tCfg.tz as string) || '');
    setError('');
  };

  const addComment = async () => {
    if (!editingId || !commentBody.trim()) return;
    await api.post(`/automations/${editingId}/comments`, { body: commentBody.trim(), version: draftVersion });
    const res = await api.get(`/automations/${editingId}/comments`);
    setComments(Array.isArray(res.data) ? res.data : []); setCommentBody('');
  };

  const applyTemplate = (t: (typeof TEMPLATES)[number]) => {
    const r = t.rule;
    resetForm();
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
    // M3/M4：递归序列化，携带 on_error 与 branch.then/else 子动作链
    const actionPayload = serializeActions(actions);

    // 定时触发：构建调度配置，条件对定时规则无意义（无来源消息），传空
    const triggerConfig: Record<string, unknown> =
      triggerType === 'scheduled'
        ? scheduleMode === 'interval'
          ? { mode: 'interval', interval: scheduleInterval }
          : { mode: 'daily', at: scheduleAt, tz: scheduleTz || userTz }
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
    if (scopeBot && targetChat.trim()) {
      const id = Number(targetChat.trim());
      if (!Number.isNaN(id)) payload.chat_id = id;
    }
    return payload;
  };

  const handleSave = async () => {
    setError('');
    if (!name.trim()) {
      setError(tr('nameRequired'));
      return;
    }
    const payload = buildPayload();
    setSaving(true);
    try {
      const {data} = editingId
        ? await api.post('/automations/' + editingId + '/drafts', {definition: payload, change_note: 'Edited in automation studio'})
        : await api.post('/rules', payload);
      setEditingId(editingId || data.id);
      setDraftVersion(data.version);
      refreshVersions();
    } catch (e: unknown) {
      const msg = e instanceof Error ? e.message : tr('retry');
      setError(tr('saveFailed') + msg);
    } finally {
      setSaving(false);
    }
  };

  const handleToggle = async (id: string, currentEnabled: boolean) => {
    const newEnabled = !currentEnabled;
    setWriting(id);
    try {
      await api.post(`/rules/${id}/toggle`, { enabled: newEnabled });
      setRules((prev) => prev.map((r) => (r.id === id ? { ...r, enabled: newEnabled } : r)));
    } catch { /* shared error toast */ } finally { setWriting(''); }
  };

  const handleDelete = async (id: string) => {
    if (!confirm(tr('confirmDelete'))) return;
    setWriting(id);
    try {
      await api.delete(`/rules/${id}`);
      setRules((prev) => prev.filter((r) => r.id !== id));
    } catch { /* shared error toast */ } finally { setWriting(''); }
  };

  // ============ 日志 ============
  const openLogs = async (rule: Rule) => {
    setLogRule(rule);
    setShowLogs(true);
    setLogsLoading(true);
    setLogsFailed(false);
    setLogs([]);
    try {
      const res = await api.get(`/rules/${rule.id}/logs`);
      setLogs(Array.isArray(res.data) ? res.data : []);
    } catch {
      setLogsFailed(true);
    } finally {
      setLogsLoading(false);
    }
  };

  const triggerDesc = TRIGGERS.find((t) => t.value === triggerType)?.desc || '';
  const pending = rules.filter(r => r.has_pending);

  return (
    <AppShell
      title={tr('title')}
      subtitle={tr('subtitle')}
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
            <HelpCircle className="w-3.5 h-3.5" />{tr('helpBtn')}</button>
        </div>
        <button
          onClick={openCreate}
          className="px-3 py-1.5 rounded-lg text-xs font-semibold text-white bg-accent hover:bg-accent-hover flex items-center gap-1.5"
        >
          <Plus className="w-3.5 h-3.5" />{tr('createBtn')}</button>
      </div>

      {/* 凭据库入口（M1）：加密存储 API Key / Token，供 call_api 经 {{credential.名称}} 引用 */}
      <div className="bg-card border border-border rounded-card shadow-sm p-4 mb-4 flex items-center justify-between gap-3">
        <div className="flex items-center gap-3 min-w-0">
          <div className="w-9 h-9 rounded-lg flex items-center justify-center bg-tertiary flex-shrink-0">
            <Key className="w-4.5 h-4.5 text-text-muted" />
          </div>
          <div className="min-w-0">
            <div className="text-sm font-semibold">{tr('credTitle')}</div>
            <p className="text-[11px] text-text-muted truncate">{tr('credSub')}</p>
          </div>
        </div>
        <button
          onClick={() => { setCredError(''); setShowCredModal(true); }}
          className="px-3 py-1.5 rounded-lg text-xs font-semibold text-white bg-accent hover:bg-accent-hover flex items-center gap-1.5 flex-shrink-0"
        >
          <Key className="w-3.5 h-3.5" />{tr('credManage')}
        </button>
      </div>

      {loading ? (
        <div className="text-sm text-text-muted">{tr('loading')}</div>
      ) : loadError ? (
        <button className="text-sm text-accent" onClick={fetchRules}>{tr('retry')}</button>
      ) : rules.length === 0 ? (
        <div className="bg-card border border-border rounded-card shadow-sm p-12 flex flex-col items-center justify-center">
          <div className="w-14 h-14 rounded-xl flex items-center justify-center bg-tertiary mb-4">
            <Zap className="w-7 h-7 text-text-muted" />
          </div>
          <h3 className="text-sm font-semibold mb-1">{tr('emptyTitle')}</h3>
          <p className="text-xs text-text-muted mb-4 text-center max-w-xs">{tr('emptyDesc')}</p>
          <button
            onClick={openCreate}
            className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover flex items-center gap-2"
          >
            <Plus className="w-4 h-4" />{tr('emptyCreate')}</button>
        </div>
      ) : (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center gap-2 text-sm text-text-secondary">
            {tr('listCount', { n: rules.length })}
            <span className="mx-2">·</span>
            <span className="text-success">{tr('listEnabled', { n: rules.filter((r) => r.enabled).length })}</span>
            <button aria-pressed={pendingOnly} className="rounded-md bg-tertiary px-2 py-1 text-xs aria-pressed:text-accent" onClick={() => setPendingOnly(!pendingOnly)}>
              {pendingOnly ? (zh ? '全部规则' : 'All rules') : (zh ? '待审批' : 'Pending review') + ' (' + pending.length + ')'}
            </button>
          </div>

          {pendingOnly && !pending.length && <p className="text-sm">{zh ? '没有待审批的规则' : 'No pending reviews'}</p>}
          {(pendingOnly ? pending : rules).map((rule) => (
            <div
              key={rule.id}
              className={cn(
                'bg-card border rounded-card shadow-sm p-4 transition-all',
                rule.enabled ? 'border-success/40' : 'border-border',
              )}
            >
              <div className="flex flex-col sm:flex-row items-start justify-between gap-3">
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
                      <span className="text-sm font-semibold break-all">{rule.name}</span>
                      {rule.lifecycle_status === 'draft' && <span className="text-xs">{zh ? '未发布草稿' : 'Unpublished draft'}</span>}
                      {rule.published_version && <span className="text-xs">v{rule.published_version}</span>}
                      {rule.has_pending && <button className="text-xs text-accent" onClick={() => openEdit(rule)}>{zh ? '待审批' : 'Pending review'}</button>}
                      <span className="text-[10px] px-1.5 py-0.5 rounded bg-accent/10 text-accent font-medium">
                        {triggerLabel(rule.trigger?.type)}
                      </span>
                      {rule.priority ? (
                        <span className="text-[10px] px-1.5 py-0.5 rounded bg-tertiary text-text-muted">
                          {tr('cardPriority', { n: rule.priority })}
                        </span>
                      ) : null}
                      {rule.bot_id ? (
                        <span className="text-[10px] px-1.5 py-0.5 rounded bg-tertiary text-text-muted">{tr('cardSpecificBot')}</span>
                      ) : null}
                    </div>
                    {rule.description ? (
                      <p className="text-xs text-text-muted mt-0.5">{rule.description}</p>
                    ) : null}

                    <div className="mt-2 grid grid-cols-1 md:grid-cols-2 gap-2">
                      <div className="bg-tertiary rounded-lg p-2.5">
                        <div className="text-[10px] font-semibold text-text-muted mb-1 uppercase tracking-wide">{tr('cardConditionsAll')}</div>
                        {rule.conditions && rule.conditions.length ? (
                          <ul className="text-[11px] text-text-secondary space-y-0.5">
                            {rule.conditions.map((c, i) => (
                              <li key={i}>· {describeCondition(c)}</li>
                            ))}
                          </ul>
                        ) : (
                          <div className="text-[11px] text-text-muted">{tr('cardNoCondition')}</div>
                        )}
                      </div>
                      <div className="bg-tertiary rounded-lg p-2.5">
                        <div className="text-[10px] font-semibold text-text-muted mb-1 uppercase tracking-wide">{tr('cardActionsSeq')}</div>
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
                    title={tr('titleLogs')}
                  >
                    <ScrollText className="w-4 h-4" />
                  </button>
                  <button
                    onClick={() => openEdit(rule)}
                    className="p-1.5 rounded-md hover:bg-tertiary transition-colors text-text-muted"
                    title={tr('titleEdit')}
                  >
                    <Pencil className="w-4 h-4" />
                  </button>
                  <button
                    onClick={() => handleDelete(rule.id)}
                    disabled={!!writing}
                    className="p-1.5 rounded-md hover:bg-tertiary transition-colors text-text-secondary hover:text-danger"
                    title={tr('titleDelete')}
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                  <button
                    onClick={() => handleToggle(rule.id, rule.enabled)}
                    disabled={!!writing || rule.lifecycle_status === 'draft'}
                    role="switch" aria-checked={rule.enabled}
                    className={cn(
                      'relative w-10 h-[22px] rounded-[11px] transition-colors cursor-pointer ml-1',
                      rule.enabled ? 'bg-success' : 'bg-border-light',
                    )}
                    title={rule.lifecycle_status === 'draft' ? (zh ? '请先审批发布' : 'Publish first') : rule.enabled ? tr('togglePause') : tr('toggleEnable')}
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
                <h3 className="text-lg font-bold">{editingId ? tr('modalEdit') : tr('modalCreate')}</h3>
                <p className="text-xs text-text-muted mt-0.5">{tr('modalSub')}</p>
                {draftVersion && <p role="status" className="text-xs text-accent">{zh ? '编辑基于' : 'Editing from'} v{draftVersion} · {zh ? '修改后另存为草稿' : 'Changes save as a new draft'}</p>}
              </div>
              <button
                onClick={() => { setShowModal(false); resetForm(); }}
                disabled={saving} aria-label={tr('cancel')}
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
                  <label className="block text-sm font-medium mb-1.5">{tr('formName')}</label>
                  <input
                    type="text"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                    placeholder={tr('formNamePlaceholder')}
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium mb-1.5">{tr('formPriority')}</label>
                  <input
                    type="number"
                    value={priority}
                    onChange={(e) => setPriority(Number(e.target.value))}
                    className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                    placeholder="0"
                  />
                  <p className="text-[11px] text-text-muted mt-1">{tr('formPriorityHint')}</p>
                </div>
              </div>

              <div>
                <label className="block text-sm font-medium mb-1.5">{tr('formDesc')}</label>
                <input
                  type="text"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                  placeholder={tr('formDescPlaceholder')}
                />
              </div>

              <div>
                <label className="block text-sm font-medium mb-1.5">{tr('formScope')}</label>
                <select
                  value={scopeBot}
                  aria-label={tr('formScope')}
                  onChange={(e) => { setScopeBot(e.target.value); setTargetChat(''); }}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                >
                  <option value="">{tr('formScopeAll')}</option>
                  {bots.map((b) => (
                    <option key={b.id} value={b.id}>
                      {b.name || b.username || b.id}
                    </option>
                  ))}
                </select>
                <p className="text-[11px] text-text-muted mt-1">{tr('formScopeHint')}</p>
              </div>

              {/* 触发器 */}
              <div className="border border-border rounded-lg p-4">
                <div className="text-xs font-semibold text-text-secondary mb-3 uppercase tracking-wide">{tr('formTriggerTitle')}</div>
                <label className="block text-sm font-medium mb-1.5">{tr('formTriggerType')}</label>
                <select
                  value={triggerType}
                  aria-label={tr('formTriggerType')}
                  onChange={(e) => changeTrigger(e.target.value)}
                  className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                >
                  {TRIGGERS.map((t) => (
                    <option key={t.value} value={t.value}>
                      {t.label}
                    </option>
                  ))}
                </select>
                <p className="text-[11px] text-text-muted mt-1.5">{triggerDesc}</p>
                {recommendations.length > 0 && <div className="mt-2 flex flex-wrap items-center gap-2 text-xs">
                  <span>{zh ? '根据本群已启用的技能，建议添加：' : 'Suggested based on enabled group skills:'}</span>
                  {recommendations.map(t => <button key={t.name} type="button" title={t.desc} className="rounded border border-border px-2 py-1 text-accent" onClick={() => setActions([...actions, ...t.rule.actions])}>+ {t.name}</button>)}
                </div>}

                {(scopeBot || triggerType === 'scheduled' || triggerType.startsWith('skill.')) && (
                  <div className="mt-3 space-y-3 border-t border-border pt-3">
                    <div>
                      <label className="block text-xs font-medium mb-1">{tr('formTargetChat')}</label>
                      {scopeBot ? (
                        <select
                          value={targetChat}
                          aria-label={tr('formTargetChat')}
                          onChange={(e) => setTargetChat(e.target.value)}
                          className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                        >
                          <option value="">{tr('formTargetChatPlaceholder')}</option>
                          {chats.map((c) => (
                            <option key={c.id} value={c.id}>
                              {c.title || String(c.id)}
                            </option>
                          ))}
                        </select>
                      ) : (
                        <p className="text-[11px] text-amber-600">{tr('formSelectBotFirst')}</p>
                      )}
                    </div>
                  </div>
                )}
                {triggerType === 'scheduled' && (
                  <div className="mt-3 space-y-3">
                    <div>
                      <label className="block text-xs font-medium mb-1">{tr('formFreq')}</label>
                      <select
                        value={scheduleMode}
                        aria-label={tr('formFreq')}
                        onChange={(e) => setScheduleMode(e.target.value as 'interval' | 'daily')}
                        className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                      >
                        <option value="interval">{tr('formFreqInterval')}</option>
                        <option value="daily">{tr('formFreqDaily')}</option>
                      </select>
                    </div>
                    {scheduleMode === 'interval' ? (
                      <div>
                        <label className="block text-xs font-medium mb-1">{tr('formInterval')}</label>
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
                          <label className="block text-xs font-medium mb-1">{tr('formTime')}</label>
                          <input
                            type="time"
                            value={scheduleAt}
                            onChange={(e) => setScheduleAt(e.target.value)}
                            className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                          />
                        </div>
                        <div>
                          <label className="block text-xs font-medium mb-1">{tr('formTimezone')}</label>
                          <select
                            value={scheduleTz}
                            aria-label={tr('formTimezone')}
                            onChange={(e) => setScheduleTz(e.target.value)}
                            className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                          >
                            <option value="">{tr('formInheritTz', { tz: userTz })}</option>
                            {(scheduleTz && !TIMEZONE_OPTIONS.includes(scheduleTz)
                              ? [scheduleTz, ...TIMEZONE_OPTIONS]
                              : TIMEZONE_OPTIONS
                            ).map((tz) => (
                              <option key={tz} value={tz}>{tz}</option>
                            ))}
                          </select>
                          <p className="text-[11px] text-text-muted mt-1">{tr('formTzHint')}</p>
                        </div>
                      </div>
                    )}
                    <p className="text-[11px] text-text-muted">{tr('formScheduledHint')}</p>
                  </div>
                )}
              </div>

              <div className="flex flex-wrap items-center gap-2 mb-3">
                <span className="text-[11px] text-text-muted">{tr('vf.mode')}</span>
                <div className="inline-flex rounded-lg border border-border overflow-hidden">
                  <button
                    type="button"
                    onClick={() => setVisualMode(false)}
                    className={`px-3 py-1 text-[11px] font-medium ${!visualMode ? 'bg-accent text-white' : 'bg-card text-text-secondary hover:bg-tertiary'}`}
                  >{tr('vf.form')}</button>
                  <button
                    type="button"
                    onClick={() => setVisualMode(true)}
                    className={`px-3 py-1 text-[11px] font-medium ${visualMode ? 'bg-accent text-white' : 'bg-card text-text-secondary hover:bg-tertiary'}`}
                  >{tr('vf.canvas')}</button>
                </div>
                <button type="button" onClick={runAnalysis} disabled={debugging} className="ml-auto px-3 py-1 text-[11px] rounded-lg border border-border bg-card hover:bg-tertiary disabled:opacity-50">{zh ? '静态分析' : 'Static analysis'}</button>
                <button type="button" onClick={runSimulation} disabled={debugging} className="px-3 py-1 text-[11px] rounded-lg bg-accent text-white disabled:opacity-50">{zh ? '模拟运行' : 'Simulate'}</button>
              </div>
              {debugResult && (
                <div className="mb-3 rounded-lg border border-border bg-tertiary/40 p-3 text-xs" aria-live="polite">
                  <div className="flex items-center justify-between"><b>{zh ? '调试结果' : 'Debugger'}</b>{debugResult.steps && visibleSteps < debugResult.steps.length && <button type="button" onClick={() => setVisibleSteps(v => v + 1)} className="text-accent">{zh ? '下一步' : 'Next step'}</button>}</div>
                  {(debugResult.issues || []).length === 0 && !debugResult.steps && <div className="mt-2 text-success">{zh ? '未发现静态问题。' : 'No static issues found.'}</div>}
                  {(debugResult.issues || []).map((issue, i) => <button type="button" key={i} onClick={() => { setFocusNodeId(String(issue.node_id || '')); setVisualMode(true); }} className="mt-2 block w-full rounded border border-border bg-card p-2 text-left"><b>{skillDiagnostic(issue.severity, zh)}</b> · {String(issue.node_id || 'workflow')} · {skillDiagnostic(issue.message || issue.code, zh)}</button>)}
                  {(debugResult.steps || []).slice(0, visibleSteps).map((step, i) => (
                    <div key={i} className="mt-2 rounded border border-border bg-card p-2">
                      <button type="button" onClick={() => { setFocusNodeId(String(step.node_id || '')); setVisualMode(true); }} className="w-full text-left">
                        <b>#{Number(step.position) + 1} {actionLabel(String(step.action_type))}</b> · {skillDiagnostic(step.status, zh)} {String((step.output as Record<string, unknown>)?.command || '')}
                      </button>
                      {!!step.error && <p className="text-danger">{skillDiagnostic(step.error, zh)}</p>}
                      <details><summary>{zh ? '输入 / 输出' : 'Input / output'}</summary><pre className="mt-1 overflow-auto text-[10px]">{JSON.stringify({ input: step.input, output: step.output }, null, 2)}</pre></details>
                    </div>
                  ))}
                </div>
              )}
              <StudioLab baseline={rules.find(r => r.id === editingId)} definition={buildPayload()} locale={locale} onResult={(value) => { setDebugResult(value as typeof debugResult); setVisibleSteps(Array.isArray(value.steps) ? value.steps.length : 0); }} />

              {visualMode ? (
                <RuleFlowEditor
                  focusNodeId={focusNodeId}
                  triggerType={triggerType}
                  triggers={TRIGGERS}
                  onTriggerTypeChange={changeTrigger}
                  conditions={conditions}
                  actions={actions}
                  onActionsChange={setActions}
                  actionCtx={actionCtx}
                  FIELDS={FIELDS}
                  OPERATORS={OPERATORS}
                  updateCondition={updateCondition}
                  addCondition={addCondition}
                  removeCondition={removeCondition}
                  tr={tr}
                  locale={locale}
                />
              ) : (
              <>
              {/* 条件 */}
              {triggerType === 'scheduled' ? (
                <div className="border border-border rounded-lg p-4">
                  <div className="text-xs font-semibold text-text-secondary uppercase tracking-wide">{tr('formConditionTitle')}</div>
                  <p className="text-[11px] text-text-muted mt-2">{tr('formConditionScheduled')}</p>
                </div>
              ) : (
                <div className="border border-border rounded-lg p-4">
                  <div className="flex items-center justify-between mb-3">
                    <div className="text-xs font-semibold text-text-secondary uppercase tracking-wide">{tr('formConditionTitleAll')}</div>
                    <button
                      onClick={addCondition}
                      className="text-[11px] px-2 py-1 rounded bg-tertiary text-accent hover:bg-accent/10 flex items-center gap-1"
                    >
                      <Plus className="w-3 h-3" />{tr('formAddCondition')}</button>
                  </div>
                  {conditions.length === 0 ? (
                    <p className="text-[11px] text-text-muted">{tr('formNoCondition')}</p>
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
                                placeholder={tr('formCompareValue')}
                              />
                            ) : (
                              <span className="text-[11px] text-text-muted flex-1">{tr('formNoValue')}</span>
                            )}
                            <label className="flex items-center gap-1 text-[11px] text-text-muted cursor-pointer">
                              <input
                                type="checkbox"
                                checked={!!c.negate}
                                onChange={(e) => updateCondition(idx, { negate: e.target.checked })}
                              />{tr('formNegate')}</label>
                            <button
                              onClick={() => removeCondition(idx)}
                              className="p-1 rounded hover:bg-danger/10 text-text-muted hover:text-danger"
                              title={tr('titleDeleteCond')}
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

              {/* 动作（M3 on_error + M4 条件分支，递归编辑器） */}
              <div className="border border-border rounded-lg p-4">
                <div className="flex items-center justify-between mb-3">
                  <div className="text-xs font-semibold text-text-secondary uppercase tracking-wide">{tr('formActionTitleSeq')}</div>
                  <span className="text-[10px] text-text-muted">{tr('m4.totalActions', { n: countActions(actions) })}</span>
                </div>
                <ActionListEditor
                  ctx={actionCtx}
                  actions={actions}
                  onChange={setActions}
                  emptyHint={tr('m4.noActionYet')}
                />
                <p className="text-[10px] text-text-muted mt-2">{tr('m3.filtersHint')}</p>
              </div>

              </>
              )}

			  {editingId && (
                <div className="space-y-4 border border-border rounded-lg p-3">
                  {versionsFailed ? <button onClick={refreshVersions} className="text-xs text-accent">{zh ? '重新加载版本' : 'Retry loading versions'}</button> :
                    <RuleVersions id={editingId} zh={zh} versions={versions} selected={draftVersion}
                      load={v => loadDefinition(v.definition, v.version)} refresh={refreshVersions} />}
                  <div className="text-xs font-semibold">{zh ? '团队评论' : 'Team comments'}</div>
                  <div className="max-h-20 overflow-auto space-y-1">
                    {comments.map(x => <p key={x.id} className="text-xs break-words"><b>{x.author_name || (zh ? '成员' : 'Member')}:</b> {x.body}</p>)}
                  </div>
                  <div className="flex gap-2">
                    <input value={commentBody} onChange={e => setCommentBody(e.target.value)} className="min-w-0 flex-1 px-2 py-1 rounded border border-border bg-secondary text-xs" aria-label={zh ? '添加评论' : 'Add comment'} placeholder={zh ? '添加评论' : 'Add comment'}/>
                    <button onClick={addComment} className="px-2 py-1 rounded bg-tertiary text-xs">{zh ? '发送' : 'Send'}</button>
                  </div>
                </div>
              )}

              <div className="flex gap-3 pt-1">
                <button
                  onClick={handleSave}
                  disabled={saving || !name.trim() || !actions.length}
                  className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover disabled:opacity-50"
                >
                  {saving ? tr('saveLoading') : (zh ? '保存为草稿' : 'Save draft')}
                </button>
                <button disabled={saving}
                  onClick={() => { setShowModal(false); resetForm(); }}
                  className="px-4 py-2 rounded-lg text-sm font-medium bg-tertiary text-text-secondary"
                >{tr('cancel')}</button>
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
                <Info className="w-5 h-5 text-accent" />{tr('helpTitle')}</h3>
              <button onClick={() => setShowHelp(false)} className="p-1.5 rounded-md hover:bg-tertiary text-text-muted">
                <X className="w-5 h-5" />
              </button>
            </div>
            <div className="p-5 space-y-4 text-sm text-text-secondary">
              {tr.rich('helpIntro', { b: (c) => <b>{c}</b> })}

              <div>
                <div className="font-semibold text-text-primary mb-1">{tr('formTriggerTitle')}</div>
                <ul className="list-disc pl-5 space-y-1">
                  <li>{tr.rich('helpTrig1', { b: (c) => <b>{c}</b> })}</li>
                  <li>{tr.rich('helpTrig2', { b: (c) => <b>{c}</b> })}</li>
                  <li>{tr.rich('helpTrig3', { b: (c) => <b>{c}</b> })}</li>
                  <li>{tr.rich('helpTrig4', { b: (c) => <b>{c}</b> })}</li>
                </ul>
              </div>

              <div>
                <div className="font-semibold text-text-primary mb-1">{tr('formConditionTitle')}</div>
                <p className="mb-1">{tr.rich('helpConditionDesc', { b: (c) => <b>{c}</b> })}</p>
                <p className="text-[11px] text-text-muted">{tr('helpConditionFields')}</p>
                <p className="text-[11px] text-text-muted">{tr('helpConditionOps')}</p>
              </div>

              <div>
                <div className="font-semibold text-text-primary mb-1">{tr('helpActionTitle')}</div>
                <ul className="list-disc pl-5 space-y-1">
                  <li>{tr.rich('helpAct1', { b: (c) => <b>{c}</b> })}</li>
                  <li>{tr.rich('helpAct2', { b: (c) => <b>{c}</b> })}</li>
                  <li>{tr.rich('helpAct3', { b: (c) => <b>{c}</b> })}</li>
                  <li>{tr.rich('helpAct4', { b: (c) => <b>{c}</b> })}</li>
                  <li>{tr.rich('helpAct5', { b: (c) => <b>{c}</b> })}</li>
                  <li>{tr.rich('helpAct6', { b: (c) => <b>{c}</b> })}</li>
                  <li>{tr.rich('helpAct7', { b: (c) => <b>{c}</b> })}</li>
                </ul>
                <p className="text-[11px] text-text-muted mt-1">{tr('helpActionNote')}</p>
              </div>

              <div>
                <div className="font-semibold text-text-primary mb-1">{tr('helpOtherTitle')}</div>
                <ul className="list-disc pl-5 space-y-1">
                  <li>{tr.rich('helpOther1', { b: (c) => <b>{c}</b> })}</li>
                  <li>{tr.rich('helpOther2', { b: (c) => <b>{c}</b> })}</li>
                  <li>{tr('helpOther3')}</li>
                </ul>
              </div>

              <div>
                <div className="font-semibold text-text-primary mb-2">{tr('helpTemplates')}</div>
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
                        <Copy className="w-3 h-3" />{tr('helpUse')}</button>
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
                <ScrollText className="w-4 h-4 text-accent" /> {tr('logsTitle', { name: logRule.name })}
              </h3>
              <button onClick={() => setShowLogs(false)} className="p-1.5 rounded-md hover:bg-tertiary text-text-muted">
                <X className="w-5 h-5" />
              </button>
            </div>
            <div className="p-4">
              {logsLoading ? (
                <div className="text-sm text-text-muted">{tr('loading')}</div>
              ) : logsFailed ? (
                <button className="text-sm text-accent" onClick={() => openLogs(logRule)}>{tr('retry')}</button>
              ) : logs.length === 0 ? (
                <div className="text-sm text-text-muted text-center py-8">{tr('logsEmpty')}</div>
              ) : (
                <div className="space-y-2">
                  {logs.map((raw, i) => {
                    const l = raw as Record<string, unknown>;
                    const failedNode = /❌ call_skill\[(action-\d+)\]/.exec(String(l.action_taken) + ' ' + String(l.detail))?.[1];
                    return (
                      <div key={i} className="bg-tertiary rounded-lg p-3 text-xs">
                        <div className="flex items-center justify-between mb-1">
                          <span className="font-semibold">
                            {l.matched ? tr('logsHit') : tr('logsMiss')}
                          </span>
                          <span className="text-text-muted">{String(l.created_at || '')}</span>
                        </div>
                        <div className="text-text-secondary">
                          {tr('logsTrigger', { type: String(l.trigger_type), user: String(l.username || l.user_id || '-') })}
                        </div>
                        {l.action_taken ? (
                          <div className="text-text-secondary">{tr('logsAction', { action: String(l.action_taken) })}</div>
                        ) : null}
                        {l.detail ? (
                          <div className="text-text-muted mt-0.5 break-all">{String(l.detail)}</div>
                        ) : null}
                        {failedNode && <button type="button" className="mt-2 text-accent" onClick={() => { setShowLogs(false); void openEdit(logRule, failedNode); }}>
                          {zh ? '定位失败节点' : 'Locate failed node'} · {failedNode}
                        </button>}
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* ============ 凭据库管理 弹层（M1） ============ */}
      {showCredModal && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4">
          <div className="bg-card border border-border rounded-card shadow-lg w-full max-w-lg max-h-[92vh] overflow-y-auto">
            <div className="flex items-center justify-between p-5 border-b border-border sticky top-0 bg-card z-10">
              <h3 className="text-lg font-bold flex items-center gap-2">
                <Key className="w-5 h-5 text-accent" />{tr('credTitle')}</h3>
              <button onClick={() => setShowCredModal(false)} className="p-1.5 rounded-md hover:bg-tertiary text-text-muted">
                <X className="w-5 h-5" />
              </button>
            </div>
            <div className="p-5 space-y-4">
              {credError && <div className="p-3 rounded-lg bg-danger/10 text-danger text-sm">{credError}</div>}

              {/* 列表 */}
              <div>
                <div className="text-xs font-semibold text-text-secondary uppercase tracking-wide mb-2">{tr('credList')}</div>
                {credLoading ? (
                  <div className="text-[11px] text-text-muted">{tr('loading')}</div>
                ) : credentials.length === 0 ? (
                  <div className="text-[11px] text-text-muted">{tr('credEmpty')}</div>
                ) : (
                  <div className="space-y-2">
                    {credentials.map((cr) => (
                      <div key={cr.id} className="flex items-center justify-between bg-tertiary rounded-lg px-3 py-2">
                        <div className="min-w-0">
                          <div className="text-xs font-semibold text-text-primary">{cr.name}</div>
                          <div className="text-[10px] text-text-muted">{tr('credKind')}: {cr.kind} · {cr.preview}</div>
                        </div>
                        <button
                          onClick={() => deleteCredential(cr.id)}
                          className="p-1 rounded hover:bg-danger/10 text-text-muted hover:text-danger flex-shrink-0"
                          title={tr('credDelete')}
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              {/* 新建 */}
              <div className="border-t border-border pt-4">
                <div className="text-xs font-semibold text-text-secondary uppercase tracking-wide mb-2">{tr('credCreate')}</div>
                <div className="space-y-2">
                  <input
                    type="text"
                    value={credForm.name}
                    onChange={(e) => setCredForm((p) => ({ ...p, name: e.target.value }))}
                    className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                    placeholder={tr('credNamePlaceholder')}
                  />
                  <select
                    value={credForm.kind}
                    onChange={(e) => setCredForm((p) => ({ ...p, kind: e.target.value }))}
                    className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                  >
                    <option value="secret">{tr('credKindSecret')}</option>
                    <option value="token">{tr('credKindToken')}</option>
                    <option value="password">{tr('credKindPassword')}</option>
                    <option value="apikey">{tr('credKindApikey')}</option>
                  </select>
                  <input
                    type="text"
                    value={credForm.value}
                    onChange={(e) => setCredForm((p) => ({ ...p, value: e.target.value }))}
                    className="w-full px-3 py-2.5 rounded-lg border border-border bg-tertiary text-sm focus:outline-none focus:border-accent"
                    placeholder={tr('credValuePlaceholder')}
                  />
                  <p className="text-[10px] text-text-muted">{tr('credValueHint')}</p>
                </div>
                <div className="flex gap-3 pt-3">
                  <button
                    onClick={createCredential}
                    className="px-4 py-2 rounded-lg text-sm font-semibold text-white bg-accent hover:bg-accent-hover"
                  >
                    {tr('credAdd')}
                  </button>
                  <button
                    onClick={() => setShowCredModal(false)}
                    className="px-4 py-2 rounded-lg text-sm font-medium bg-tertiary text-text-secondary"
                  >{tr('cancel')}</button>
                </div>
              </div>
            </div>
          </div>
        </div>
      )}

    </AppShell>
  );
}
