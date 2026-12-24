package ruleengine

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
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
	Trigger     TriggerConfig `json:"trigger"`
	Conditions  []Condition   `json:"conditions"`
	Actions     []Action      `json:"actions"`
	Priority    int           `json:"priority"`
	Enabled     bool          `json:"enabled"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

// TriggerConfig 触发器配置
type TriggerConfig struct {
	Type   string                 `json:"type"`   // message / member_join / member_leave / scheduled / webhook
	Config map[string]interface{} `json:"config"` // 类型特定配置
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
	Type    string                 `json:"type"`   // delete_message / mute / kick / ban / warn / reply / forward / webhook / branch
	Config  map[string]interface{} `json:"config"` // 动作参数
	OnError string                 `json:"on_error,omitempty"`
	Branch  *Branch                `json:"branch,omitempty"`
}

type BranchCondition struct {
	Source   string `json:"source"`
	Key      string `json:"key"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
	Negate   bool   `json:"negate"`
}

type Branch struct {
	If   BranchCondition `json:"if"`
	Then []Action        `json:"then"`
	Else []Action        `json:"else"`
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
	if !consumeExecutionQuota(ctx, e.DB, rule.TenantID) {
		return []string{"quota exceeded"}
	}
	botID := ""
	if rule.BotID != nil {
		botID = *rule.BotID
	}
	return e.executeActionTree(ctx, rule.TenantID, botID, rule.Trigger.Type, rule.Actions, msg, 0, map[string]bool{})
}

func (e *Engine) executeActionTree(ctx context.Context, tenantID, botID, triggerType string, actions []Action, msg *telebot.Message, depth int, active map[string]bool) []string {
	if depth > 8 {
		return []string{"❌ call_subflow: maximum subflow depth exceeded"}
	}
	var results []string
	for _, action := range actions {
		branch, isBranch, branchErr := branchForAction(action)
		if isBranch {
			if branchErr != nil {
				results = append(results, fmt.Sprintf("❌ %s: %v", action.Type, branchErr))
				continue
			}
			matched, err := e.evaluateBranch(ctx, tenantID, branch.If, msg)
			if err != nil {
				results = append(results, fmt.Sprintf("❌ branch: %v", err))
				continue
			}
			selected, name := branch.Else, "else"
			if matched {
				selected, name = branch.Then, "then"
			}
			results = append(results, "✅ branch: "+name)
			results = append(results, e.executeActionTree(ctx, tenantID, botID, triggerType, selected, msg, depth+1, active)...)
			continue
		}
		if action.Type == "call_subflow" {
			nested, key, err := e.loadSubflow(ctx, tenantID, action)
			if err != nil {
				results = append(results, fmt.Sprintf("❌ call_subflow: %v", err))
				continue
			}
			if active[key] {
				results = append(results, fmt.Sprintf("❌ call_subflow: cycle detected at %s", key))
				continue
			}
			active[key] = true
			results = append(results, e.executeActionTree(ctx, tenantID, botID, triggerType, nested, msg, depth+1, active)...)
			delete(active, key)
			continue
		}
		result, err := e.executeAction(ctx, action, msg, triggerType, botID)
		if err != nil {
			results = append(results, fmt.Sprintf("❌ %s: %v", action.Type, err))
		} else {
			results = append(results, fmt.Sprintf("✅ %s: %s", action.Type, result))
		}
	}

	return results
}

