package botengine

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/events"
	"github.com/telegrambothub/backend/internal/planutil"
	"github.com/telegrambothub/backend/internal/ruleengine"
	"github.com/telegrambothub/backend/internal/skills"
	"github.com/telegrambothub/backend/internal/twoway"
	telebot "gopkg.in/telebot.v3"
)

type Instance struct {
	ID       string
	Bot      *telebot.Bot
	Registry *skills.SkillRegistry
}

func (i *Instance) Stop() { i.Bot.Stop() }

func (i *Instance) RegisterHandlers() {
	// 文本消息
	i.Bot.Handle(telebot.OnText, func(c telebot.Context) error {
		go i.processMessage(c.Message())
		return nil
	})
	// 媒体消息
	i.Bot.Handle(telebot.OnPhoto, func(c telebot.Context) error {
		go i.processMessage(c.Message())
		return nil
	})
	i.Bot.Handle(telebot.OnVideo, func(c telebot.Context) error {
		go i.processMessage(c.Message())
		return nil
	})
	i.Bot.Handle(telebot.OnDocument, func(c telebot.Context) error {
		go i.processMessage(c.Message())
		return nil
	})
	i.Bot.Handle(telebot.OnSticker, func(c telebot.Context) error {
		go i.processMessage(c.Message())
		return nil
	})
	i.Bot.Handle(telebot.OnAnimation, func(c telebot.Context) error {
		go i.processMessage(c.Message())
		return nil
	})
	i.Bot.Handle(telebot.OnVoice, func(c telebot.Context) error {
		go i.processMessage(c.Message())
		return nil
	})
	for _, endpoint := range []string{telebot.OnAudio, telebot.OnVideoNote, telebot.OnContact, telebot.OnLocation} {
		i.Bot.Handle(endpoint, func(c telebot.Context) error {
			go i.processMessage(c.Message())
			return nil
		})
	}
	// 入群
	i.Bot.Handle(telebot.OnUserJoined, func(c telebot.Context) error {
		go i.processUserJoin(c.Message())
		return nil
	})
	// 退群
	i.Bot.Handle(telebot.OnUserLeft, func(c telebot.Context) error {
		go i.processUserLeave(c.Message())
		return nil
	})
	// 回调
	i.Bot.Handle(telebot.OnCallback, func(c telebot.Context) error {
		go i.processCallback(c.Callback())
		return c.Respond()
	})
	// Bot 自身群组成员状态变化（被加入/移出群组）
	i.Bot.Handle(telebot.OnMyChatMember, func(c telebot.Context) error {
		go i.processMyChatMember(c)
		return nil
	})
	// 注册技能命令
	i.registerSkillCommands()
	// 系统命令
	i.Bot.Handle("/start", func(c telebot.Context) error {
		log.Printf("🔧 命令 /start chat_id=%d", c.Message().Chat.ID)
		return c.Send("👋 你好！我是通过 TelegramBotHub 管理的机器人。")
	})
	i.Bot.Handle("/help", func(c telebot.Context) error {
		log.Printf("🔧 命令 /help chat_id=%d", c.Message().Chat.ID)
		return c.Send("📋 可用命令：\n/start - 开始\n/help - 帮助\n/ping - 测试响应")
	})
	i.Bot.Handle("/ping", func(c telebot.Context) error {
		log.Printf("🔧 命令 /ping chat_id=%d", c.Message().Chat.ID)
		return c.Reply("🏓 Pong!")
	})
	i.Bot.Handle("/menu", func(c telebot.Context) error {
		msg := c.Message()
		if msg == nil || msg.Chat == nil {
			return nil
		}
		log.Printf("🔧 命令 /menu chat_id=%d", msg.Chat.ID)
		if i.showStudioMenu(msg.Chat.ID) {
			return nil
		}
		return i.showButtonPanel(msg.Chat.ID)
	})
}

