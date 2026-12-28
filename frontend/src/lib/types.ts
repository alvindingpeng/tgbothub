// ============ User ============
export interface User {
  id: string;
  email: string;
  name: string;
  role: 'admin' | 'user';
  plan: 'free' | 'pro' | 'enterprise';
  plan_expires_at: string | null;
  timezone: string; // 用户基准时区（IANA），空则走系统默认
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
  items?: ConfigField[];
  key: string;
  label: string;
  label_en?: string;
  type: 'toggle' | 'text' | 'textarea' | 'number' | 'select' | 'array' | 'richtext';
  default: unknown;
  placeholder?: string;
  placeholder_en?: string;
  hint?: string;
  hint_en?: string;
  options?: { label: string; value: string; label_en?: string }[];
  min?: number;
  max?: number;
  required?: boolean;
}

export interface CommandMeta {
  name: string;
  description: string;
  description_en?: string;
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
  name_en?: string;
  description: string;
  description_en?: string;
  category: string;
  category_name: string;
  category_name_en?: string;
  icon: string;
  tier: 'free' | 'pro' | 'enterprise';
  version: string;
  secret_fields?: string[];
  config_schema: ConfigField[];
  commands_meta: CommandMeta[];
  enabled?: boolean;
  min_plan?: 'free' | 'pro' | 'enterprise';
}

export interface SkillInstance {
  has_secret?: Record<string, boolean>;
  id?: string;
  bot_id: string;
  chat_id: number;
  skill_id: string;
  config: Record<string, unknown>;
  enabled: boolean;
  created_at?: string;
}

// ============ Rule Engine Schema (from GET /rule-schemas) ============
// 后端注册表驱动的元数据，前端据此渲染规则编辑器，不再硬编码。
export interface SchemaParamOption {
  skill_id?: string;
  value: string;
  label_zh: string;
  label_en: string;
}

export interface SchemaParamSpec {
  key: string;
  type: 'text' | 'textarea' | 'number' | 'select' | 'toggle';
  required?: boolean;
  label_zh: string;
  label_en: string;
  placeholder_zh?: string;
  placeholder_en?: string;
  hint_zh?: string;
  hint_en?: string;
  i18n_key?: string;
  placeholder_i18n_key?: string;
  default?: unknown;
  min?: number;
  max?: number;
  options?: SchemaParamOption[];
}

export interface SchemaActionMeta {
  type: string;
  order: number;
  category: string;
  icon?: string;
  label_zh: string;
  label_en: string;
  desc_zh: string;
  desc_en: string;
  i18n_key?: string;
  desc_i18n_key?: string;
  requires_sender: boolean;
  requires_chat: boolean;
  supported_triggers?: string[];
  params?: SchemaParamSpec[];
  /** M4：控制流分支节点，由引擎递归处理，前端需渲染 Then/Else 子编辑器 */
  is_branch?: boolean;
}

export interface SchemaTriggerMeta {
  type: string;
  order: number;
  label_zh: string;
  label_en: string;
  desc_zh: string;
  desc_en: string;
  icon?: string;
  i18n_key?: string;
  desc_i18n_key?: string;
  has_source_message: boolean;
  requires_chat_binding: boolean;
  template_variables?: string[];
  params?: SchemaParamSpec[];
}

export interface SchemaConditionField {
  value: string;
  label_zh: string;
  label_en: string;
  i18n_key?: string;
}

export interface SchemaConditionOperator {
  value: string;
  label_zh: string;
  label_en: string;
  i18n_key?: string;
  needs_value: boolean;
}