func branchForAction(action Action) (Branch, bool, error) {
	if action.Type == "branch" {
		if action.Branch == nil {
			return Branch{}, true, fmt.Errorf("branch config is required")
		}
		return *action.Branch, true, nil
	}
	if action.Type != "if" {
		return Branch{}, false, nil
	}
	condition := action.Config
	if nested, ok := action.Config["if"].(map[string]interface{}); ok {
		condition = nested
	} else if nested, ok := action.Config["condition"].(map[string]interface{}); ok {
		condition = nested
	}
	branch := Branch{If: BranchCondition{
		Source: getStringConfig(condition, "source", "message"), Key: getStringConfig(condition, "key", "text"),
		Operator: getStringConfig(condition, "operator", "contains"), Value: getStringConfig(condition, "value", ""),
		Negate: getBoolConfig(condition, "negate", false),
	}}
	var err error
	branch.Then, err = decodeBranchActions(action.Config["then"])
	if err != nil {
		return Branch{}, true, fmt.Errorf("invalid then actions: %w", err)
	}
	branch.Else, err = decodeBranchActions(action.Config["else"])
	if err != nil {
		return Branch{}, true, fmt.Errorf("invalid else actions: %w", err)
	}
	return branch, true, nil
}

func decodeBranchActions(value interface{}) ([]Action, error) {
	if value == nil {
		return nil, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var actions []Action
	if err := json.Unmarshal(raw, &actions); err != nil {
		return nil, err
	}
	return actions, nil
}

func (e *Engine) evaluateBranch(ctx context.Context, tenantID string, cond BranchCondition, msg *telebot.Message) (bool, error) {
	value := ""
	if cond.Source == "var" {
		if e.DB == nil || tenantID == "" {
			return false, fmt.Errorf("workspace variable store unavailable")
		}
		if err := e.DB.QueryRow(ctx, `SELECT value FROM workspace_variables WHERE tenant_id=$1 AND key=$2`, tenantID, cond.Key).Scan(&value); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, fmt.Errorf("load workspace variable: %w", err)
		}
	} else if cond.Source == "" || cond.Source == "message" {
		value = messageField(msg, cond.Key)
	} else {
		return false, fmt.Errorf("unsupported branch source: %s", cond.Source)
	}
	return BranchConditionMatches(cond, value), nil
}

// BranchConditionMatches is shared by the live executor and Studio dry-run planner.
func BranchConditionMatches(cond BranchCondition, value string) bool {
	matched := (&Engine{}).applyOperator(cond.Operator, value, cond.Value)
	if cond.Negate {
		return !matched
	}
	return matched
}

func messageField(msg *telebot.Message, field string) string {
	if msg == nil {
		return ""
	}
	switch field {
	case "text":
		return msg.Text
	case "caption":
		return msg.Caption
	case "username":
		if msg.Sender != nil {
			return msg.Sender.Username
		}
	case "user_id":
		if msg.Sender != nil {
			return fmt.Sprintf("%d", msg.Sender.ID)
		}
	case "first_name":
		if msg.Sender != nil {
			return msg.Sender.FirstName
		}
	case "last_name":
		if msg.Sender != nil {
			return msg.Sender.LastName
		}
	case "message_type":
		return getMessageType(msg)
	}
	return ""
}

type SimulationStep struct {
	Position   int                    `json:"position"`
	NodeID     string                 `json:"node_id"`
	ActionType string                 `json:"action_type"`
	Status     string                 `json:"status"`
	Input      map[string]interface{} `json:"input"`
	Output     map[string]interface{} `json:"output"`
}

// SimulateActions uses the same branch condition logic as ExecuteActions without side effects.
func SimulateActions(actions []Action, event map[string]interface{}, variables map[string]string) []SimulationStep {
	steps := make([]SimulationStep, 0, len(actions))
	var appendActions func([]Action, bool)
	appendActions = func(list []Action, skipped bool) {
		for _, action := range list {
			position := len(steps)
			nodeID := fmt.Sprintf("action-%d", position)
			if id := getStringConfig(action.Config, "node_id", ""); id != "" {
				nodeID = id
			}
			step := SimulationStep{Position: position, NodeID: nodeID, ActionType: action.Type, Status: "planned", Input: event, Output: map[string]interface{}{"dry_run": true, "would_execute": action.Type}}
			branch, isBranch, err := branchForAction(action)
			if skipped {
				step.Status = "skipped"
			} else if err != nil {
				step.Status = "failed"
				step.Output["error"] = err.Error()
			} else if isBranch {
				value := ""
				if branch.If.Source == "var" {
					value = variables[branch.If.Key]
				} else {
					value = fmt.Sprint(event[branch.If.Key])
				}
				matched := BranchConditionMatches(branch.If, value)
				selected, omitted, name := branch.Else, branch.Then, "else"
				if matched {
					selected, omitted, name = branch.Then, branch.Else, "then"
				}
				step.Output["branch_taken"] = name
				steps = append(steps, step)
				appendActions(selected, false)
				appendActions(omitted, true)
				continue
			}
			steps = append(steps, step)
		}
	}
	appendActions(actions, false)
	return steps
}