func (i *Instance) registerSkillCommands() {
	cmdRegistry := i.Registry.CommandRegistry()
	for _, cmd := range cmdRegistry.All() {
		handler := cmd.Handler
		botID := i.ID
		cmdName := cmd.Name
		adminOnly := cmd.AdminOnly
		skillID := cmd.SkillID
		i.Bot.Handle("/"+cmd.Name, func(c telebot.Context) error {
			msg := c.Message()
			if msg != nil && i.executeStudioCommand(msg) {
				i.logMessage(msg, "executed", msg.Text, "studio")
				return nil
			}
			log.Printf("🔧 命令 /%s 被调用 chat_id=%d bot_id=%s admin_only=%v", cmdName, msg.Chat.ID, botID, adminOnly)
			if msg != nil && msg.Chat != nil {
				isGroup := msg.Chat.Type == telebot.ChatGroup || msg.Chat.Type == telebot.ChatSuperGroup
				if !i.platformAllowsSkill(skillID) {
					return c.Reply("⚠️ 该技能当前不可用。")
				}

				// 1. 校验技能是否在本群启用（仅群组场景强制；未启用则不执行）
				var cfgBytes []byte
				if isGroup {
					err := database.Pool.QueryRow(context.Background(),
						`SELECT config FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3 AND enabled=true`,
						botID, msg.Chat.ID, skillID).Scan(&cfgBytes)
					if err != nil {
						log.Printf("🚫 命令 /%s 被拒绝：技能 %s 未在群 %d 启用", cmdName, skillID, msg.Chat.ID)
						return c.Reply("⚠️ 该功能未在本群启用。")
					}
				} else {
					err := database.Pool.QueryRow(context.Background(),
						`SELECT config FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3 AND enabled=true`,
						botID, msg.Chat.ID, skillID).Scan(&cfgBytes)
					// Existing buyers must be able to retrieve their own orders in private.
					if err != nil && !(msg.Chat.Type == telebot.ChatPrivate && skillID == "commerce" && (cmdName == "orders" || cmdName == "redeem")) {
						return c.Reply("⚠️ 该技能未在此会话启用。")
					}
				}

				// 2. 权限：优先取 command_settings 的覆盖值（后台可将命令改为"所有人"或"仅管理员"）
				effectiveAdminOnly := adminOnly
				var dbAdminOnly, dbVisible bool
				err := database.Pool.QueryRow(context.Background(),
					`SELECT admin_only, visible FROM command_settings
					 WHERE bot_id=$1 AND chat_id=$2 AND command_name=$3`,
					botID, msg.Chat.ID, cmdName).Scan(&dbAdminOnly, &dbVisible)
				if err == nil {
					if !dbVisible {
						return nil // 命令已被隐藏禁用
					}
					effectiveAdminOnly = dbAdminOnly
				}
				if effectiveAdminOnly && msg.Sender != nil {
					if !skills.IsAdmin(c.Bot(), msg.Chat, msg.Sender) {
						return c.Reply("⚠️ 只有管理员可以执行此操作。")
					}
				}

				// 3. 加载技能配置
				var cfg map[string]interface{}
				if cfgBytes != nil {
					json.Unmarshal(cfgBytes, &cfg)
				}
				c.Set("skill_ctx", skills.SkillContext{
					BotID:  botID,
					ChatID: msg.Chat.ID,
					Config: cfg,
					DB:     database.Pool,
					Redis:  database.Redis,
					Bot:    i.Bot,
				})
			}
			return i.safeCall(cmdName, func() error { return handler(c) })
		})
	}
	log.Printf("📋 Bot %s 已注册 %d 个技能命令", i.ID, len(cmdRegistry.All()))
}

// safeCall 安全调用命令 handler，防止 panic 传播到 telebot polling 循环
func (i *Instance) safeCall(cmdName string, fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("💥 命令 /%s panic: %v", cmdName, r)
			err = fmt.Errorf("命令执行异常")
		}
	}()
	return fn()
}

// ============ 消息处理管线 ============

