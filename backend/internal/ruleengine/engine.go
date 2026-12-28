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
	"net/url"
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
	Version       *int   `json:"published_version,omitempty"`
	Lifecycle     string `json:"lifecycle_status,omitempty"`
	SourceEventID string `json:"-"`
	run           *execution
	path          string
	ID            string        `json:"id"`
	TenantID      string        `json:"tenant_id"`
	BotID         *string       `json:"bot_id,omitempty"`
	ChatID        *int64        `json:"chat_id,omitempty"`
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	Trigger       TriggerConfig `json:"trigger"`
	Conditions    []Condition   `json:"conditions"`
	Actions       []Action      `json:"actions"`
	Priority      int           `json:"priority"`
	Enabled       bool          `json:"enabled"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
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
	DraftCommands []CommandPolicy
	SendSkill     func(botID string, chat *telebot.Chat, command string, cfg map[string]any) error
	DB            *pgxpool.Pool
	Redis         *redis.Client
	Bot           *telebot.Bot
}

func NewEngine(db *pgxpool.Pool, rdb *redis.Client, bot *telebot.Bot) *Engine {
	return &Engine{DB: db, Redis: rdb, Bot: bot}
}

func (e *Engine) EvaluateMessage(ctx context.Context, rule Rule, msg *telebot.Message) (bool, error) {
	return e.EvaluateEvent(rule, TriggerMessage, msg)
}

func (e *Engine) EvaluateMemberJoin(ctx context.Context, rule Rule, msg *telebot.Message) (bool, error) {
	return e.EvaluateEvent(rule, TriggerMemberJoin, msg)
}

func (e *Engine) EvaluateMemberLeave(ctx context.Context, rule Rule, msg *telebot.Message) (bool, error) {
	return e.EvaluateEvent(rule, TriggerMemberLeave, msg)
}

func (e *Engine) EvaluateEvent(rule Rule, trigger string, msg *telebot.Message) (bool, error) {
	if !rule.Enabled || rule.Trigger.Type != trigger {
		return false, nil
	}
	for _, cond := range rule.Conditions {
		if ok, err := e.evaluateCondition(cond, msg); err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// ExecuteActions 执行规则动作
func (e *Engine) ExecuteActions(ctx context.Context, rule Rule, msg *telebot.Message, eventValues ...map[string]interface{}) []string {
	if rule.ChatID != nil && (msg == nil || msg.Chat == nil || *rule.ChatID != msg.Chat.ID) {
		return []string{"❌ trigger: group mismatch"}
	}
	if e.DB == nil || msg == nil || msg.Chat == nil {
		return []string{"❌ execution unavailable"}
	}
	run, err := e.beginRun(ctx, rule, msg.Chat.ID)
	if err != nil || run == nil {
		return []string{"❌ cannot record execution"}
	}
	if run.duplicate {
		return []string{"already processed"}
	}
	rule.run = run
	defer func() {
		if p := recover(); p != nil {
			run.status, run.reason = "failed", "delivery_unknown"
			run.finish(ctx, e.DB)
			panic(p)
		}
		run.finish(ctx, e.DB)
	}()
	if err := e.checkSkillSource(ctx, rule); err != nil {
		run.status, run.reason = "failed", "source_unavailable"
		return []string{"❌ trigger: " + err.Error()}
	}
	ok, err := consumeExecutionQuota(ctx, e.DB, rule.TenantID, run.id)
	if err != nil {
		run.status, run.reason = "queued", "quota_check_failed"
		return []string{"❌ quota check failed"}
	}
	if !ok {
		run.status, run.reason = "failed", "quota_exceeded"
		return []string{"quota exceeded"}
	}
	botID := ""
	if rule.BotID != nil {
		botID = *rule.BotID
	}
	values := map[string]interface{}{}
	if len(eventValues) > 0 && eventValues[0] != nil {
		values = eventValues[0]
	}
	results, _ := e.executeActionTree(ctx, rule, botID, rule.Actions, msg, values, 0, map[string]bool{})
	for _, line := range results {
		if run.status == "" && strings.HasPrefix(line, "❌") {
			run.status, run.reason = "failed", "invalid_action"
		}
	}
	return results
}

func (e *Engine) executeActionTree(ctx context.Context, rule Rule, botID string, actions []Action, msg *telebot.Message, eventValues map[string]interface{}, depth int, active map[string]bool) ([]string, bool) {
	tenantID := rule.TenantID
	if depth > 8 {
		return []string{"❌ action: maximum execution depth exceeded"}, true
	}
	var results []string
	for index, action := range actions {
		if rule.run != nil && rule.run.status == "failed" {
			return results, true
		}
		node := fmt.Sprintf("%saction-%d", rule.path, index)
		if action.Type == "branch" || action.Type == "if" {
			branch, _, branchErr := branchForAction(action)
			if branchErr != nil {
				results = append(results, fmt.Sprintf("❌ %s: %v", action.Type, branchErr))
				if action.OnError == "stop" {
					return results, true
				}
				continue
			}
			name, err := rule.run.step(ctx, e.DB, node, action.Type, func() (string, error) {
				matched, err := e.evaluateBranch(ctx, tenantID, branch.If, msg)
				if matched {
					return "then", err
				}
				return "else", err
			})
			if err != nil {
				results = append(results, fmt.Sprintf("❌ branch: %v", err))
				if action.OnError == "stop" {
					return results, true
				}
				continue
			}
			selected := branch.Else
			if name == "then" {
				selected = branch.Then
			}
			results = append(results, "✅ branch: "+name)
			childRule := rule
			childRule.path = node + "/" + name + "/"
			nested, stopped := e.executeActionTree(ctx, childRule, botID, selected, msg, eventValues, depth+1, active)
			results = append(results, nested...)
			if stopped {
				return results, true
			}
			continue
		}
		if action.Type == "call_subflow" {
			nested, key, err := e.loadSubflow(ctx, tenantID, action)
			if err != nil {
				results = append(results, fmt.Sprintf("❌ call_subflow: %v", err))
				if action.OnError == "stop" {
					return results, true
				}
				continue
			}
			if active[key] {
				results = append(results, fmt.Sprintf("❌ call_subflow: cycle detected at %s", key))
				if action.OnError == "stop" {
					return results, true
				}
				continue
			}
			active[key] = true
			childRule := rule
			childRule.path = node + "/subflow/"
			child, stopped := e.executeActionTree(ctx, childRule, botID, nested, msg, eventValues, depth+1, active)
			results = append(results, child...)
			delete(active, key)
			if stopped && action.OnError == "stop" {
				return results, true
			}
			continue
		}
		if action.Type == "call_skill" && rule.ChatID == nil {
			return append(results, "❌ call_skill: select a bot and group for skill orchestration"), true
		}
		result, err := rule.run.step(ctx, e.DB, node, action.Type, func() (string, error) {
			return e.executeAction(ctx, action, msg, rule.Trigger.Type, tenantID, botID, eventValues)
		})
		if err != nil {
			label := action.Type
			if action.Type == "call_skill" && depth == 0 {
				label = fmt.Sprintf("call_skill[action-%d]", index)
			}
			results = append(results, fmt.Sprintf("❌ %s: %v", label, err))
			if action.OnError == "stop" {
				return results, true
			}
		} else {
			results = append(results, fmt.Sprintf("✅ %s: %s", action.Type, result))
		}
	}

	return results, false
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
	if err := ValidateBranchCondition(cond); err != nil {
		return false, err
	}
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

func ValidateBranchCondition(cond BranchCondition) error {
	if cond.Source == "" {
		cond.Source = "message"
	}
	switch cond.Source {
	case "message":
		switch cond.Key {
		case "text", "caption", "username", "user_id", "first_name", "last_name", "message_type":
		default:
			return fmt.Errorf("unsupported message field: %s", cond.Key)
		}
	case "var":
		if !regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`).MatchString(cond.Key) {
			return fmt.Errorf("invalid workspace variable key: %s", cond.Key)
		}
	default:
		return fmt.Errorf("unsupported branch source: %s", cond.Source)
	}
	return validateOperator(cond.Operator, cond.Value)
}