func (e *Engine) loadSubflow(ctx context.Context, tenantID string, action Action) ([]Action, string, error) {
	version := getIntConfig(action.Config, "version", 0)
	if version <= 0 {
		return nil, "", fmt.Errorf("version is required and must be locked")
	}
	id := getStringConfig(action.Config, "subflow_id", "")
	name := getStringConfig(action.Config, "subflow_name", "")
	if id == "" && name == "" {
		return nil, "", fmt.Errorf("subflow_id or subflow_name is required")
	}
	if e.DB == nil || tenantID == "" {
		return nil, "", fmt.Errorf("subflow store unavailable")
	}
	var raw []byte
	var checksum string
	var err error
	if id != "" {
		err = e.DB.QueryRow(ctx, `SELECT actions,checksum FROM automation_subflows WHERE tenant_id=$1 AND id=$2 AND version=$3`, tenantID, id, version).Scan(&raw, &checksum)
	} else {
		err = e.DB.QueryRow(ctx, `SELECT actions,checksum FROM automation_subflows WHERE tenant_id=$1 AND name=$2 AND version=$3`, tenantID, name, version).Scan(&raw, &checksum)
	}
	if err != nil {
		return nil, "", fmt.Errorf("locked subflow not found")
	}
	var actions []Action
	if err := json.Unmarshal(raw, &actions); err != nil {
		return nil, "", fmt.Errorf("invalid subflow actions: %w", err)
	}
	canonical, err := json.Marshal(actions)
	if err != nil {
		return nil, "", fmt.Errorf("canonicalize subflow actions: %w", err)
	}
	digest := sha256.Sum256(canonical)
	if !strings.EqualFold(checksum, hex.EncodeToString(digest[:])) {
		return nil, "", fmt.Errorf("subflow checksum mismatch")
	}
	key := id
	if key == "" {
		key = name
	}
	return actions, fmt.Sprintf("%s@%d", key, version), nil
}

func consumeExecutionQuota(ctx context.Context, db *pgxpool.Pool, tenantID string) bool {
	if db == nil || tenantID == "" {
		return false
	}
	tag, err := db.Exec(ctx, `INSERT INTO usage_events(tenant_id,metric,quantity)
		SELECT t.id,'automation_execution',1 FROM tenants t JOIN plan_features pf ON pf.plan=t.plan AND pf.feature_key='monthly_executions'
		WHERE t.id=$1 AND (pf.feature_value::bigint=-1 OR (SELECT COALESCE(SUM(quantity),0) FROM usage_events WHERE tenant_id=t.id AND metric='automation_execution' AND occurred_at>=date_trunc('month',NOW()))<pf.feature_value::bigint)`, tenantID)
	return err == nil && tag.RowsAffected() == 1
}