export interface RuleSchemas {
  triggers: SchemaTriggerMeta[];
  fields: SchemaConditionField[];
  operators: SchemaConditionOperator[];
  actions: SchemaActionMeta[];
  version: number;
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
  description_en?: string;
  admin_only: boolean;
  visible: boolean;
  in_menu: boolean;
  skill_enabled?: boolean; // 该技能在本群是否已启用（未启用则命令不会推送/执行）
  skill_name?: string; // 技能展示名（中文），用于 Studio 按技能分组
  skill_name_en?: string; // 技能展示名（英文）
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

export interface AdminNodeItem {
  id: string;
  name: string;
  address: string;
  status: 'online' | 'offline' | 'draining' | 'degraded' | 'wg_connected_only';
  lifecycle_status?: 'online' | 'offline' | 'draining';
  wg_connected?: boolean;
  wg_last_handshake?: string | null;
  heartbeat_age_sec?: number;
  schedulable?: boolean;
  agent_ready?: boolean;
  capacity: number;
  cpu_percent: number;
  mem_percent: number;
  mem_used_mb: number;
  mem_total_mb: number;
  load1: number;
  worker_count: number;
  running_workers: number;
  total_workers: number;
  version: string;
  last_heartbeat: string;
  created_at: string;
  // 部署顺序编排
  is_default: boolean;
  order_index: number;
  // WireGuard 内网组网
  wg_enabled?: boolean;
  wg_public_key?: string;
  wg_internal_ip?: string;
  wg_endpoint?: string;
}

// ============ WireGuard 内网组网 ============
export interface WireGuardPeerStatus {
  node_id: string;
  public_key: string;
  internal_ip: string;
  endpoint: string;
  allowed_ips: string;
  latest_handshake: string;
  handshake_sec: number;
  transfer_rx: number;
  transfer_tx: number;
}

export interface WireGuardClientConfig {
  enabled: boolean;
  node_ip: string;
  cp_public_key: string;
  cp_endpoint: string;
  cp_port: number;
  control_plane_ip: string;
  allowed_ips: string;
  config_text: string;
}

export interface WireGuardStatus {
  enabled: boolean;
  available: boolean;
  interface: string;
  subnet: string;
  control_plane_ip: string;
  public_endpoint: string;
  public_key: string;
  port: number;
  peers: WireGuardPeerStatus[];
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

// ============ Interaction (visual command studio, P1) ============
export interface InteractionMeta {
  name: string;
  updated_by: string;
  updated_at: string;
}

export interface InteractionParam {
  key: string;
  label: string;
  label_en: string;
  type: string;
  required: boolean;
  pattern: string;
  enum: string[];
  prompt: string;
}

export interface InteractionScope {
  visibility: string;
  whitelist_user_ids: number[];
  chat_types: string[];
  in_menu: boolean;
  visible: boolean;
}

export interface InteractionRateLimit {
  enabled: boolean;
  per_user_seconds: number;
  per_chat_seconds: number;
  exceeded_text: string;
}

export interface InteractionReplyMarkup {
  type: string;
  menu_ref?: string;
  buttons?: InteractionButton[][];
}

// ============ 菜单 / 按钮（P2 可视化，契约对齐 backend interaction.MenuNode / Button） ============

export interface InteractionBranchCondition {
  source: string; // message | var
  key: string;
  operator: string;
  value: string;
  negate?: boolean;
}

/** 动作链节点，结构对齐后端 ruleengine.Action（与规则引擎 / 命令动作链同构） */
export interface InteractionAction {
  type: string;
  config?: Record<string, unknown>;
  on_error?: string; // '' | 'continue' | 'stop'
  branch?: { if: InteractionBranchCondition; then: InteractionAction[]; else?: InteractionAction[] };
}

export type InteractionBehaviorType =
  | 'navigate'
  | 'run_actions'
  | 'url'
  | 'web_app'
  | 'share'
  | 'command'
  | 'switch_inline_current'
  | 'switch_inline_chosen'
  | 'login_url';

export interface InteractionNavigateAction {
  target_menu_id: string;
  mode: string; // edit | send
}

export interface InteractionAnswerCallback {
  text: string;
  show_alert: boolean;
}

export interface InteractionAfter {
  type: string; // stay | navigate | close
  target_menu_id: string;
}

export interface InteractionRunActions {
  actions: InteractionAction[];
  answer_callback?: InteractionAnswerCallback;
  after?: InteractionAfter;
}

export interface InteractionURLBehavior {
  href: string;
}

export interface InteractionShareBehavior {
  query: string;
}

// 内联查询：把当前/所选聊天的内联查询框预填 query（真实 Telegram 行为
// switch_inline_query_current_chat / switch_inline_query_chosen_chat）。
export interface InteractionSwitchInlineBehavior {
  query: string;
  allow_user_chats: boolean;
  allow_bot_chats: boolean;
  allow_group_chats: boolean;
  allow_channel_chats: boolean;
}

// 登录按钮：Telegram Login Widget（真实行为 login_url）。
export interface InteractionLoginURLBehavior {
  url: string;
  forward_text: string;
  bot_username: string;
  request_write_access: boolean;
}

/** 按钮行为：调用同一份配置里已定义的自定义命令（按钮 ↔ 命令 连线）。
 * command_id 为准（重命名命令不断链），command_name 仅作人类可读回退与展示。
 * args 等价于用户输入 "/cmd <args>"，按命令参数定义解析为 {{param.*}}。 */
export interface InteractionCommandBehavior {
  command_id: string;
  command_name: string;
  args: string;
  answer_callback?: InteractionAnswerCallback;
  after?: InteractionAfter;
}

export interface InteractionBehavior {
  type: InteractionBehaviorType;
  navigate?: InteractionNavigateAction;
  run_actions?: InteractionRunActions;
  command?: InteractionCommandBehavior;
  url?: InteractionURLBehavior;
  web_app?: InteractionURLBehavior;
  share?: InteractionShareBehavior;
  switch_inline_current?: InteractionSwitchInlineBehavior;
  switch_inline_chosen?: InteractionSwitchInlineBehavior;
  login_url?: InteractionLoginURLBehavior;
}

export interface InteractionButtonCondition {
  enabled: boolean;
  if: InteractionBranchCondition;
}

export interface InteractionButton {
  id: string;
  text: string;
  text_en: string;
  enabled: boolean;
  row: number;
  col: number;
  behavior: InteractionBehavior;
  condition?: InteractionButtonCondition | null;
}

export interface InteractionMenuHeader {
  mode: string; // text | richtext | media | none
  text: string;
  parse_mode: string;
  media_url: string;
}

export interface InteractionMenuLayout {
  columns: number;
  pagination: { enabled: boolean; page_size: number };
  show_back: boolean;
  show_close: boolean;
}

export interface InteractionMenuAccess {
  visibility: string; // all | admin | member | whitelist
  whitelist_user_ids: number[];
  denied_text: string;
}

export interface InteractionMenu {
  id: string;
  parent_id: string | null;
  order: number;
  title: string;
  title_en: string;
  enabled: boolean;
  header: InteractionMenuHeader;
  layout: InteractionMenuLayout;
  buttons: InteractionButton[];
  on_enter: InteractionAction[];
  access: InteractionMenuAccess;
}

export interface InteractionCommand {
  id: string;
  name: string;
  enabled: boolean;
  order: number;
  description: string;
  description_en: string;
  scope: InteractionScope;
  params: InteractionParam[];
  param_mode: string;
  rate_limit: InteractionRateLimit;
  actions: unknown[];
  reply_markup?: InteractionReplyMarkup | null;
  /**
   * 仅菜单覆盖：由内置技能命令导入而来，只在 Telegram 命令菜单层覆盖描述 / 可见性 / 排序，
   * 不接管命令行为（后端 HandleCommand 对 menu_only 命令直接回退到技能分发）。
   * 关掉此开关即升级为完全自定义命令，动作链开始生效并接管原有行为。
   */
  menu_only?: boolean;
  /** 来源于哪个技能（由内置命令导入时填充），用于按技能分组与「技能未启用」提示 */
  skill_id?: string;
  skill_name?: string;
  skill_name_en?: string;
  skill_enabled?: boolean; // 该技能在本群是否已启用
}

export interface InteractionMenuButton {
  type: string;
  text: string;
  web_app_url: string;
}

/** 反向引用：哪个菜单里的哪个按钮通过 command 行为调用了本命令（命令 → 按钮 连线可视化用） */
export interface InteractionCommandButtonRef {
  menuId: string;
  menuTitle: string;
  buttonId: string;
  buttonText: string;
}

export interface InteractionFallback {
  enabled?: boolean;
  text?: string;
}

export interface InteractionSettings {
  menu_button: InteractionMenuButton;
  callback_ttl_hours: number;
  fallback: InteractionFallback;
}

export interface InteractionConfig {
  schema_version: number;
  bot_id: string;
  chat_id: number;
  meta: InteractionMeta;
  commands: InteractionCommand[];
  menus: InteractionMenu[];
  settings: InteractionSettings;
}

export interface InteractionValidationIssue {
  severity: string;
  code: string;
  path: string;
  message: string;
  message_en: string;
}

export interface InteractionVersion {
  version: number;
  status: string;
  note: string;
  created_by: string;
  created_at: string;
  published_at: string | null;
  checksum: string;
  deployment_status: 'pending' | 'applied' | 'failed';
  worker_applied_at: string | null;
  telegram_synced_at: string | null;
  sync_error: string;
}

export interface InteractionSaveResult {
  checksum: string;
  version: number;
}

export interface InteractionValidateResult {
  ok: boolean;
  issues: InteractionValidationIssue[];
}