func (i *Instance) processMessage(msg *telebot.Message) {
	if msg.Chat == nil {
		return
	}
	log.Printf("📨 收到消息 chat_id=%d type=%s", msg.Chat.ID, msg.Chat.Type)
	if msg.Chat.Type == telebot.ChatPrivate && i.platformAllowsSkill("two-way-inbox") {
		handled, err := twoway.ProcessPrivateMessage(context.Background(), database.Pool, i.ID, i.Bot, msg)
		if err != nil {
			log.Printf("⚠️ 双向私聊消息入队失败 bot_id=%s chat_id=%d: %v", i.ID, msg.Chat.ID, err)
		}
		if handled {
			return
		}
	}
	// 仅处理群组和超级群组
	if msg.Chat.Type != "group" && msg.Chat.Type != "supergroup" {
		return
	}
	// 处理群组升级迁移：group → supergroup 时 chat_id 会变化
	if msg.MigrateTo != 0 {
		log.Printf("📋 群组迁移: %d → %d", msg.Chat.ID, msg.MigrateTo)
		i.migrateChatID(msg.Chat.ID, msg.MigrateTo)
		return
	}
	i.ensureChatRegistered(msg)
	if i.executeStudioCommand(msg) {
		i.logMessage(msg, "executed", msg.Text, "studio")
		return
	}
	skData := i.sortedEnabledSkills(msg.Chat.ID)
	ctx := i.buildSkillContext(msg, msg.Chat.ID)
	log.Printf("📨 chat_id=%d 启用技能数=%d", msg.Chat.ID, len(skData))
	for _, si := range skData {
		skill, ok := i.Registry.Get(si.SkillID)
		if !ok {
			continue
		}
		ctx.Config = si.Config
		i.safeHandle("消息", si.SkillID, func() error {
			return skill.HandleMessage(ctx, msg)
		})
	}

	// 执行规则引擎评估
	i.evaluateRules(msg)
	i.logMessage(msg, "passed", msg.Text, "system")

	// R7 事件订阅：群消息推送（仅推送给显式订阅 message 事件的订阅方）
	events.Dispatch(database.Pool, i.ID, events.EventMessage, map[string]interface{}{
		"chat_id":    msg.Chat.ID,
		"chat_title": msg.Chat.Title,
		"message_id": msg.ID,
		"text":       msg.Text,
		"user":       eventUser(msg.Sender),
	})
}

func (i *Instance) evaluateRules(msg *telebot.Message) {
	if msg.Chat == nil {
		return
	}

	rules, err := ruleengine.LoadRules(context.Background(), database.Pool, i.ID, msg.Chat.ID)
	if err != nil {
		log.Printf("⚠️ 加载规则失败: %v", err)
		return
	}

	engine := ruleengine.NewEngine(database.Pool, database.Redis, i.Bot)
	for _, rule := range rules {
		matched, err := engine.EvaluateMessage(context.Background(), rule, msg)
		if err != nil {
			log.Printf("⚠️ 规则 %s 评估失败: %v", rule.ID, err)
			continue
		}
		if !matched {
			continue
		}

		results := engine.ExecuteActions(context.Background(), rule, msg)
		actionTaken := "matched"
		for _, r := range results {
			actionTaken += "; " + r
		}

		// 记录规则执行日志
		username := ""
		userID := int64(0)
		if msg.Sender != nil {
			userID = msg.Sender.ID
			if msg.Sender.Username != "" {
				username = "@" + msg.Sender.Username
			} else {
				username = msg.Sender.FirstName
			}
		}
		ruleengine.LogRuleExecution(context.Background(), database.Pool,
			rule.ID, i.ID, msg.Chat.ID, userID, username,
			ruleengine.TriggerMessage, true, actionTaken, msg.Text)

		// R7 事件订阅：规则命中推送
		events.Dispatch(database.Pool, i.ID, events.EventRuleMatched, map[string]interface{}{
			"rule_id":      rule.ID,
			"rule_name":    rule.Name,
			"trigger_type": ruleengine.TriggerMessage,
			"chat_id":      msg.Chat.ID,
			"action_taken": actionTaken,
			"user":         eventUser(msg.Sender),
			"text":         msg.Text,
		})
	}
}