// ExecuteScheduled 执行「定时触发」规则：构造指向规则所在群的合成消息，
// 依次执行动作（send_to_chat / webhook / reply 降级为发送 等）。
// 定时触发无来源消息，delete/mute/kick/ban 等依赖发送者的动作会被跳过并记录。
func (e *Engine) ExecuteScheduled(ctx context.Context, rule Rule) []string {
	if !rule.Enabled || rule.Trigger.Type != TriggerScheduled {
		return nil
	}
	if rule.ChatID == nil {
		return []string{"⚠️ scheduled: 规则未指定目标群组(chat_id)，无法执行"}
	}
	synthetic := &telebot.Message{Chat: &telebot.Chat{ID: *rule.ChatID}}
	return e.ExecuteActions(ctx, rule, synthetic)
}

// ============ 条件评估 ============

func (e *Engine) evaluateCondition(cond Condition, msg *telebot.Message) (bool, error) {
	fieldValue := messageField(msg, cond.Field)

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

func newMuteMember(user *telebot.User, duration int, now time.Time) *telebot.ChatMember {
	return &telebot.ChatMember{
		User:            user,
		RestrictedUntil: now.Add(time.Duration(duration) * time.Second).Unix(),
		Rights: telebot.Rights{
			CanSendMessages: false,
			CanSendPolls:    false,
			CanSendOther:    false,
			CanAddPreviews:  false,
		},
	}
}

type warningRecord struct {
	Count      int      `json:"count"`
	LastWarned string   `json:"last_warned"`
	Reasons    []string `json:"reasons"`
}

func recordRuleWarning(ctx context.Context, rdb *redis.Client, botID string, chatID, userID int64, reason string) (int, error) {
	if rdb == nil || botID == "" {
		return 0, fmt.Errorf("warning store unavailable")
	}
	key, field := fmt.Sprintf("warns:%s:%d", botID, chatID), strconv.FormatInt(userID, 10)
	record := warningRecord{Reasons: []string{}}
	if raw, err := rdb.HGet(ctx, key, field).Result(); err == nil {
		if err := json.Unmarshal([]byte(raw), &record); err != nil {
			return 0, fmt.Errorf("decode warning record: %w", err)
		}
	} else if err != redis.Nil {
		return 0, fmt.Errorf("load warning record: %w", err)
	}
	if record.Reasons == nil {
		record.Reasons = []string{}
	}
	record.Count++
	record.LastWarned = time.Now().UTC().Format(time.RFC3339)
	if reason != "" {
		record.Reasons = append(record.Reasons, reason)
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return 0, err
	}
	pipe := rdb.Pipeline()
	pipe.HSet(ctx, key, field, raw)
	pipe.Expire(ctx, key, 30*24*time.Hour)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("save warning record: %w", err)
	}
	return record.Count, nil
}