func ValidateCondition(cond Condition) error {
	switch cond.Field {
	case "text", "caption", "username", "user_id", "first_name", "last_name", "message_type":
	default:
		return fmt.Errorf("unsupported condition field: %s", cond.Field)
	}
	return validateOperator(cond.Operator, cond.Value)
}

func validateOperator(operator, value string) error {
	if !validOperator(operator) {
		return fmt.Errorf("unsupported condition operator: %s", operator)
	}
	if operator == "regex" {
		if _, err := regexp.Compile(value); err != nil {
			return fmt.Errorf("invalid condition regex: %w", err)
		}
	}
	return nil
}

func validOperator(op string) bool {
	switch op {
	case "contains", "equals", "regex", "starts_with", "ends_with", "is_empty", "is_not_empty":
		return true
	default:
		return false
	}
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

func messageFromEvent(event map[string]interface{}) *telebot.Message {
	msg := &telebot.Message{ID: int(eventInt64(event["message_id"]))}
	if _, ok := event["chat_id"]; ok {
		msg.Chat = &telebot.Chat{ID: eventInt64(event["chat_id"])}
	}
	if _, ok := event["user_id"]; ok || eventString(event["username"]) != "" || eventString(event["first_name"]) != "" {
		msg.Sender = &telebot.User{ID: eventInt64(event["user_id"]), Username: eventString(event["username"]), FirstName: eventString(event["first_name"]), LastName: eventString(event["last_name"])}
	}
	msg.Text, msg.Caption = eventString(event["text"]), eventString(event["caption"])
	switch eventString(event["message_type"]) {
	case "photo":
		msg.Photo = &telebot.Photo{}
	case "video":
		msg.Video = &telebot.Video{}
	case "document":
		msg.Document = &telebot.Document{}
	case "sticker":
		msg.Sticker = &telebot.Sticker{}
	case "animation":
		msg.Animation = &telebot.Animation{}
	case "voice":
		msg.Voice = &telebot.Voice{}
	case "audio":
		msg.Audio = &telebot.Audio{}
	}
	msg.UserJoined, msg.UserLeft = msg.Sender, msg.Sender
	return msg
}

func eventString(value interface{}) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func eventInt64(value interface{}) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(eventString(value)), 10, 64)
	if parsed != 0 {
		return parsed
	}
	if number, ok := value.(float64); ok {
		return int64(number)
	}
	if number, ok := value.(int); ok {
		return int64(number)
	}
	if number, ok := value.(int64); ok {
		return number
	}
	return 0
}

