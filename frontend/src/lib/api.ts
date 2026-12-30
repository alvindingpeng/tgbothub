import type { InteractionConfig, InteractionSaveResult, InteractionValidateResult, InteractionVersion } from '@/lib/types';
import axios from 'axios';
import {toast} from '@/components/ToastViewport';

const api = axios.create({
  baseURL: process.env.NEXT_PUBLIC_API_BASE || '/api',
  headers: { 'Content-Type': 'application/json' },
  timeout: 15000, // 15秒超时
  withCredentials: true,
});

/** 当前语言：优先读 <html lang>，其次 cookie，兜底英文 */
function currentLocale(): string {
  if (typeof document === 'undefined') return 'en';
  const htmlLang = document.documentElement.getAttribute('lang');
  if (htmlLang) return htmlLang;
  const match = document.cookie.match(/(?:^|; )NEXT_LOCALE=([^;]+)/);
  return match ? decodeURIComponent(match[1]) : 'en';
}

/** 是否处于中文 CN 前缀路由下 */
function isCnPath(): boolean {
  if (typeof window === 'undefined') return false;
  const p = window.location.pathname;
  return p === '/CN' || p.startsWith('/CN/');
}

// 所有请求携带当前语言，后端据此返回对应语种的提示与错误信息
api.interceptors.request.use((config) => {
  config.headers = config.headers || {};
  config.headers['X-Locale'] = currentLocale();
  return config;
});

api.interceptors.response.use(
  (res) => res,
  (err) => {
    if (err.response?.status === 401) {
      if (typeof window !== 'undefined') {
        window.location.href = isCnPath() ? '/CN/login' : '/login';
      }
    }
	if (typeof window !== 'undefined' && err.response?.status !== 401) {
		const requestId=err.response?.data?.request_id||err.response?.headers?.['x-request-id'];
		toast(err.response?.data?.error||err.message||'请求失败',{kind:'error',requestId});
	}
    return Promise.reject(err);
  },
);

// ============ Auth ============
export const register = (data: { email: string; password: string; name: string }) =>
  api.post('/auth/register', data).then((r) => r.data);

export const login = (data: { email: string; password: string }) =>
  api.post('/auth/login', data).then((r) => r.data);

export const me = () => api.get('/auth/me').then((r) => r.data);

export const logout = () => api.post('/auth/logout').then((r) => r.data);

export const getWorkspaceMembers = () => api.get('/workspace/members').then((r) => r.data);
export const upsertWorkspaceMember = (data: { email: string; role: string; can_edit: boolean; can_publish: boolean }) => api.post('/workspace/members', data).then((r) => r.data);
export const removeWorkspaceMember = (id: string) => api.delete(`/workspace/members/${id}`).then((r) => r.data);
export const getWorkspaceInvites = () => api.get('/workspace/invites').then((r) => r.data);
export const createWorkspaceInvite = (email: string, role: string) => api.post('/workspace/invites', { email, role }).then((r) => r.data);
export const revokeWorkspaceInvite = (id: string) => api.delete(`/workspace/invites/${id}`).then((r) => r.data);
export const getWorkspaceActivity = () => api.get('/workspace/activity').then((r) => r.data);
export const getNotifications = () => api.get('/notifications').then((r) => r.data);
export const markNotificationRead = (id: string) => api.put(`/notifications/${id}/read`).then((r) => r.data);

// ============ Dashboard ============
export const getStats = () => api.get('/dashboard/stats').then((r) => r.data);
export const getRecentActivity = () => api.get('/dashboard/activity').then((r) => r.data);
export const getMessageTrend = (days?: number) =>
  api.get('/dashboard/trend', { params: { days: days || 14 } }).then((r) => r.data);
export const getBotStatus = () => api.get('/dashboard/bots').then((r) => r.data);

// ============ Bots ============
export const listBots = () => api.get('/bots').then((r) => r.data);
export const createBot = (data: { token: string; name?: string }) =>
  api.post('/bots', data).then((r) => r.data);