func (e *Engine) executeAction(ctx context.Context, action Action, msg *telebot.Message, triggerType, botID string) (string, error) {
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
		if msg.Sender == nil {
			// 定时触发等无来源消息场景：降级为发送到规则所在群
			if _, err := e.Bot.Send(msg.Chat, text); err != nil {
				return "", err
			}
			return "sent", nil
		}
		_, err := e.Bot.Reply(msg, text)
		return "replied", err

	case "mute":
		duration := getIntConfig(action.Config, "duration", 3600)
		if msg == nil || msg.Chat == nil || msg.Sender == nil {
			return "", fmt.Errorf("mute requires a chat and user")
		}
		if duration <= 0 {
			return "", fmt.Errorf("mute duration must be positive")
		}
		err := e.Bot.Restrict(msg.Chat, newMuteMember(msg.Sender, duration, time.Now()))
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
		if msg == nil || msg.Chat == nil || msg.Sender == nil {
			return "", fmt.Errorf("warn requires a chat and user")
		}
		reason := getStringConfig(action.Config, "reason", "违反群规")
		count, err := recordRuleWarning(ctx, e.Redis, botID, msg.Chat.ID, msg.Sender.ID, reason)
		if err != nil {
			return "", err
		}
		name := "用户 " + strconv.FormatInt(msg.Sender.ID, 10)
		if msg.Sender.Username != "" {
			name = "@" + msg.Sender.Username
		}
		if _, err := e.Bot.Send(msg.Chat, fmt.Sprintf("⚠️ %s 收到警告（%d 次）：%s", name, count, reason)); err != nil {
			return "", err
		}
		return fmt.Sprintf("warned: %s (%d)", reason, count), nil

	case "send_to_chat":
		text := getStringConfig(action.Config, "text", "")
		if text == "" {
			return "", fmt.Errorf("text is empty")
		}
		_, err := e.Bot.Send(msg.Chat, text)
		return "sent", err

	case "forward":
		target := getStringConfig(action.Config, "target_chat", "")
		if target == "" {
			return "", fmt.Errorf("forward target_chat 为空")
		}
		chat, err := parseChatTarget(target)
		if err != nil {
			return "", err
		}
		if _, err := e.Bot.Forward(chat, msg); err != nil {
			return "", fmt.Errorf("转发失败: %w", err)
		}
		return "forwarded", nil

	case "webhook":
		url := getStringConfig(action.Config, "url", "")
		if url == "" {
			return "", fmt.Errorf("webhook url 为空")
		}
		method := getStringConfig(action.Config, "method", "POST")
		secret := getStringConfig(action.Config, "sign_secret", "")
		bodyTpl := getStringConfig(action.Config, "body_template", "")
		if err := e.postWebhook(url, method, secret, bodyTpl, msg, map[string]interface{}{"trigger_type": triggerType}); err != nil {
			return "", fmt.Errorf("webhook 失败: %w", err)
		}
		return "webhook sent", nil

	default:
		return "", fmt.Errorf("unknown action type: %s", action.Type)
	}
}

// ============ 辅助函数 ============

// parseChatTarget 解析转发目标：支持整数 chat_id（可带 -100 前缀）或 @username。
func parseChatTarget(s string) (*telebot.Chat, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("target_chat 为空")
	}
	if id, err := strconv.ParseInt(s, 10, 64); err == nil {
		return &telebot.Chat{ID: id}, nil
	}
	if strings.HasPrefix(s, "@") || !isIntegerTarget(s) {
		return &telebot.Chat{Username: strings.TrimPrefix(s, "@")}, nil
	}
	return nil, fmt.Errorf("无效的 target_chat: %s", s)
}

func isIntegerTarget(s string) bool {
	if s == "" || s == "+" || s == "-" {
		return false
	}
	if s[0] == '+' || s[0] == '-' {
		s = s[1:]
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// postWebhook 向外部 URL 发送 JSON 事件；可带 HMAC-SHA256 签名（header X-Signature）。
// 超时 5s，失败返回错误（不阻塞主流程）。
func (e *Engine) postWebhook(rawURL, method, secret, bodyTpl string, msg *telebot.Message, extra map[string]interface{}) error {
	payload := map[string]interface{}{
		"event":     "rule_triggered",
		"timestamp": time.Now().Unix(),
	}
	if msg != nil {
		payload["chat_id"] = msg.Chat.ID
		payload["text"] = msg.Text
		payload["caption"] = msg.Caption
		payload["message_type"] = getMessageType(msg)
		if msg.Sender != nil {
			payload["user"] = map[string]interface{}{
				"id":         msg.Sender.ID,
				"username":   msg.Sender.Username,
				"first_name": msg.Sender.FirstName,
			}
		}
	}
	for k, v := range extra {
		payload[k] = v
	}
	if bodyTpl != "" {
		var tpl map[string]interface{}
		if err := json.Unmarshal([]byte(bodyTpl), &tpl); err == nil {
			for k, v := range tpl {
				payload[k] = v
			}
		}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(method, rawURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		req.Header.Set("X-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("webhook 返回 HTTP %d", resp.StatusCode)
	}
	return nil
}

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

func getBoolConfig(config map[string]interface{}, key string, defaultVal bool) bool {
	if val, ok := config[key]; ok {
		if b, ok := val.(bool); ok {
			return b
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