func validateActionConfig(action Action) error {
	config := action.Config
	switch action.Type {
	case "call_skill":
		_, err := skillCommand(action)
		return err
	case "delete_message", "kick", "ban", "warn":
		return nil
	case "reply", "send_to_chat":
		if getStringConfig(config, "text", "") == "" {
			return fmt.Errorf("text is empty")
		}
	case "mute":
		if getIntConfig(config, "duration", 3600) <= 0 {
			return fmt.Errorf("mute duration must be positive")
		}
	case "forward":
		if _, err := parseChatTarget(getStringConfig(config, "target_chat", "")); err != nil {
			return err
		}
	case "webhook":
		rawURL := getStringConfig(config, "url", "")
		parsed, err := url.ParseRequestURI(rawURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			return fmt.Errorf("invalid webhook url")
		}
	case "call_subflow":
		if getIntConfig(config, "version", 0) <= 0 || (getStringConfig(config, "subflow_id", "") == "" && getStringConfig(config, "subflow_name", "") == "") {
			return fmt.Errorf("locked subflow reference and version are required")
		}
	default:
		return fmt.Errorf("unknown action type: %s", action.Type)
	}
	return nil
}

func ValidateActionConfig(action Action) error {
	if action.Type == "branch" || action.Type == "if" {
		branch, _, err := branchForAction(action)
		if err != nil {
			return err
		}
		return ValidateBranchCondition(branch.If)
	}
	return validateActionConfig(action)
}

type ActionIssue struct {
	Code     string
	Message  string
	NodeID   string
	Severity string
}

