package ruleengine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/planutil"
	"github.com/telegrambothub/backend/internal/skillmetrics"
	telebot "gopkg.in/telebot.v3"
)

type SkillBinding struct {
	Value   string `json:"value"`
	SkillID string `json:"skill_id"`
	LabelZH string `json:"label_zh"`
	LabelEN string `json:"label_en"`
}

var SkillEvents = []SkillBinding{
	{"skill.captcha.passed", "captcha", "入群验证通过", "Verification passed"},
	{"skill.rules.accepted", "rules", "成员确认群规", "Rules accepted"},
	{"skill.checkin.completed", "checkin", "每日签到成功", "Check-in credited"},
	{"skill.auto-reply.replied", "auto-reply", "关键词回复成功", "Keyword reply sent"},
	{"skill.custom-commands.triggered", "custom-commands", "自定义命令回复成功", "Custom command replied"},
	{"skill.commerce.paid", "commerce", "商城订单支付成功", "Store order paid"},
}

// Only non-mutating commands which cannot emit another skill event.
var SkillCommands = []SkillBinding{
	{"rules", "rules", "查看群规 /rules", "Group rules /rules"},
	{"checkin_rank", "checkin", "签到积分榜 /checkin_rank", "Leaderboard /checkin_rank"},
	{"lottery_status", "lottery", "抽奖状态 /lottery_status", "Lottery status /lottery_status"},
	{"poll_list", "polls", "投票列表 /poll_list", "Poll list /poll_list"},
}

func SkillFor(value string, bindings []SkillBinding) string {
	for _, b := range bindings {
		if b.Value == value {
			return b.SkillID
		}
	}
	return ""
}

func skillCommand(a Action) (string, error) {
	name := getStringConfig(a.Config, "command", "")
	if SkillFor(name, SkillCommands) == "" {
		return "", errors.New("select a supported skill command")
	}
	for key := range a.Config {
		if key != "command" && key != "node_id" {
			return "", errors.New("skill commands cannot override arguments or scope")
		}
	}
	return name, nil
}

type SkillRef struct{ Skill, Command, NodeID string }

// Walk both sides, including locked subflows; a simulation visits only the selected side.
func (e *Engine) SkillRefs(ctx context.Context, r Rule) ([]SkillRef, []ActionIssue) {
	var refs []SkillRef
	var issues []ActionIssue
	source := SkillFor(r.Trigger.Type, SkillEvents)
	if source != "" {
		refs = append(refs, SkillRef{source, "", "trigger"})
	} else if strings.HasPrefix(r.Trigger.Type, "skill.") {
		issues = append(issues, ActionIssue{"unknown_skill_event", "Unsupported skill event", "trigger", "error"})
	}
	seen, active := map[string]bool{}, map[string]bool{}
	var walk func([]Action, int)
	walk = func(actions []Action, depth int) {
		if depth > 8 {
			issues = append(issues, ActionIssue{"maximum_depth", "Maximum action depth exceeded", "workflow", "error"})
			return
		}
		for i, a := range actions {
			id := getStringConfig(a.Config, "node_id", fmt.Sprintf("action-%d", i))
			switch a.Type {
			case "call_skill":
				command, err := skillCommand(a)
				if err != nil {
					issues = append(issues, ActionIssue{"invalid_skill_command", err.Error(), id, "error"})
					continue
				}
				refs = append(refs, SkillRef{SkillFor(command, SkillCommands), command, id})
			case "branch", "if":
				branch, _, err := branchForAction(a)
				if err != nil {
					issues = append(issues, ActionIssue{"invalid_branch", err.Error(), id, "error"})
					continue
				}
				walk(branch.Then, depth+1)
				walk(branch.Else, depth+1)
			case "call_subflow":
				nested, key, err := e.loadSubflow(ctx, r.TenantID, a)
				if err != nil {
					issues = append(issues, ActionIssue{"invalid_subflow", err.Error(), id, "error"})
					continue
				}
				if active[key] {
					issues = append(issues, ActionIssue{"subflow_cycle", "Subflow cycle detected", id, "error"})
					continue
				}
				if !seen[key] {
					seen[key], active[key] = true, true
					walk(nested, depth+1)
					delete(active, key)
				}
			case "mute", "kick", "ban", "warn":
				if r.Trigger.Type == TriggerScheduled {
					issues = append(issues, ActionIssue{"no_source_user", "Scheduled events have no user", id, "error"})
				}
			case "delete_message", "forward":
				if source != "" || r.Trigger.Type == TriggerScheduled {
					issues = append(issues, ActionIssue{"no_source_message", "Skill events have no source message. Use send to chat instead.", id, "error"})
				}
			}
		}
	}
	walk(r.Actions, 0)
	return refs, issues
}

func (e *Engine) SkillIssues(ctx context.Context, r Rule) []ActionIssue {
	if strings.HasPrefix(r.Trigger.Type, "skill.") && len(r.Actions) == 0 {
		return []ActionIssue{{"empty_actions", "Add an action for the skill event", "trigger", "error"}}
	}
	refs, issues := e.SkillRefs(ctx, r)
	var bot string
	var chat int64
	if r.BotID != nil {
		bot = *r.BotID
	}
	if r.ChatID != nil {
		chat = *r.ChatID
	}
	checked := map[string]error{}
	for _, ref := range refs {
		key := ref.Skill + ":" + ref.Command
		err, ok := checked[key]
		if !ok {
			var cfg map[string]any
			cfg, err = e.skillConfig(ctx, r.TenantID, bot, chat, ref.Skill, ref.Command)
			if err == nil && ref.Command == "rules" && (r.Trigger.Type == TriggerMemberJoin || r.Trigger.Type == "skill.captcha.passed") && cfg["show_on_join"] != false {
				issues = append(issues, ActionIssue{"duplicate_rules", "Rules are already shown on join. Disable automatic display or remove this action.", ref.NodeID, "warning"})
			}
			checked[key] = err
		}
		if err != nil {
			issues = append(issues, ActionIssue{"skill_unavailable", err.Error(), ref.NodeID, "error"})
		}
	}
	return issues
}