export const deleteBot = (id: string) => api.delete(`/bots/${id}`).then((r) => r.data);
export const getBotChats = (id: string) => api.get(`/bots/${id}/chats`).then((r) => r.data);
export const addChat = (botId: string, chatId: number) =>
  api.post(`/bots/${botId}/chats`, { chat_id: chatId }).then((r) => r.data);
export const toggleBotStatus = (id: string) =>
  api.post(`/bots/${id}/toggle`).then((r) => r.data);

// ============ Skills ============
export const listSkillDefinitions = () => api.get('/skills').then((r) => r.data);
export const getSkillInstances = (botId: string, chatId: string) =>
  api.get(`/bots/${botId}/chats/${chatId}/skills`).then((r) => r.data);
export type SkillImpact = {
  commands: string[]; tasks: number; draft?: string[]; published?: string[];
  automations?: string[]; incomplete?: boolean;
  orchestration_24h?: { sent: number; failed: number };
  preflight?: { permissions: string[] | null; missing: string[] };
};
export const getSkillImpact = (botId: string, chatId: string, skillId: string, config?: Record<string, unknown>) => {
  const path = `/bots/${botId}/chats/${chatId}/skills/${skillId}/impact`;
  return (config ? api.post<SkillImpact>(path, config) : api.get<SkillImpact>(path)).then(r => r.data);
};
export const toggleSkill = (botId: string, chatId: string, skillId: string, enabled: boolean, config?: Record<string, unknown>) =>
  api.post(`/bots/${botId}/chats/${chatId}/skills/${skillId}/toggle`, { enabled, config: config || {} }).then((r) => r.data);
export const updateSkillConfig = (
  botId: string,
  chatId: string,
  skillId: string,
  config: Record<string, unknown>,
) =>
  api.put(`/bots/${botId}/chats/${chatId}/skills/${skillId}/config`, config).then((r) => r.data);

const commerceBase = (botId: string, chatId: string) => `/bots/${botId}/chats/${chatId}/commerce`;
export const getCommerceStore = (botId: string, chatId: string) => api.get(`${commerceBase(botId, chatId)}/store`).then(r => r.data);
export const updateCommerceStore = (botId: string, chatId: string, data: {name:string;currency:string;enabled:boolean}) => api.put(`${commerceBase(botId, chatId)}/store`, data).then(r => r.data);
export const getCommerceCategories = (botId: string, chatId: string) => api.get(`${commerceBase(botId, chatId)}/categories`).then(r => r.data);
export const createCommerceCategory = (botId: string, chatId: string, name: string) => api.post(`${commerceBase(botId, chatId)}/categories`, {name}).then(r => r.data);
export const getCommerceProducts = (botId: string, chatId: string) => api.get(`${commerceBase(botId, chatId)}/products`).then(r => r.data);
export const createCommerceProduct = (botId: string, chatId: string, data: Record<string, unknown>) => api.post(`${commerceBase(botId, chatId)}/products`, data).then(r => r.data);
export const updateCommerceProductStatus = (botId: string, chatId: string, productId: string, status: 'published'|'archived') => api.put(`${commerceBase(botId, chatId)}/products/${productId}/status`, {status}).then(r => r.data);
export const addCommerceInventory = (botId: string, chatId: string, productId: string, items: string[]) => api.post(`${commerceBase(botId, chatId)}/products/${productId}/inventory`, {items}).then(r => r.data);
export const getCommerceOrders = (botId: string, chatId: string) => api.get(`${commerceBase(botId, chatId)}/orders`).then(r => r.data);
export const reopenCommerceDelivery = (botId: string, chatId: string, orderId: string) => api.post(`${commerceBase(botId, chatId)}/orders/${orderId}/reopen-delivery`).then(r => r.data);

// ============ Profile ============
export const changePassword = (oldPassword: string, newPassword: string) =>
  api.put('/profile/password', { old_password: oldPassword, new_password: newPassword }).then((r) => r.data);

export const updateProfile = (data: { name?: string; email?: string; timezone?: string }) =>
  api.put('/profile', data).then((r) => r.data);