func ValidateActions(actions []Action) []ActionIssue {
	var issues []ActionIssue
	var walk func([]Action, int)
	walk = func(list []Action, depth int) {
		for index, action := range list {
			nodeID := getStringConfig(action.Config, "node_id", fmt.Sprintf("action-%d", index))
			if depth > 8 {
				issues = append(issues, ActionIssue{Code: "maximum_depth", Message: "maximum action depth exceeded", NodeID: nodeID, Severity: "error"})
				return
			}
			if action.Type == "branch" || action.Type == "if" {
				branch, _, err := branchForAction(action)
				if err != nil {
					issues = append(issues, ActionIssue{Code: "invalid_branch", Message: err.Error(), NodeID: nodeID, Severity: "error"})
					continue
				}
				if err := ValidateBranchCondition(branch.If); err != nil {
					issues = append(issues, ActionIssue{Code: "invalid_branch_condition", Message: err.Error(), NodeID: nodeID, Severity: "error"})
				}
				if len(branch.Then) == 0 || len(branch.Else) == 0 {
					issues = append(issues, ActionIssue{Code: "empty_branch", Message: "branch contains an empty path", NodeID: nodeID, Severity: "warning"})
				}
				walk(branch.Then, depth+1)
				walk(branch.Else, depth+1)
				continue
			}
			if strings.TrimSpace(action.Type) == "" {
				issues = append(issues, ActionIssue{Code: "missing_action_type", NodeID: nodeID, Severity: "error"})
				continue
			}
			if action.Type == "call_subflow" {
				if getIntConfig(action.Config, "version", 0) <= 0 {
					issues = append(issues, ActionIssue{Code: "subflow_version_required", Message: "version is required and must be locked", NodeID: nodeID, Severity: "error"})
				}
				if getStringConfig(action.Config, "subflow_id", "") == "" && getStringConfig(action.Config, "subflow_name", "") == "" {
					issues = append(issues, ActionIssue{Code: "subflow_reference_required", Message: "subflow_id or subflow_name is required", NodeID: nodeID, Severity: "error"})
				}
				continue
			}
			if err := validateActionConfig(action); err != nil {
				code := "invalid_action"
				if strings.HasPrefix(err.Error(), "unknown action type:") {
					code = "unknown_action"
				}
				issues = append(issues, ActionIssue{Code: code, Message: err.Error(), NodeID: nodeID, Severity: "error"})
			}
		}
	}
	walk(actions, 0)
	return issues
}

func validateAction(action Action, msg *telebot.Message, botID string) error {
	if err := validateActionConfig(action); err != nil {
		return err
	}
	if msg == nil || msg.Chat == nil {
		return fmt.Errorf("action requires a chat")
	}
	switch action.Type {
	case "delete_message", "forward":
		if msg.ID <= 0 {
			return fmt.Errorf("action requires a source message")
		}
	case "mute", "kick", "ban", "warn":
		if msg.Sender == nil {
			return fmt.Errorf("action requires a user")
		}
	}
	if action.Type == "warn" && botID == "" {
		return fmt.Errorf("warn requires a bot")
	}
	return nil
}

type SimulationStep struct {
	Position   int                    `json:"position"`
	NodeID     string                 `json:"node_id"`
	ActionType string                 `json:"action_type"`
	Status     string                 `json:"status"`
	Input      map[string]interface{} `json:"input"`
	Output     map[string]interface{} `json:"output"`
	Error      string                 `json:"error,omitempty"`
}

func (e *Engine) PlanRule(ctx context.Context, rule Rule, event map[string]interface{}) (bool, []SimulationStep) {
	rule.Enabled = true
	msg := messageFromEvent(event)
	if rule.ChatID != nil {
		msg.Chat = &telebot.Chat{ID: *rule.ChatID}
	}
	var matched bool
	var err error
	switch rule.Trigger.Type {
	case TriggerMessage:
		matched, err = e.EvaluateMessage(ctx, rule, msg)
	case TriggerMemberJoin:
		matched, err = e.EvaluateMemberJoin(ctx, rule, msg)
	case TriggerMemberLeave:
		matched, err = e.EvaluateMemberLeave(ctx, rule, msg)
	case TriggerScheduled:
		msg = &telebot.Message{Chat: msg.Chat}
		matched = rule.Enabled
	default:
		if SkillFor(rule.Trigger.Type, SkillEvents) == "" {
			err = fmt.Errorf("unsupported trigger type: %s", rule.Trigger.Type)
		} else {
			msg = &telebot.Message{ID: msg.ID, Chat: msg.Chat, Sender: msg.Sender}
			trigger := eventString(event["event_type"])
			if trigger == "" {
				trigger = rule.Trigger.Type
			}
			matched, err = e.EvaluateEvent(rule, trigger, msg)
			if err == nil && matched {
				err = e.checkSkillSource(ctx, rule)
			}
		}
	}
	if err != nil {
		return false, []SimulationStep{{NodeID: "trigger", ActionType: "condition", Status: "failed", Input: event, Output: map[string]interface{}{"dry_run": true}, Error: err.Error()}}
	}
	botID := ""
	if rule.BotID != nil && rule.ChatID != nil {
		botID = *rule.BotID
	}
	steps, _ := e.planActionTree(ctx, rule.TenantID, botID, rule.Trigger.Type, rule.Actions, msg, event, 0, map[string]bool{}, !matched)
	for index := range steps {
		steps[index].Position = index
	}
	return matched, steps
}