func (i *Instance) processUserJoin(msg *telebot.Message) {
	if msg.Chat == nil {
		return
	}
	i.ensureChatRegistered(msg)
	skData := i.sortedEnabledSkills(msg.Chat.ID)
	ctx := i.buildSkillContext(msg, msg.Chat.ID)
	for _, si := range skData {
		skill, ok := i.Registry.Get(si.SkillID)
		if !ok {
			continue
		}
		ctx.Config = si.Config
		i.safeHandle("入群", si.SkillID, func() error {
			return skill.HandleMemberJoin(ctx, msg)
		})
	}

	// 执行规则引擎「成员入群」触发型规则
	i.evaluateMemberRules(msg, ruleengine.TriggerMemberJoin)

	// R7 事件订阅：成员加入推送
	events.Dispatch(database.Pool, i.ID, events.EventMemberJoin, map[string]interface{}{
		"chat_id":    msg.Chat.ID,
		"chat_title": msg.Chat.Title,
		"user":       eventUser(msg.UserJoined),
	})
}

func (i *Instance) processUserLeave(msg *telebot.Message) {
	if msg.Chat == nil {
		return
	}
	i.ensureChatRegistered(msg)
	// 执行规则引擎「成员退群」触发型规则
	i.evaluateMemberRules(msg, ruleengine.TriggerMemberLeave)

	// R7 事件订阅：成员离开推送
	events.Dispatch(database.Pool, i.ID, events.EventMemberLeave, map[string]interface{}{
		"chat_id":    msg.Chat.ID,
		"chat_title": msg.Chat.Title,
		"user":       eventUser(msg.UserLeft),
	})
}

// evaluateMemberRules 执行「成员入群/退群」触发型自动化规则
func (i *Instance) evaluateMemberRules(msg *telebot.Message, triggerType string) {
	if msg.Chat == nil {
		return
	}
	// 入群/退群事件里被操作的成员在 UserJoined/UserLeft，确保规则条件能读到其信息
	if msg.Sender == nil {
		if triggerType == ruleengine.TriggerMemberJoin && msg.UserJoined != nil {
			msg.Sender = msg.UserJoined
		} else if triggerType == ruleengine.TriggerMemberLeave && msg.UserLeft != nil {
			msg.Sender = msg.UserLeft
		}
	}

	rules, err := ruleengine.LoadRules(context.Background(), database.Pool, i.ID, msg.Chat.ID)
	if err != nil {
		log.Printf("⚠️ 加载规则失败: %v", err)
		return
	}

	engine := ruleengine.NewEngine(database.Pool, database.Redis, i.Bot)
	for _, rule := range rules {
		var matched bool
		if triggerType == ruleengine.TriggerMemberJoin {
			matched, _ = engine.EvaluateMemberJoin(context.Background(), rule, msg)
		} else {
			matched, _ = engine.EvaluateMemberLeave(context.Background(), rule, msg)
		}
		if !matched {
			continue
		}

		results := engine.ExecuteActions(context.Background(), rule, msg)
		actionTaken := "matched"
		for _, r := range results {
			actionTaken += "; " + r
		}

		username := ""
		userID := int64(0)
		if msg.Sender != nil {
			userID = msg.Sender.ID
			if msg.Sender.Username != "" {
				username = "@" + msg.Sender.Username
			} else {
				username = msg.Sender.FirstName
			}
		}
		ruleengine.LogRuleExecution(context.Background(), database.Pool,
			rule.ID, i.ID, msg.Chat.ID, userID, username,
			triggerType, true, actionTaken, "")

		// R7 事件订阅：规则命中推送
		events.Dispatch(database.Pool, i.ID, events.EventRuleMatched, map[string]interface{}{
			"rule_id":      rule.ID,
			"rule_name":    rule.Name,
			"trigger_type": triggerType,
			"chat_id":      msg.Chat.ID,
			"action_taken": actionTaken,
			"user":         eventUser(msg.Sender),
		})
	}
}

// eventUser 组装事件推送里的用户信息（nil 安全）。
func eventUser(u *telebot.User) map[string]interface{} {
	if u == nil {
		return nil
	}
	return map[string]interface{}{
		"id":         u.ID,
		"username":   u.Username,
		"first_name": u.FirstName,
		"last_name":  u.LastName,
	}
}

