package ruleengine

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// ============ 规则定义类型 ============

// Rule 规则定义
type Rule struct {
	ID          string        `json:"id"`
	TenantID    string        `json:"tenant_id"`
	BotID       *string       `json:"bot_id,omitempty"`
	ChatID      *int64        `json:"chat_id,omitempty"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Trigger     TriggerConfig  `json:"trigger"`
	Conditions  []Condition    `json:"conditions"`
	Actions     []Action       `json:"actions"`
	Priority    int           `json:"priority"`
	Enabled     bool          `json:"enabled"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

// TriggerConfig 触发器配置
type TriggerConfig struct {
	Type       string                 `json:"type"`       // message / member_join / member_leave / scheduled / webhook
	Config     map[string]interface{} `json:"config"`     // 类型特定配置
}

// TriggerType 常量
const (
	TriggerMessage     = "message"
	TriggerMemberJoin  = "member_join"
	TriggerMemberLeave = "member_leave"
	TriggerScheduled   = "scheduled"
)

// Condition 条件定义
type Condition struct {
	Type     string `json:"type"`     // keyword / regex / user_role / message_type / time_range / custom
	Field    string `json:"field"`    // 检查的字段
	Operator string `json:"operator"` // contains / equals / regex / gt / lt / in / not_in
	Value    string `json:"value"`    // 比较值
	Negate   bool   `json:"negate"`   // 是否取反
}

// Action 动作定义
type Action struct {
	Type   string                 `json:"type"`   // delete_message / mute / kick / ban / warn / reply / forward / webhook
	Config map[string]interface{} `json:"config"` // 动作参数
}

// ============ 规则执行引擎 ============

type Engine struct {
	DB    *pgxpool.Pool
	Redis *redis.Client
	Bot   *telebot.Bot
}

func NewEngine(db *pgxpool.Pool, rdb *redis.Client, bot *telebot.Bot) *Engine {
	return &Engine{DB: db, Redis: rdb, Bot: bot}
}

// EvaluateMessage 评估消息是否匹配规则
func (e *Engine) EvaluateMessage(ctx context.Context, rule Rule, msg *telebot.Message) (bool, error) {
	if !rule.Enabled {
		return false, nil
	}
	if rule.Trigger.Type != TriggerMessage {
		return false, nil
	}

	// 检查所有条件
	for _, cond := range rule.Conditions {
		matched, err := e.evaluateCondition(cond, msg)
		if err != nil {
			return false, err
		}
		if !matched {
			return false, nil
		}
	}

	return true, nil
}

// EvaluateMemberJoin 评估成员加入事件
func (e *Engine) EvaluateMemberJoin(ctx context.Context, rule Rule, msg *telebot.Message) (bool, error) {
	if !rule.Enabled || rule.Trigger.Type != TriggerMemberJoin {
		return false, nil
	}

	for _, cond := range rule.Conditions {
		matched, err := e.evaluateCondition(cond, msg)
		if err != nil {
			return false, err
		}
		if !matched {
			return false, nil
		}
	}

	return true, nil
}

// EvaluateMemberLeave 评估成员退出事件
func (e *Engine) EvaluateMemberLeave(ctx context.Context, rule Rule, msg *telebot.Message) (bool, error) {
	if !rule.Enabled || rule.Trigger.Type != TriggerMemberLeave {
		return false, nil
	}

	for _, cond := range rule.Conditions {
		matched, err := e.evaluateCondition(cond, msg)
		if err != nil {
			return false, err
		}
		if !matched {
			return false, nil
		}
	}

	return true, nil
}

// ExecuteActions 执行规则动作
func (e *Engine) ExecuteActions(ctx context.Context, rule Rule, msg *telebot.Message) []string {
	var results []string

	for _, action := range rule.Actions {
		result, err := e.executeAction(action, msg)
		if err != nil {
			results = append(results, fmt.Sprintf("❌ %s: %v", action.Type, err))
		} else {
			results = append(results, fmt.Sprintf("✅ %s: %s", action.Type, result))
		}
	}

	return results
}

// ============ 条件评估 ============

func (e *Engine) evaluateCondition(cond Condition, msg *telebot.Message) (bool, error) {
	var fieldValue string

	switch cond.Field {
	case "text":
		fieldValue = msg.Text
	case "caption":
		fieldValue = msg.Caption
	case "username":
		if msg.Sender != nil {
			fieldValue = msg.Sender.Username
		}
	case "user_id":
		if msg.Sender != nil {
			fieldValue = fmt.Sprintf("%d", msg.Sender.ID)
		}
	case "first_name":
		if msg.Sender != nil {
			fieldValue = msg.Sender.FirstName
		}
	case "last_name":
		if msg.Sender != nil {
			fieldValue = msg.Sender.LastName
		}
	case "message_type":
		fieldValue = getMessageType(msg)
	default:
		fieldValue = ""
	}

	result := e.applyOperator(cond.Operator, fieldValue, cond.Value)
	if cond.Negate {
		result = !result
	}

	return result, nil
}

func (e *Engine) applyOperator(op, field, value string) bool {
	switch op {
	case "contains":
		return strings.Contains(strings.ToLower(field), strings.ToLower(value))
	case "equals":
		return strings.EqualFold(field, value)
	case "regex":
		matched, err := regexp.MatchString(value, field)
		if err != nil {
			return false
		}
		return matched
	case "starts_with":
		return strings.HasPrefix(strings.ToLower(field), strings.ToLower(value))
	case "ends_with":
		return strings.HasSuffix(strings.ToLower(field), strings.ToLower(value))
	case "is_empty":
		return field == ""
	case "is_not_empty":
		return field != ""
	default:
		return false
	}
}

// ============ 动作执行 ============

func (e *Engine) executeAction(action Action, msg *telebot.Message) (string, error) {
	if e.Bot == nil {
		return "bot not available", fmt.Errorf("bot not initialized")
	}

	switch action.Type {
	case "delete_message":
		return "deleted", e.Bot.Delete(msg)

	case "reply":
		text := getStringConfig(action.Config, "text", "")
		if text == "" {
			return "", fmt.Errorf("reply text is empty")
		}
		_, err := e.Bot.Reply(msg, text)
		return "replied", err

	case "mute":
		duration := getIntConfig(action.Config, "duration", 3600)
		mute := telebot.ChatMember{User: msg.Sender, RestrictedUntil: time.Now().Add(time.Duration(duration) * time.Second).Unix()}
		err := e.Bot.Ban(msg.Chat, &mute, false)
		return fmt.Sprintf("muted for %ds", duration), err

	case "kick":
		err := e.Bot.Ban(msg.Chat, &telebot.ChatMember{User: msg.Sender}, false)
		if err == nil {
			e.Bot.Unban(msg.Chat, msg.Sender, false) // 立即解封（实现踢出效果）
		}
		return "kicked", err

	case "ban":
		err := e.Bot.Ban(msg.Chat, &telebot.ChatMember{User: msg.Sender}, false)
		return "banned", err

	case "warn":
		reason := getStringConfig(action.Config, "reason", "违反群规")
		return fmt.Sprintf("warned: %s", reason), nil

	case "send_to_chat":
		text := getStringConfig(action.Config, "text", "")
		if text == "" {
			return "", fmt.Errorf("text is empty")
		}
		_, err := e.Bot.Send(msg.Chat, text)
		return "sent", err

	default:
		return "", fmt.Errorf("unknown action type: %s", action.Type)
	}
}

// ============ 辅助函数 ============

func getMessageType(msg *telebot.Message) string {
	if msg.Text != "" {
		return "text"
	}
	if msg.Photo != nil {
		return "photo"
	}
	if msg.Video != nil {
		return "video"
	}
	if msg.Document != nil {
		return "document"
	}
	if msg.Sticker != nil {
		return "sticker"
	}
	if msg.Animation != nil {
		return "animation"
	}
	if msg.Voice != nil {
		return "voice"
	}
	if msg.Audio != nil {
		return "audio"
	}
	return "unknown"
}

func getStringConfig(config map[string]interface{}, key, defaultVal string) string {
	if val, ok := config[key]; ok {
		if s, ok := val.(string); ok {
			return s
		}
	}
	return defaultVal
}

func getIntConfig(config map[string]interface{}, key string, defaultVal int) int {
	if val, ok := config[key]; ok {
		switch v := val.(type) {
		case float64:
			return int(v)
		case int:
			return v
		}
	}
	return defaultVal
}

// ============ 规则 CRUD ============

// LoadRules 加载所有启用的规则
func LoadRules(ctx context.Context, db *pgxpool.Pool, botID string, chatID int64) ([]Rule, error) {
	rows, err := db.Query(ctx,
		`SELECT id, tenant_id, bot_id, chat_id, name, description, 
		        trigger, conditions, actions, priority, enabled, created_at, updated_at
		 FROM rules WHERE enabled = true AND (bot_id IS NULL OR bot_id = $1)
		 AND (chat_id IS NULL OR chat_id = $2)
		 ORDER BY priority DESC`, botID, chatID)
	if err != nil {
		return nil, fmt.Errorf("load rules: %w", err)
	}
	defer rows.Close()

	var rules []Rule
	for rows.Next() {
		var r Rule
		var triggerJSON, conditionsJSON, actionsJSON []byte
		if err := rows.Scan(&r.ID, &r.TenantID, &r.BotID, &r.ChatID,
			&r.Name, &r.Description,
			&triggerJSON, &conditionsJSON, &actionsJSON,
			&r.Priority, &r.Enabled, &r.CreatedAt, &r.UpdatedAt); err != nil {
			continue
		}
		json.Unmarshal(triggerJSON, &r.Trigger)
		json.Unmarshal(conditionsJSON, &r.Conditions)
		json.Unmarshal(actionsJSON, &r.Actions)
		rules = append(rules, r)
	}

	if rules == nil {
		rules = []Rule{}
	}
	return rules, nil
}

// LogRuleExecution 记录规则执行日志
func LogRuleExecution(ctx context.Context, db *pgxpool.Pool, ruleID, botID string, chatID, userID int64, username, triggerType string, matched bool, actionTaken, detail string) {
	db.Exec(ctx,
		`INSERT INTO rule_logs (rule_id, bot_id, chat_id, user_id, username, trigger_type, matched, action_taken, detail)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		ruleID, botID, chatID, userID, username, triggerType, matched, actionTaken, detail,
	)
}