export const getUsage = () =>
  api.get('/profile/usage').then((r) => r.data);

// ============ Admin ============
export const adminGetUsers = (search?: string) =>
  api.get('/admin/users', { params: search ? { search } : {} }).then((r) => r.data);

export const adminUpdateRole = (userId: string, role: string) =>
  api.put(`/admin/users/${userId}/role`, { role }).then((r) => r.data);

export const adminUpdatePlan = (userId: string, plan: string, expiresAt?: string) =>
  api.put(`/admin/users/${userId}/plan`, { plan, expires_at: expiresAt }).then((r) => r.data);

export const adminGetBots = () =>
  api.get('/admin/bots').then((r) => r.data);

export const adminGetStats = () =>
  api.get('/admin/stats').then((r) => r.data);

export const adminGetHealth = () =>
  api.get('/admin/health').then((r) => r.data);

export const adminGetAuditLogs = (limit = 100) =>
  api.get('/admin/audit-logs', { params: { limit } }).then((r) => r.data);

export const adminGetSettings = () =>
  api.get('/admin/settings').then((r) => r.data);

export const adminUpdateSettings = (settings: { key: string; value: string }[]) =>
  api.put('/admin/settings', { settings }).then((r) => r.data);

export const adminDeleteUser = (userId: string) =>
  api.delete(`/admin/users/${userId}`).then((r) => r.data);

export const adminGetOrders = () =>
  api.get('/admin/orders').then((r) => r.data);

export const adminUpdatePlanFeatures = (features: { plan: string; feature_key: string; feature_value: string }[]) =>
  api.put('/admin/plan-features', { features }).then((r) => r.data);

export const adminUpdatePlanPrices = (prices: { plan: string; period: 'monthly' | 'yearly'; currency: string; amount: number; active: boolean }[]) =>
  api.put('/admin/plan-prices', { prices }).then((r) => r.data);

export const adminGetPaymentConfigs = () =>
  api.get('/admin/payment/configs').then((r) => r.data);

export const adminUpdatePaymentConfig = (channel: string, enabled: boolean, config: Record<string, unknown>) =>
  api.put('/admin/payment/configs', { channel, enabled, config }).then((r) => r.data);

export const adminGetSkills = () =>
  api.get('/admin/skills').then((r) => r.data);

export const adminUpdateSkill = (skillId: string, enabled: boolean, minPlan?: string) =>
  api.put(`/admin/skills/${skillId}`, { enabled, min_plan: minPlan }).then((r) => r.data);

export const adminUpdateSkillCommand = (
  skillId: string,
  command: string,
  body: { description: string; usage: string; examples: string[]; rich_text: boolean; description_en?: string },
) => api.put(`/admin/skills/${skillId}/commands/${command}`, body).then((r) => r.data);

export const adminUpdateSkillI18n = (
  skillId: string,
  body: {
    name: string;
    name_en?: string;
    description: string;
    description_en?: string;
    category_name: string;
    category_name_en?: string;
  },
) => api.put(`/admin/skills/${skillId}/i18n`, body).then((r) => r.data);

// ============ Nodes（多节点管理） ============
// ============ Rule Engine Schemas ============
// 规则编辑器元数据（触发器 / 条件字段 / 操作符 / 动作及参数表单），后端注册表驱动。
export const getRuleSchemas = () =>
  api.get('/rule-schemas').then((r) => r.data) as Promise<import('@/lib/types').RuleSchemas>;

export const adminGetNodes = () =>
  api.get('/admin/nodes').then((r) => r.data);

export const adminCreateNode = (name: string, capacity: number, wireguard = false, region = '', labels: Record<string, string> = {}) =>
  api.post('/admin/nodes', { name, capacity, wireguard, region, labels }).then((r) => r.data);

export const adminUpdateNode = (
  id: string,
  body: { name?: string; capacity?: number; draining?: boolean; address?: string; region?: string; labels?: Record<string, string>; scheduling_enabled?: boolean },
) => api.put(`/admin/nodes/${id}`, body).then((r) => r.data);