func (i *Instance) processCallback(cb *telebot.Callback) {
	if cb.Message == nil || cb.Message.Chat == nil {
		return
	}
	if i.handleStudioCallback(cb) {
		_ = i.Bot.Respond(cb, &telebot.CallbackResponse{})
		return
	}

	// 处理按钮面板回调
	if strings.HasPrefix(cb.Data, "menu_cmd:") {
		cmdName := strings.TrimPrefix(cb.Data, "menu_cmd:")
		log.Printf("🔧 按钮回调: /%s chat_id=%d", cmdName, cb.Message.Chat.ID)
		i.handleMenuCallback(cb, cmdName)
		return
	}

	chatID := cb.Message.Chat.ID
	skData := i.sortedEnabledSkills(chatID)
	ctx := i.buildSkillContext(cb.Message, chatID)
	for _, si := range skData {
		skill, ok := i.Registry.Get(si.SkillID)
		if !ok {
			continue
		}
		ctx.Config = si.Config
		i.safeHandle("���调", si.SkillID, func() error {
			return skill.HandleCallback(ctx, cb)
		})
	}
}

// ============ 辅助方法 ============

func (i *Instance) sortedEnabledSkills(chatID int64) []SkillInstanceData {
	skData := i.loadEnabledSkills(chatID)
	sort.Slice(skData, func(a, b int) bool {
		sa, okA := i.Registry.Get(skData[a].SkillID)
		sb, okB := i.Registry.Get(skData[b].SkillID)
		if !okA || !okB {
			return false
		}
		return sa.Priority() < sb.Priority()
	})
	return skData
}

func (i *Instance) buildSkillContext(msg *telebot.Message, chatID int64) skills.SkillContext {
	return skills.SkillContext{
		BotID:  i.ID,
		ChatID: chatID,
		DB:     database.Pool,
		Redis:  database.Redis,
		Bot:    i.Bot,
		Logger: func(action, skillName, detail string) {
			i.logMessage(msg, action, detail, skillName)
		},
	}
}

func (i *Instance) safeHandle(eventType, skillID string, fn func() error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("⚠️ 技能 %s 处理%s panic: %v", skillID, eventType, r)
		}
	}()
	if err := fn(); err != nil {
		log.Printf("⚠️ 技能 %s 处理%s失败: %v", skillID, eventType, err)
	}
}

func (i *Instance) ensureChatRegistered(msg *telebot.Message) {
	title := msg.Chat.Title
	if title == "" {
		title = "Private Chat"
	}
	memberCount := skills.FetchChatMemberCount(i.Bot, msg.Chat.ID, string(msg.Chat.Type))
	database.Pool.Exec(context.Background(),
		`INSERT INTO chats (id, bot_id, title, type, member_count)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (bot_id, id) DO UPDATE SET title=$3, type=$4, member_count=CASE WHEN $5 > 0 THEN $5 ELSE chats.member_count END, updated_at=NOW()`,
		msg.Chat.ID, i.ID, title, string(msg.Chat.Type), memberCount)
}

// migrateChatID 处理群组从 group 升级为 supergroup 时的 chat_id 迁移
func (i *Instance) migrateChatID(oldID, newID int64) {
	// 更新 chats 表的主键
	_, err := database.Pool.Exec(context.Background(),
		`UPDATE chats SET id=$3, type='supergroup', updated_at=NOW() WHERE bot_id=$1 AND id=$2`,
		i.ID, oldID, newID)
	if err != nil {
		log.Printf("📋 迁移 chats 失败，保留原群组记录: %v", err)
		return
	}
	// Skill instances and message logs follow the composite foreign keys.
	log.Printf("📋 群组迁移完成: %d → %d", oldID, newID)
}

// ensureChatRegisteredFromChatMember 基于 ChatMember 事件注册群组
func (i *Instance) ensureChatRegisteredFromChatMember(chat *telebot.Chat) {
	title := chat.Title
	if title == "" {
		title = "Telegram Chat"
	}
	memberCount := skills.FetchChatMemberCount(i.Bot, chat.ID, string(chat.Type))
	database.Pool.Exec(context.Background(),
		`INSERT INTO chats (id, bot_id, title, type, member_count)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (bot_id, id) DO UPDATE SET title=$3, type=$4, member_count=CASE WHEN $5 > 0 THEN $5 ELSE chats.member_count END, updated_at=NOW()`,
		chat.ID, i.ID, title, string(chat.Type), memberCount)
}