func (e *Engine) planActionTree(ctx context.Context, tenantID, botID, triggerType string, actions []Action, msg *telebot.Message, event map[string]interface{}, depth int, active map[string]bool, skipped bool) ([]SimulationStep, bool) {
	var steps []SimulationStep
	stoppedHere := false
	for i, action := range actions {
		step := SimulationStep{Position: len(steps), NodeID: fmt.Sprintf("action-%d", i), ActionType: action.Type, Status: "planned", Input: event, Output: map[string]interface{}{"dry_run": true, "would_execute": action.Type}}
		if id := getStringConfig(action.Config, "node_id", ""); id != "" {
			step.NodeID = id
		}
		if skipped {
			step.Status = "skipped"
			steps = append(steps, step)
			continue
		}
		resolved, templateErr := resolveActionTemplates(action, eventTemplateValues(triggerType, msg, event))
		if templateErr != nil {
			step.Status, step.Error = "failed", templateErr.Error()
			step.Output["error"] = templateErr.Error()
			steps = append(steps, step)
			if action.OnError == "stop" {
				stoppedHere = true
				skipped = true
			}
			continue
		}
		for _, key := range []string{"text", "reason", "body_template"} {
			if original, ok := action.Config[key].(string); ok && eventPlaceholder.MatchString(original) {
				step.Output["resolved_"+key] = resolved.Config[key]
			}
		}
		action = resolved
		fail := func(err error) {
			step.Status, step.Error = "failed", err.Error()
			step.Output["error"] = err.Error()
			steps = append(steps, step)
		}
		if depth > 8 {
			fail(fmt.Errorf("maximum execution depth exceeded"))
		} else if action.Type == "branch" || action.Type == "if" {
			branch, _, err := branchForAction(action)
			if err == nil {
				err = ValidateBranchCondition(branch.If)
			}
			matched := false
			if err == nil {
				matched, err = e.evaluateBranch(ctx, tenantID, branch.If, msg)
			}
			if err != nil {
				fail(err)
			} else {
				selected, omitted, name := branch.Else, branch.Then, "else"
				if matched {
					selected, omitted, name = branch.Then, branch.Else, "then"
				}
				step.Output["branch_taken"] = name
				steps = append(steps, step)
				child, stopped := e.planActionTree(ctx, tenantID, botID, triggerType, selected, msg, event, depth+1, active, false)
				steps = append(steps, child...)
				if stopped {
					return steps, true
				}
				omittedSteps, _ := e.planActionTree(ctx, tenantID, botID, triggerType, omitted, msg, event, depth+1, active, true)
				steps = append(steps, omittedSteps...)
			}
		} else if action.Type == "call_subflow" {
			nested, key, err := e.loadSubflow(ctx, tenantID, action)
			if err == nil && active[key] {
				err = fmt.Errorf("subflow cycle detected at %s", key)
			}
			if err != nil {
				fail(err)
			} else {
				active[key] = true
				steps = append(steps, step)
				child, stopped := e.planActionTree(ctx, tenantID, botID, triggerType, nested, msg, event, depth+1, active, false)
				steps = append(steps, child...)
				delete(active, key)
				if stopped {
					return steps, true
				}
			}
		} else if err := validateActionConfig(action); err != nil {
			fail(err)
		} else if action.Type == "call_skill" {
			command, _ := skillCommand(action)
			skill := SkillFor(command, SkillCommands)
			step.Output["skill_id"], step.Output["command"] = skill, command
			var chat int64
			if msg.Chat != nil {
				chat = msg.Chat.ID
			}
			if _, err := e.skillConfig(ctx, tenantID, botID, chat, skill, command); err != nil {
				fail(err)
			} else {
				steps = append(steps, step)
			}
		} else {
			steps = append(steps, step)
		}
		if len(steps) > 0 && steps[len(steps)-1].Status == "failed" && action.OnError == "stop" {
			stoppedHere, skipped = true, true
		}
	}
	return steps, stoppedHere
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
	if err := ValidateCondition(cond); err != nil {
		return false, err
	}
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

// Both Studio and the warning skill update the same member record.
var changeWarning = redis.NewScript(`local raw=redis.call('HGET',KEYS[1],ARGV[1])
local r=raw and cjson.decode(raw) or {count=0}
if not r.reasons or r.reasons==cjson.null then r.reasons={} end
if ARGV[2]=='1' then
    if r.count<=1 then redis.call('HDEL',KEYS[1],ARGV[1]); return 0 end
    r.count=r.count-1
    if #r.reasons>0 then table.remove(r.reasons) end
else
    r.count=r.count+1
    r.last_warned=ARGV[3]
    if ARGV[4]~='' then table.insert(r.reasons,ARGV[4]) end
end
if #r.reasons==0 then r.reasons=nil end
redis.call('HSET',KEYS[1],ARGV[1],cjson.encode(r))
if ARGV[2]~='1' then redis.call('EXPIRE',KEYS[1],ARGV[5]) end
return r.count`)

func ChangeWarning(ctx context.Context, rdb *redis.Client, botID string, chatID, userID int64, reason string, days int, remove bool) (int, error) {
	if rdb == nil || botID == "" {
		return 0, fmt.Errorf("warning store unavailable")
	}
	key := fmt.Sprintf("warns:%s:%d", botID, chatID)
	return changeWarning.Run(ctx, rdb, []string{key}, userID, remove, time.Now().UTC().Format(time.RFC3339), reason, days*86400).Int()
}

func (e *Engine) executeAction(ctx context.Context, action Action, msg *telebot.Message, triggerType, tenantID, botID string, eventValues map[string]interface{}) (string, error) {
	resolved, err := resolveActionTemplates(action, eventTemplateValues(triggerType, msg, eventValues))
	if err != nil {
		return "", err
	}
	action = resolved
	if err := validateAction(action, msg, botID); err != nil {
		return "", err
	}
	if e.Bot == nil {
		return "bot not available", fmt.Errorf("bot not initialized")
	}

	switch action.Type {
	case "call_skill":
		return e.invokeSkill(ctx, tenantID, botID, msg, action)
	case "delete_message":
		return "deleted", e.Bot.Delete(msg)

	case "reply":
		text := getStringConfig(action.Config, "text", "")
		if text == "" {
			return "", fmt.Errorf("reply text is empty")
		}
		if msg.Sender == nil || msg.ID <= 0 {
			// 定时触发等无来源消息场景：降级为发送到规则所在群
			if sent, err := e.Bot.Send(msg.Chat, text); err != nil {
				return "", err
			} else if sent == nil || sent.ID <= 0 {
				return "", ErrMissingReceipt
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
		count, err := ChangeWarning(ctx, e.Redis, botID, msg.Chat.ID, msg.Sender.ID, reason, 30, false)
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
		sent, err := e.Bot.Send(msg.Chat, text)
		if err == nil && (sent == nil || sent.ID <= 0) {
			return "", ErrMissingReceipt
		}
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
		if err := json.Unmarshal([]byte(bodyTpl), &tpl); err != nil {
			return fmt.Errorf("invalid webhook body template: %w", err)
		}
		for k, v := range tpl {
			payload[k] = v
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
		case string:
			if parsed, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				return parsed
			}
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
		        trigger, conditions, actions, priority, enabled, created_at, updated_at, published_version
		 FROM rules WHERE enabled = true AND tenant_id = (SELECT tenant_id FROM bots WHERE id=$1)
		 AND (bot_id IS NULL OR bot_id = $1)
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
			&r.Priority, &r.Enabled, &r.CreatedAt, &r.UpdatedAt, &r.Version); err != nil {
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
