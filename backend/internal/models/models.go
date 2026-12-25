package models

import "time"

type User struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	PasswordHash  string     `json:"-"`
	Name          string     `json:"name"`
	Role          string     `json:"role"` // admin / user
	Plan          string     `json:"plan"` // free / pro / enterprise
	PlanExpiresAt *time.Time `json:"plan_expires_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// AdminUserItem 管理后台用户列表项
type AdminUserItem struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	Name          string     `json:"name"`
	Role          string     `json:"role"`
	Plan          string     `json:"plan"`
	PlanExpiresAt *time.Time `json:"plan_expires_at"`
	BotCount      int        `json:"bot_count"`
	CreatedAt     time.Time  `json:"created_at"`
}

// AdminStats 管理后台统计数据
type AdminStats struct {
	TotalUsers      int `json:"total_users"`
	AdminUsers      int `json:"admin_users"`
	ActiveUsers     int `json:"active_users"` // 24h内活跃
	TotalBots       int `json:"total_bots"`
	ActiveBots      int `json:"active_bots"`
	TotalChats      int `json:"total_chats"`
	TotalMessages   int `json:"total_messages"`
	FreeUsers       int `json:"free_users"`
	ProUsers        int `json:"pro_users"`
	EnterpriseUsers int `json:"enterprise_users"`
}

// SystemSetting 系统设置键值对
type SystemSetting struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type Bot struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	TokenEnc  string    `json:"-"`
	Username  string    `json:"username"`
	FirstName string    `json:"first_name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Chat struct {
	ID          int64     `json:"id"`
	BotID       string    `json:"bot_id"`
	Title       string    `json:"title"`
	Type        string    `json:"type"`
	MemberCount int       `json:"member_count"`
	CreatedAt   time.Time `json:"created_at"`
}

type SkillInstance struct {
	HasSecret map[string]bool        `json:"has_secret,omitempty"`
	ID        string                 `json:"id"`
	BotID     string                 `json:"bot_id"`
	ChatID    int64                  `json:"chat_id"`
	SkillID   string                 `json:"skill_id"`
	Config    map[string]interface{} `json:"config"`
	Enabled   bool                   `json:"enabled"`
	CreatedAt time.Time              `json:"created_at"`
}

type CommandInstance struct {
	ID        string                 `json:"id"`
	BotID     string                 `json:"bot_id"`
	ChatID    int64                  `json:"chat_id"`
	SkillID   string                 `json:"skill_id"`
	Command   string                 `json:"command"`
	Config    map[string]interface{} `json:"config"`
	NextRun   int64                  `json:"next_run"`
	Enabled   bool                   `json:"enabled"`
	CreatedAt time.Time              `json:"created_at"`
	UpdatedAt time.Time              `json:"updated_at"`
}

type MessageLog struct {
	ID        int64     `json:"id"`
	BotID     string    `json:"bot_id"`
	ChatID    int64     `json:"chat_id"`
	UserID    int64     `json:"user_id"`
	Username  string    `json:"username"`
	Text      string    `json:"text"`
	Action    string    `json:"action"`
	Skill     string    `json:"skill"`
	CreatedAt time.Time `json:"created_at"`
}

// ============ API 请求/响应 ============

type RegisterRequest struct {
	Email      string `json:"email" binding:"required,email"`
	Password   string `json:"password" binding:"required,min=6"`
	Name       string `json:"name"`
	InviteCode string `json:"invite_code"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type AuthResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

type CreateBotRequest struct {
	Token string `json:"token" binding:"required"`
}

type ToggleSkillRequest struct {
	Enabled bool                   `json:"enabled"`
	Config  map[string]interface{} `json:"config"`
}

type SkillDefinition struct {
	ID           string                 `json:"id"`
	Name         string                 `json:"name"`
	Description  string                 `json:"description"`
	Category     string                 `json:"category"`
	Icon         string                 `json:"icon"`
	Tier         string                 `json:"tier"`
	ConfigSchema map[string]interface{} `json:"config_schema"`
}

type DashboardStats struct {
	ActiveBots    int `json:"active_bots"`
	TotalChats    int `json:"total_chats"`
	TodayMessages int `json:"today_messages"`
	TodayBlocked  int `json:"today_blocked"`
}

type BotWithStats struct {
	Bot
	ChatCount int  `json:"chat_count"`
	MsgCount  int  `json:"msg_count"`
	Online    bool `json:"online"`
}

type RecentActivity struct {
	ID        int64  `json:"id"`
	Action    string `json:"action"`
	Skill     string `json:"skill"`
	Username  string `json:"username"`
	ChatTitle string `json:"chat_title"`
	Text      string `json:"text"`
	TimeAgo   string `json:"time_ago"`
}

// PaymentConfig 支付渠道配置
type PaymentConfig struct {
	ID      string                 `json:"id"`
	Channel string                 `json:"channel"`
	Enabled bool                   `json:"enabled"`
	Config  map[string]interface{} `json:"config,omitempty"`
}

// Order 订单
type Order struct {
	ID        string     `json:"id"`
	UserID    string     `json:"user_id"`
	Plan      string     `json:"plan"`
	Period    string     `json:"period"`
	Amount    float64    `json:"amount"`
	Currency  string     `json:"currency"`
	Channel   string     `json:"channel"`
	Status    string     `json:"status"`
	PaidAt    *time.Time `json:"paid_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// PlanFeature 等级功能配置
type PlanFeature struct {
	Plan         string `json:"plan"`
	FeatureKey   string `json:"feature_key"`
	FeatureValue string `json:"feature_value"`
}

// PlanInfo 等级信息（前端展示用）
type PlanInfo struct {
	Plan     string            `json:"plan"`
	Features map[string]string `json:"features"`
}