// processMyChatMember 处理 my_chat_member 事件
func (i *Instance) processMyChatMember(c telebot.Context) {
	cm := c.ChatMember()
	if cm == nil || cm.Chat == nil {
		return
	}

	chat := cm.Chat
	// 仅处理群组和超级群组
	if chat.Type != "group" && chat.Type != "supergroup" {
		return
	}

	newStatus := cm.NewChatMember
	if newStatus == nil {
		return
	}

	switch newStatus.Role {
	case telebot.Member, telebot.Administrator, telebot.Creator:
		// Bot 被加入群组或权限变更
		i.ensureChatRegisteredFromChatMember(chat)
		log.Printf("📋 Bot %s 加入群组 %d (%s)", i.ID, chat.ID, chat.Title)
	case telebot.Left, telebot.Kicked:
		// Bot 被移出群组，可选标记为不活跃（保留记录以便追溯）
		log.Printf("📋 Bot %s 离开群组 %d (%s)", i.ID, chat.ID, chat.Title)
	}
}

type SkillInstanceData struct {
	ID      string                 `json:"id"`
	SkillID string                 `json:"skill_id"`
	Config  map[string]interface{} `json:"config"`
	Enabled bool                   `json:"enabled"`
}

func (i *Instance) loadEnabledSkills(chatID int64) []SkillInstanceData {
	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, skill_id, config, enabled FROM skill_instances
		 WHERE bot_id=$1 AND chat_id=$2 AND enabled=true`, i.ID, chatID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var result []SkillInstanceData
	for rows.Next() {
		var si SkillInstanceData
		var cfg []byte
		if err := rows.Scan(&si.ID, &si.SkillID, &cfg, &si.Enabled); err != nil {
			continue
		}
		if cfg != nil {
			_ = json.Unmarshal(cfg, &si.Config)
		}
		if !i.platformAllowsSkill(si.SkillID) {
			continue
		}
		result = append(result, si)
	}
	return result
}

func (i *Instance) platformAllowsSkill(skillID string) bool {
	skill, ok := i.Registry.Get(skillID)
	if !ok || !database.GetBoolSetting(context.Background(), "skill_enabled."+skillID, true) {
		return false
	}
	// 有效等级（含到期惰性降级）：会员过期后已启用的付费技能自动停用
	plan := planutil.EffectivePlanByBot(context.Background(), database.Pool, i.ID)
	minPlan := database.GetSetting(context.Background(), "skill_min_plan."+skillID, skill.Manifest().Tier)
	return planutil.Allows(plan, minPlan)
}

func (i *Instance) ScheduledSkillConfig(skillID string, chatID int64) (map[string]interface{}, bool) {
	if !i.platformAllowsSkill(skillID) {
		return nil, false
	}
	var config map[string]interface{}
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3 AND enabled`,
		i.ID, chatID, skillID).Scan(&config)
	return config, err == nil
}