export const adminGetNodeBots = (id: string) =>
  api.get(`/admin/nodes/${id}/bots`).then((r) => r.data);

export const adminGetNode = (id: string) =>
  api.get(`/admin/nodes/${id}`).then((r) => r.data);

export const adminMigrateBot = (botId: string, nodeId: string) =>
  api.post(`/admin/bots/${botId}/migrate`, { node_id: nodeId }).then((r) => r.data);

export const adminScheduleBot = (botId: string, region = '', requiredLabels: Record<string, string> = {}) =>
  api.post(`/admin/bots/${botId}/migrate`, { region, required_labels: requiredLabels }).then((r) => r.data);

export const adminGetDeadTasks = () =>
  api.get('/admin/tasks/dead').then((r) => r.data);

export const adminReplayDeadTask = (id: string) =>
  api.post(`/admin/tasks/${id}/replay`).then((r) => r.data);

export const adminDeleteNode = (id: string) =>
  api.delete(`/admin/nodes/${id}`).then((r) => r.data);

// 部署顺序：设置默认子节点 + 子节点排序（新增 Bot 自动落到默认子节点，超容量顺延）
export const adminSetDefaultNode = (id: string) =>
  api.post(`/admin/nodes/${id}/set-default`).then((r) => r.data);

export const adminRotateNodeToken = (id: string) =>
  api.post(`/admin/nodes/${id}/token/rotate`).then((r) => r.data);

export const adminReorderNodes = (ids: string[]) =>
  api.post('/admin/node-order', { ids }).then((r) => r.data);

// ============ WireGuard 内网组网 ============
export const adminGetWireGuard = () =>
  api.get('/admin/wireguard').then((r) => r.data);

export const adminGetNodeWireGuard = (id: string) =>
  api.get(`/admin/nodes/${id}/wireguard`).then((r) => r.data);

export const adminAddNodePeer = (
  id: string,
  body: { public_key: string; endpoint?: string; node_ip?: string },
) => api.post(`/admin/nodes/${id}/wireguard`, body).then((r) => r.data);

export const adminRemoveNodePeer = (id: string) =>
  api.delete(`/admin/nodes/${id}/wireguard`).then((r) => r.data);

// ============ 监控与告警 ============
export const adminGetMonitorAlerts = () =>
  api.get('/admin/monitor/alerts').then((r) => r.data);

export const adminGetMigration = (id: string) =>
  api.get(`/admin/migrations/${id}`).then((r) => r.data);

export const adminTestMonitorAlert = () =>
  api.post('/admin/monitor/test').then((r) => r.data);

// ============ Plans & Payment ============
export const getPlans = () =>
  api.get('/plans').then((r) => r.data);

export const getPaymentConfigs = () =>
  api.get('/payment/configs').then((r) => r.data);

export const createOrder = (plan: string, channel: string, period: 'monthly' | 'yearly' = 'monthly') =>
  api.post('/orders', { plan, channel, period }).then((r) => r.data);

export const getBilling = () =>
  api.get('/billing').then((r) => r.data);

export const cancelSubscription = () =>
  api.post('/billing/subscription/cancel').then((r) => r.data);

export const getMyOrders = () =>
  api.get('/profile/orders').then((r) => r.data);

// ============ Commands ============
export const getCommands = (botId: string, chatId: string) =>
  api.get(`/bots/${botId}/chats/${chatId}/commands`).then((r) => r.data);

export const updateCommands = (botId: string, chatId: string, commands: unknown[]) =>
  api.put(`/bots/${botId}/chats/${chatId}/commands`, { commands }).then((r) => r.data);

export const syncCommands = (botId: string, chatId: string) =>
  api.post(`/bots/${botId}/chats/${chatId}/commands/sync`).then((r) => r.data);

// ============ Command Instances (多实例配置) ============
export const listCommandInstances = (botId: string, chatId: string, skillId?: string, command?: string) =>
  api.get(`/bots/${botId}/chats/${chatId}/command-instances`, {
    params: { ...(skillId ? { skill_id: skillId } : {}), ...(command ? { command } : {}) },
  }).then((r) => r.data);

