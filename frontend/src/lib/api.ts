import axios from 'axios';

const api = axios.create({
  baseURL: process.env.NEXT_PUBLIC_API_BASE || '/api',
  headers: { 'Content-Type': 'application/json' },
  timeout: 15000, // 15秒超时
  withCredentials: true,
});

api.interceptors.request.use((config) => {
  return config;
});

api.interceptors.response.use(
  (res) => res,
  (err) => {
    if (err.response?.status === 401) {
      if (typeof window !== 'undefined') {
        window.location.href = '/login';
      }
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
export const toggleSkill = (botId: string, chatId: string, skillId: string, enabled: boolean, config?: Record<string, unknown>) =>
  api.post(`/bots/${botId}/chats/${chatId}/skills/${skillId}/toggle`, { enabled, config: config || {} }).then((r) => r.data);
export const updateSkillConfig = (
  botId: string,
  chatId: string,
  skillId: string,
  config: Record<string, unknown>,
) =>
  api.put(`/bots/${botId}/chats/${chatId}/skills/${skillId}/config`, config).then((r) => r.data);

// ============ Profile ============
export const changePassword = (oldPassword: string, newPassword: string) =>
  api.put('/profile/password', { old_password: oldPassword, new_password: newPassword }).then((r) => r.data);

export const updateProfile = (data: { name?: string; email?: string }) =>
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
  body: { description: string; usage: string; examples: string[]; rich_text: boolean },
) => api.put(`/admin/skills/${skillId}/commands/${command}`, body).then((r) => r.data);

// ============ Plans & Payment ============
export const getPlans = () =>
  api.get('/plans').then((r) => r.data);

export const getPaymentConfigs = () =>
  api.get('/payment/configs').then((r) => r.data);

export const createOrder = (plan: string, channel: string, period: 'monthly' | 'yearly' = 'monthly') =>
  api.post('/orders', { plan, channel, period }).then((r) => r.data);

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

export default api;
