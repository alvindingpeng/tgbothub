// ============ User ============
export interface User {
  id: string;
  email: string;
  name: string;
  role: 'admin' | 'user';
  plan: 'free' | 'pro' | 'enterprise';
  plan_expires_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface AdminUserItem {
  id: string;
  email: string;
  name: string;
  role: 'admin' | 'user';
  plan: 'free' | 'pro' | 'enterprise';
  plan_expires_at: string | null;
  bot_count: number;
  created_at: string;
}

export interface AdminStats {
  total_users: number;
  admin_users: number;
  active_users: number;
  total_bots: number;
  active_bots: number;
  total_chats: number;
  total_messages: number;
  free_users: number;
  pro_users: number;
  enterprise_users: number;
}

export interface AuditLogItem {
  id: number;
  actor_id: string | null;
  actor_email: string;
  action: string;
  target_type: string;
  target_id: string;
  detail: Record<string, unknown>;
  ip: string;
  user_agent: string;
  created_at: string;
}

export interface ProfileUsage {
  plan: string;
  plan_expires_at?: string | null;
  max_bots: string;
  max_chats: string;
  price_monthly?: string;
  price_yearly?: string;
  ai_assistant?: string;
  max_scheduled_messages?: string;
  max_daily_scheduled_sends?: string;
  current_scheduled?: number;
  today_scheduled_sends?: number;
  current_bots: number;
  current_chats: number;
  total_messages: number;
  today_api_calls?: number;
  month_api_calls?: number;
}

// ============ Bot ============
export interface Bot {
  id: string;
  user_id: string;
  first_name: string;
  username: string;
  status: 'active' | 'paused' | 'error';
  created_at: string;
  updated_at: string;
}

export interface BotWithStats extends Bot {
  chat_count: number;
  msg_count: number;
  online: boolean;
}

// ============ Chat ============
export interface Chat {
  id: number;
  bot_id: string;
  title: string;
  type: string;
  member_count: number;
  created_at: string;
}

// ============ Skills ============
export interface ConfigField {
  key: string;
  label: string;
  type: 'toggle' | 'text' | 'textarea' | 'number' | 'select' | 'array' | 'richtext';
  default: unknown;
  placeholder?: string;
  hint?: string;
  options?: { label: string; value: string }[];
  min?: number;
  max?: number;
  required?: boolean;
}

export interface CommandMeta {
  name: string;
  description: string;
  admin_only: boolean;
  params?: ConfigField[];
  usage?: string;
  examples?: string[];
  multi_instance?: boolean;
  text_content?: boolean; // 文本类命令（发送文本内容），可开启富文本模式
  rich_text?: boolean;    // 富文本模式是否已开启
}

export interface CommandInstance {
  id: string;
  bot_id: string;
  chat_id: number;
  skill_id: string;
  command: string;
  config: Record<string, unknown>;
  next_run: number;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface SkillDef {
  id: string;
  name: string;
  description: string;
  category: string;
  category_name: string;
  icon: string;
  tier: 'free' | 'pro' | 'enterprise';
  version: string;
  config_schema: ConfigField[];
  commands_meta: CommandMeta[];
  enabled?: boolean;
  min_plan?: 'free' | 'pro' | 'enterprise';
}

export interface SkillInstance {
  id?: string;
  bot_id: string;
  chat_id: number;
  skill_id: string;
  config: Record<string, unknown>;
  enabled: boolean;
  created_at?: string;
}

// ============ API Request Types ============
export interface CreateBotRequest {
  token: string;
  name?: string;
}

export interface AddChatRequest {
  chat_id: number;
}

// ============ Command Management ============
export interface CommandSetting {
  skill_id: string;
  command_name: string;
  description: string;
  admin_only: boolean;
  visible: boolean;
  in_menu: boolean;
  skill_enabled?: boolean; // 该技能在本群是否已启用（未启用则命令不会推送/执行）
}

export interface PanelButton {
  command: string;
  label: string;
  row: number;
}

export interface ButtonPanelConfig {
  enabled: boolean;
  buttons: PanelButton[];
}

// ============ Process Management ============
export interface ProcessStatus {
  bot_id: string;
  status: 'starting' | 'running' | 'stopped' | 'crashed' | 'restarting';
  pid: number;
  started_at: string;
  last_heartbeat: string;
  restart_count: number;
  uptime_seconds: number;
}

// ============ Plans & Payment ============
export interface PlanInfo {
  plan: string;
  features: Record<string, string>;
}

export interface PaymentConfig {
  id: string;
  channel: string;
  enabled: boolean;
  config?: Record<string, unknown>;
}

export interface Order {
  id: string;
  plan: string;
  amount: number;
  currency: string;
  channel: string;
  status: string;
  paid_at: string | null;
  created_at: string;
}

export interface AdminHealth {
  status: string;
  database: {
    status: string;
    open_connections: number;
    acquired_connections: number;
    idle_connections: number;
  };
  redis: { status: string };
  bots: {
    total: number;
    active: number;
    paused: number;
    error: number;
    online_workers: number;
  };
  settings: {
    registration_enabled: boolean;
    webhook_enabled: boolean;
    webhook_domain: string;
  };
  time: string;
}