export const createCommandInstance = (botId: string, chatId: string, skillId: string, command: string, config: Record<string, unknown>) =>
  api.post(`/bots/${botId}/chats/${chatId}/command-instances`, { skill_id: skillId, command, config }).then((r) => r.data);

export const updateCommandInstance = (botId: string, chatId: string, instanceId: string, body: { config?: Record<string, unknown>; enabled?: boolean }) =>
  api.put(`/bots/${botId}/chats/${chatId}/command-instances/${instanceId}`, body).then((r) => r.data);

export const deleteCommandInstance = (botId: string, chatId: string, instanceId: string) =>
  api.delete(`/bots/${botId}/chats/${chatId}/command-instances/${instanceId}`).then((r) => r.data);

// ============ Button Panel ============
export const getButtonPanel = (botId: string, chatId: string) =>
  api.get(`/bots/${botId}/chats/${chatId}/button-panel`).then((r) => r.data);

export const updateButtonPanel = (botId: string, chatId: string, config: unknown) =>
  api.put(`/bots/${botId}/chats/${chatId}/button-panel`, config).then((r) => r.data);

// ============ Process Management ============
export const getBotProcessStatus = (id: string) =>
  api.get(`/bots/${id}/process`).then((r) => r.data);

export const restartBot = (id: string) =>
  api.post(`/bots/${id}/restart`).then((r) => r.data);

export const getTwoWayInbox = (botId: string) => api.get(`/bots/${botId}/two-way-inbox`).then(r => r.data);
export const updateTwoWayInbox = (botId: string, data: {owner_telegram_user_id:number;operator_telegram_user_ids:number[];enabled:boolean;welcome_message:string;rate_limit_per_minute:number}) => api.put(`/bots/${botId}/two-way-inbox`, data).then(r => r.data);
export const getTwoWayConversations = (botId: string) => api.get(`/bots/${botId}/two-way-inbox/conversations`).then(r => r.data);
export const setTwoWayBlocked = (botId: string, userId: number, blocked: boolean) => blocked
  ? api.post(`/bots/${botId}/two-way-inbox/blocked`, {telegram_user_id:userId}).then(r => r.data)
  : api.delete(`/bots/${botId}/two-way-inbox/blocked/${userId}`).then(r => r.data);


// ============ Interaction (visual command studio, P1) ============
export const getInteraction = (botId: string, chatId: string) =>
  api.get(`/bots/${botId}/chats/${chatId}/interaction`).then((r) => ({
    config: r.data as InteractionConfig,
    etag: String(r.headers.etag || '').replace(/^"|"$/g, ''),
    version: Number(r.headers['x-interaction-version'] || 0),
  }));

export const saveInteraction = (botId: string, chatId: string, config: InteractionConfig, etag?: string) => {
  const headers: Record<string, string> = {};
  if (etag) headers['If-Match'] = etag;
  return api
    .put(`/bots/${botId}/chats/${chatId}/interaction`, config, { headers })
    .then((r) => r.data as InteractionSaveResult);
};

export const validateInteraction = (botId: string, chatId: string, config: InteractionConfig) =>
  api
    .post(`/bots/${botId}/chats/${chatId}/interaction/validate`, config)
    .then((r) => r.data as InteractionValidateResult);

export const publishInteraction = (
  botId: string,
  chatId: string,
  body: { note?: string; config?: InteractionConfig },
) => api.post(`/bots/${botId}/chats/${chatId}/interaction/publish`, body).then((r) => r.data);

export const listInteractionVersions = (botId: string, chatId: string) =>
  api.get(`/bots/${botId}/chats/${chatId}/interaction/versions`).then((r) => r.data as InteractionVersion[]);

export const rollbackInteraction = (botId: string, chatId: string, version: number) =>
  api
    .post(`/bots/${botId}/chats/${chatId}/interaction/rollback`, { version })
    .then((r) => r.data);

export default api;