func (i *Instance) logMessage(msg *telebot.Message, action, text, skillID string) {
	username := ""
	userID := int64(0)
	if msg.Sender != nil {
		userID = msg.Sender.ID
		if msg.Sender.Username != "" {
			username = "@" + msg.Sender.Username
		} else {
			username = msg.Sender.FirstName
		}
	}
	msgText := msg.Text
	if len(msgText) > 500 {
		msgText = msgText[:500] + "..."
	}
	database.Pool.Exec(context.Background(),
		`INSERT INTO message_logs (bot_id, chat_id, user_id, username, text, action, skill)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		i.ID, msg.Chat.ID, userID, username, msgText, action, skillID)
}

// ============ 按钮面板 ============

type panelButton struct {
	Command string `json:"command"`
	Label   string `json:"label"`
	Row     int    `json:"row"`
}

// showButtonPanel 发送群组快捷按钮面板
func (i *Instance) showButtonPanel(chatID int64) error {
	var buttonsJSON []byte
	var enabled bool
	err := database.Pool.QueryRow(context.Background(),
		`SELECT enabled, buttons FROM button_panels WHERE bot_id=$1 AND chat_id=$2`,
		i.ID, chatID).Scan(&enabled, &buttonsJSON)
	if err != nil || !enabled {
		_, _ = i.Bot.Send(&telebot.Chat{ID: chatID}, "按钮面板未启用。请在控制台配置后同步。")
		return nil
	}

	var buttons []panelButton
	if err := json.Unmarshal(buttonsJSON, &buttons); err != nil || len(buttons) == 0 {
		_, _ = i.Bot.Send(&telebot.Chat{ID: chatID}, "按钮面板没有配置任何按钮。")
		return nil
	}

	// 按 row 分组构建 InlineKeyboard
	rowMap := make(map[int][]telebot.InlineButton)
	var rowOrder []int
	for _, b := range buttons {
		btn := telebot.InlineButton{
			Text: b.Label,
			Data: "menu_cmd:" + b.Command,
		}
		if _, exists := rowMap[b.Row]; !exists {
			rowOrder = append(rowOrder, b.Row)
		}
		rowMap[b.Row] = append(rowMap[b.Row], btn)
	}
	sort.Ints(rowOrder)

	var rows [][]telebot.InlineButton
	for _, r := range rowOrder {
		rows = append(rows, rowMap[r])
	}

	_, err = i.Bot.Send(&telebot.Chat{ID: chatID}, "📋 快捷操作面板",
		&telebot.SendOptions{ReplyMarkup: &telebot.ReplyMarkup{InlineKeyboard: rows}})
	return err
}

// handleMenuCallback 处理按钮面板回调
func (i *Instance) handleMenuCallback(cb *telebot.Callback, cmdName string) {
	cmd, ok := i.Registry.CommandRegistry().Get(cmdName)
	if !ok {
		i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "命令不存在"})
		return
	}

	msg := cb.Message
	if msg == nil {
		i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "无法执行"})
		return
	}

	if !i.platformAllowsSkill(cmd.SkillID) {
		i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "该技能当前不可用"})
		return
	}
	var adminOnly, visible bool
	err := database.Pool.QueryRow(context.Background(),
		`SELECT admin_only, visible FROM command_settings WHERE bot_id=$1 AND chat_id=$2 AND command_name=$3`,
		i.ID, msg.Chat.ID, cmdName).Scan(&adminOnly, &visible)
	if err == nil && !visible {
		i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "命令已停用"})
		return
	}
	if cb.Sender == nil {
		return
	}
	if (err == nil && adminOnly) || (err != nil && cmd.AdminOnly) {
		if !skills.IsAdmin(i.Bot, msg.Chat, cb.Sender) {
			i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "只有管理员可以执行此操作"})
			return
		}
	}

	// 加载技能配置
	var cfg map[string]interface{}
	var cfgBytes []byte
	if err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3 AND enabled=true`,
		i.ID, msg.Chat.ID, cmd.SkillID).Scan(&cfgBytes); err != nil {
		i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "该技能未在本群启用"})
		return
	}
	if cfgBytes != nil {
		json.Unmarshal(cfgBytes, &cfg)
	}

	// 设置命令消息文本
	commandMessage := *msg
	commandMessage.Text = "/" + cmdName
	commandMessage.Sender = cb.Sender

	// 注入 skill_ctx（包含 Config）
	c := i.Bot.NewContext(telebot.Update{Message: &commandMessage})
	c.Set("skill_ctx", skills.SkillContext{
		BotID:  i.ID,
		ChatID: msg.Chat.ID,
		Config: cfg,
		DB:     database.Pool,
		Redis:  database.Redis,
		Bot:    i.Bot,
	})

	defer func() {
		if r := recover(); r != nil {
			log.Printf("💥 按钮回调 /%s panic: %v", cmdName, r)
		}
	}()
	_ = cmd.Handler(c)
	i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "✅ 已执行"})
}