type CommandPolicy struct {
	Name     string
	Enabled  bool
	MenuOnly bool `json:"menu_only"`
	Scope    struct {
		Visible    *bool
		Visibility string
		ChatTypes  []string `json:"chat_types"`
	}
	Rate struct{ Enabled bool } `json:"rate_limit"`
}

// Use a read-only plan check: planning a workflow must not update subscriptions.
func (e *Engine) skillConfig(ctx context.Context, tenant, bot string, chat int64, skill, command string) (map[string]any, error) {
	if bot == "" || chat == 0 || tenant == "" || e.DB == nil {
		return nil, errors.New("select a bot and group for skill orchestration")
	}
	var config map[string]any
	var active, minPlan, plan, chatType string
	var public bool
	var commands []CommandPolicy
	err := e.DB.QueryRow(ctx, `SELECT s.config, COALESCE(p.value,'true'),COALESCE(m.value,'free'),
        CASE WHEN EXISTS(SELECT 1 FROM subscriptions WHERE tenant_id=t.id AND status='active' AND current_period_end<NOW()) THEN 'free' ELSE t.plan END,
        COALESCE(c.type,''), COALESCE(cs.visible,true) AND NOT COALESCE(cs.admin_only,false),
        (SELECT config->'commands' FROM interaction_versions WHERE bot_id=s.bot_id AND chat_id=s.chat_id AND tenant_id=t.id AND status='published' ORDER BY version DESC LIMIT 1)
        FROM skill_instances s JOIN bots b ON b.id=s.bot_id JOIN tenants t ON t.id=b.tenant_id
        JOIN chats c ON c.bot_id=b.id AND c.id=s.chat_id
        LEFT JOIN system_settings p ON p.key='skill_enabled.'||s.skill_id
        LEFT JOIN system_settings m ON m.key='skill_min_plan.'||s.skill_id
        LEFT JOIN command_settings cs ON cs.bot_id=b.id AND cs.chat_id=c.id AND cs.command_name=$5
        WHERE t.id=$1 AND b.id=$2 AND c.id=$3 AND s.skill_id=$4 AND s.enabled`, tenant, bot, chat, skill, command).Scan(&config, &active, &minPlan, &plan, &chatType, &public, &commands)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("enable %s in the selected group", skill)
	}
	if err != nil {
		return nil, errors.New("cannot verify skill availability")
	}
	if !database.ParseBoolSetting(active, false) || !planutil.Allows(plan, minPlan) {
		return nil, fmt.Errorf("%s unavailable under current platform policy or plan", skill)
	}
	if command == "" {
		if skill == "rules" && (config["force_accept"] != true || config["show_on_join"] == false) {
			return nil, errors.New("enable rules on join and mandatory acceptance")
		}
		return config, nil
	}
	if e.DraftCommands != nil {
		commands = e.DraftCommands
	}
	for _, c := range commands {
		if strings.ToLower(strings.TrimPrefix(c.Name, "/")) != command {
			continue
		}
		if !c.Enabled || !c.MenuOnly || c.Rate.Enabled || c.Scope.Visible != nil && !*c.Scope.Visible || c.Scope.Visibility != "" && c.Scope.Visibility != "all" || len(c.Scope.ChatTypes) > 0 && !slices.Contains(c.Scope.ChatTypes, chatType) {
			public = false
		}
	}
	if !public {
		return nil, fmt.Errorf("/%s must be an enabled, unrestricted built-in command", command)
	}
	return config, nil
}

func (e *Engine) checkSkillSource(ctx context.Context, r Rule) error {
	source := SkillFor(r.Trigger.Type, SkillEvents)
	if source == "" {
		return nil
	}
	if r.ChatID == nil || r.BotID == nil {
		return errors.New("select a bot and group for skill orchestration")
	}
	_, err := e.skillConfig(ctx, r.TenantID, *r.BotID, *r.ChatID, source, "")
	return err
}

func (e *Engine) invokeSkill(ctx context.Context, tenant, bot string, msg *telebot.Message, a Action) (result string, err error) {
	command, err := skillCommand(a)
	if err != nil {
		return "", err
	}
	skill := SkillFor(command, SkillCommands)
	start := time.Now()
	defer func() {
		skillmetrics.Observe(skill, "orchestration", time.Since(start), err != nil)
		status := "orchestration_sent"
		if err != nil {
			status = "orchestration_failed"
		}
		_, logErr := e.DB.Exec(ctx, `INSERT INTO message_logs(bot_id,chat_id,username,text,action,skill)
            SELECT b.id,c.id,'','',$3,$4 FROM bots b JOIN chats c ON c.bot_id=b.id WHERE b.id=$1 AND c.id=$2 AND b.tenant_id=$5`, bot, msg.Chat.ID, status, skill, tenant)
		if logErr != nil {
			log.Printf("skill orchestration log failed: %T", logErr)
		}
	}()
	cfg, err := e.skillConfig(ctx, tenant, bot, msg.Chat.ID, skill, command)
	if err != nil {
		return "", err
	}
	if e.SendSkill == nil {
		return "", fmt.Errorf("/%s delivery failed", command)
	}
	if err := e.SendSkill(bot, msg.Chat, command, cfg); err != nil {
		if deliveryUncertain(err) {
			return "", ErrMissingReceipt
		}
		return "", fmt.Errorf("/%s delivery failed", command)
	}
	return "/" + command, nil
}
