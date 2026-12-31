package botengine

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/events"
	"github.com/telegrambothub/backend/internal/planutil"
	"github.com/telegrambothub/backend/internal/ruleengine"
	"github.com/telegrambothub/backend/internal/skillmetrics"
	"github.com/telegrambothub/backend/internal/skills"
	"github.com/telegrambothub/backend/internal/taskqueue"
	"github.com/telegrambothub/backend/internal/twoway"
	telebot "gopkg.in/telebot.v3"
)

type Instance struct {
	ID       string
	TenantID string
	Bot      *telebot.Bot
	Registry *skills.SkillRegistry

	eventOnce  sync.Once
	eventSlots chan struct{}
}

type SkillEvent struct {
	BotID     string                 `json:"bot_id"`
	EventID   string                 `json:"event_id"`
	Trigger   string                 `json:"trigger"`
	ChatID    int64                  `json:"chat_id"`
	MessageID int                    `json:"message_id"`
	Actor     telebot.User           `json:"actor"`
	Values    map[string]interface{} `json:"values,omitempty"`
}

func (i *Instance) startEvent(fn func()) bool {
	i.admit()
	go func() {
		defer func() { <-i.eventSlots }()
		fn()
	}()
	return true
}

func (i *Instance) admit() {
	i.eventOnce.Do(func() { i.eventSlots = make(chan struct{}, 32) })
	i.eventSlots <- struct{}{}
}

func (i *Instance) studioRule(id string, chatID int64, actions []ruleengine.Action) ruleengine.Rule {
	botID := i.ID
	return ruleengine.Rule{
		ID: id, TenantID: i.TenantID, BotID: &botID, ChatID: &chatID, Enabled: true,
		Trigger: ruleengine.TriggerConfig{Type: ruleengine.TriggerMessage}, Actions: actions,
	}
}

func (i *Instance) Stop() { i.Bot.Stop() }

// A nil release means another dispatch already owns this update.
func claimUpdate(ctx context.Context, db *redis.Client, bot string, u telebot.Update) (func(), error) {
	var key string
	if cb := u.Callback; cb != nil && cb.ID != "" {
		key = "telegram:callback:" + bot + ":" + cb.ID
	} else if m := u.Message; m != nil && m.Chat != nil && m.ID != 0 {
		var joined int64
		if m.UserJoined != nil {
			joined = m.UserJoined.ID
		}
		key = fmt.Sprintf("telegram:message:%s:%d:%d:%d", bot, m.Chat.ID, m.ID, joined)
	} else {
		return func() {}, nil
	}
	if db == nil {
		return nil, fmt.Errorf("dedup store unavailable")
	}
	owner := uuid.NewString()
	if ok, err := db.SetNX(ctx, key, owner, 24*time.Hour).Result(); err != nil || !ok {
		return nil, err
	}
	return func() {
		if err := db.Eval(ctx, "if redis.call('GET', KEYS[1]) == ARGV[1] then redis.call('DEL', KEYS[1]) end return 0", []string{key}, owner).Err(); err != nil {
			log.Printf("cannot release failed update bot=%s update=%d", bot, u.ID)
		}
	}, nil
}

// Dispatch waits for synchronous telebot handlers before IPC or task acknowledgement.
func (i *Instance) Dispatch(update telebot.Update) error {
	i.admit()
	defer func() { <-i.eventSlots }()
	return i.dispatch(update)
}

func (i *Instance) dispatch(update telebot.Update) (err error) {
	var release func()
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("worker event panic")
		}
		if err != nil && release != nil {
			release()
		}
	}()
	pending, err := skills.PendingCaptcha(database.Redis, i.ID, update)
	if err != nil {
		return err
	}
	release, err = claimUpdate(context.Background(), database.Redis, i.ID, update)
	if err != nil || release == nil {
		return err
	}
	if pending {
		msg := update.Message
		if update.Callback != nil {
			msg = update.Callback.Message
		}
		if cfg, enabled := i.ScheduledSkillConfig("captcha", msg.Chat.ID); enabled {
			if cb := update.Callback; cb != nil {
				return i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "请先完成入群验证"})
			}
			ctx := i.buildSkillContext(msg, msg.Chat.ID)
			ctx.Config = cfg
			return i.safeHandle("message", "captcha", func() error { return (&skills.Captcha{}).HandleMessage(ctx, msg) })
		}
	}
	if cb := update.Callback; cb != nil && (skills.IsCaptchaCallback(cb.Data) || strings.HasPrefix(cb.Data, "rules_accept:")) {
		return i.processCallback(cb)
	}
	// telebot v3 routes poll updates but skips incoming messages containing a poll.
	if update.Message != nil && update.Message.Poll != nil {
		i.processMessage(update.Message)
		return nil
	}
	i.Bot.ProcessUpdate(update)
	return nil
}

func joinSnapshot(msg *telebot.Message) *telebot.Message {
	m := *msg
	if m.UserJoined != nil {
		m.UsersJoined = []telebot.User{*m.UserJoined}
		m.UserJoined = &m.UsersJoined[0]
	}
	return &m
}

func (i *Instance) RegisterHandlers() {
	// Long polling has no upstream retry after reception. Persist failed admissions.
	i.Bot.Poller = telebot.NewMiddlewarePoller(i.Bot.Poller, func(u *telebot.Update) bool {
		update := *u
		i.startEvent(func() {
			if err := i.dispatch(update); err != nil {
				body, e := json.Marshal(update)
				if e == nil {
					e = taskqueue.Enqueue(context.Background(), database.Pool, i.ID, "telegram_update", body)
				}
				if e != nil {
					log.Printf("cannot queue update bot=%s update=%d", i.ID, update.ID)
				}
			}
		})
		return false
	})
	for _, endpoint := range []string{telebot.OnText, telebot.OnPhoto, telebot.OnVideo, telebot.OnDocument, telebot.OnSticker, telebot.OnAnimation, telebot.OnVoice, telebot.OnAudio, telebot.OnVideoNote, telebot.OnContact, telebot.OnLocation, telebot.OnVenue, telebot.OnGame} {
		i.Bot.Handle(endpoint, func(c telebot.Context) error { i.processMessage(c.Message()); return nil })
	}
	i.Bot.Handle(telebot.OnUserJoined, func(c telebot.Context) error { i.processUserJoin(joinSnapshot(c.Message())); return nil })
	i.Bot.Handle(telebot.OnUserLeft, func(c telebot.Context) error { i.processUserLeave(c.Message()); return nil })
	i.Bot.Handle(telebot.OnCallback, func(c telebot.Context) error { i.processCallback(c.Callback()); return nil })
	i.Bot.Handle(telebot.OnMigration, func(c telebot.Context) error {
		i.migrateChatID(c.Message().MigrateFrom, c.Message().MigrateTo)
		return nil
	})
	i.Bot.Handle(telebot.OnMyChatMember, func(c telebot.Context) error { i.processMyChatMember(c); return nil })
	// telebot resolves registered commands before OnText. Apply the same checks here.
	i.Bot.Use(i.moderateCommand)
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
		if i.showStudioMenu(msg) {
			return nil
		}
		return i.showButtonPanel(msg.Chat.ID)
	})
}

func (i *Instance) registerSkillCommands() {
	for _, cmd := range i.Registry.CommandRegistry().All() {
		i.Bot.Handle("/"+cmd.Name, func(c telebot.Context) error {
			msg := c.Message()
			if msg == nil || msg.Chat == nil {
				return nil
			}
			if i.executeStudioCommand(msg) {
				skills.LogMessage(i.ID, msg.Chat.ID, "executed", "studio")
				return nil
			}
			return i.executeNativeCommand(c, cmd)
		})
	}
}

// Direct commands and both keyboard types use the same live skill and command settings.
func (i *Instance) executeNativeCommand(c telebot.Context, cmd skills.CommandDef) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil || msg.Sender == nil {
		return fmt.Errorf("该技能当前不可用")
	}
	if !i.PlatformAllowsSkill(cmd.SkillID) {
		return c.Reply("⚠️ 该技能当前不可用。")
	}
	var revision string
	var cfg map[string]interface{}
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config,xmin::text FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3 AND enabled`,
		i.ID, msg.Chat.ID, cmd.SkillID).Scan(&cfg, &revision)
	if err != nil {
		buyer := msg.Chat.Type == telebot.ChatPrivate && cmd.SkillID == "commerce" && (cmd.Name == "orders" || cmd.Name == "redeem")
		if err != pgx.ErrNoRows || !buyer {
			return c.Reply("⚠️ 该功能未在此会话启用。")
		}
	}
	adminOnly, visible := cmd.AdminOnly, true
	err = database.Pool.QueryRow(context.Background(),
		`SELECT admin_only,visible FROM command_settings WHERE bot_id=$1 AND chat_id=$2 AND command_name=$3`,
		i.ID, msg.Chat.ID, cmd.Name).Scan(&adminOnly, &visible)
	if err != nil && err != pgx.ErrNoRows {
		return c.Reply("⚠️ 无法确认命令权限，请稍后重试。")
	}
	if !visible {
		return c.Reply("⚠️ 命令已停用。")
	}
	if (cmd.AdminOnly || adminOnly) && !skills.IsAdmin(i.Bot, msg.Chat, msg.Sender) {
		return c.Reply("⚠️ 只有管理员可以执行此操作。")
	}
	sctx := i.buildSkillContext(msg, msg.Chat.ID)
	skills.NormalizeConfig(cmd.SkillID, cfg)
	sctx.Config = cfg
	sctx.ConfigRevision = revision
	c.Set("skill_ctx", sctx)
	return i.safeHandle("command", cmd.SkillID, func() error { return cmd.Handler(c) })
}

// ============ 消息处理管线 ============

func (i *Instance) processMessage(msg *telebot.Message) {
	if msg == nil || msg.Chat == nil {
		return
	}
	log.Printf("📨 收到消息 chat_id=%d type=%s", msg.Chat.ID, msg.Chat.Type)
	if msg.Chat.Type == telebot.ChatPrivate && i.PlatformAllowsSkill("two-way-inbox") {
		var handled bool
		err := i.safeHandle("private", "two-way-inbox", func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			var err error
			handled, err = twoway.ProcessPrivateMessage(ctx, database.Pool, i.ID, i.Bot, msg)
			return err
		})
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
	i.ensureChatRegistered(msg)
	skData := i.sortedEnabledSkills(msg.Chat.ID)
	ctx := i.buildSkillContext(msg, msg.Chat.ID)
	if i.blocked(msg, ctx, skData) {
		return
	}
	if i.executeStudioCommand(msg) {
		skills.LogMessage(i.ID, msg.Chat.ID, "executed", "studio")
		return
	}
	for _, si := range skData {
		if si.SkillID == "captcha" || moderationSkill(si.SkillID) {
			continue
		}
		skill, _ := i.Registry.Get(si.SkillID)
		ctx.Config = si.Config
		i.safeHandle("message", si.SkillID, func() error { return skill.HandleMessage(ctx, msg) })
	}
	// 执行规则引擎评估
	i.evaluateRules(msg, ruleengine.TriggerMessage)
	skills.LogMessage(i.ID, msg.Chat.ID, "passed", "system")

	// R7 事件订阅：群消息推送（仅推送给显式订阅 message 事件的订阅方）
	events.Dispatch(database.Pool, i.ID, events.EventMessage, map[string]interface{}{
		"chat_id":    msg.Chat.ID,
		"chat_title": msg.Chat.Title,
		"message_id": msg.ID,
		"text":       msg.Text,
		"user":       eventUser(msg.Sender),
	})
}

func (i *Instance) evaluateRules(msg *telebot.Message, trigger string) {
	if err := i.evaluateRulesForEvent(context.Background(), msg, trigger, ""); err != nil {
		log.Printf("⚠️ 规则加载失败: %v", err)
	}
}

func (i *Instance) evaluateRulesForEvent(ctx context.Context, msg *telebot.Message, trigger, sourceEventID string, eventValues ...map[string]interface{}) error {
	if msg.Chat == nil {
		return nil
	}
	rules, err := ruleengine.LoadRules(ctx, database.Pool, i.ID, msg.Chat.ID)
	if err != nil {
		log.Printf("⚠️ 加载规则失败: %v", err)
		return err
	}
	engine := skills.NewRuleEngine(database.Pool, database.Redis, i.Bot)
	for _, rule := range rules {
		if rule.TenantID != i.TenantID {
			continue
		}
		matched, err := engine.EvaluateEvent(rule, trigger, msg)
		if err != nil {
			log.Printf("⚠️ 规则 %s 评估失败: %v", rule.ID, err)
			continue
		}
		if !matched {
			continue
		}
		rule.BotID = &i.ID
		rule.SourceEventID = sourceEventID
		results := engine.ExecuteActions(ctx, rule, msg, eventValues...)
		if len(results) == 1 && results[0] == "already processed" {
			continue
		}
		actionTaken := "matched; " + strings.Join(results, "; ")
		var userID int64
		username := ""
		if msg.Sender != nil {
			userID = msg.Sender.ID
			username = msg.Sender.FirstName
			if msg.Sender.Username != "" {
				username = "@" + msg.Sender.Username
			}
		}
		payload := map[string]any{"rule_id": rule.ID, "rule_name": rule.Name, "trigger_type": trigger, "chat_id": msg.Chat.ID, "action_taken": actionTaken, "user": eventUser(msg.Sender)}
		if trigger == ruleengine.TriggerMessage {
			payload["text"] = msg.Text
		}
		ruleengine.LogRuleExecution(ctx, database.Pool, rule.ID, i.ID, msg.Chat.ID, userID, username, trigger, true, actionTaken, "")
		events.Dispatch(database.Pool, i.ID, events.EventRuleMatched, payload)
		for _, result := range results {
			if strings.HasPrefix(result, "❌") {
				return fmt.Errorf("skill event automation failed")
			}
		}
	}
	return nil
}

func (i *Instance) ProcessSkillEvent(ctx context.Context, event SkillEvent) error {
	if event.BotID != i.ID || event.EventID == "" || event.ChatID == 0 || event.Actor.ID <= 0 || ruleengine.SkillFor(event.Trigger, ruleengine.SkillEvents) == "" {
		return fmt.Errorf("invalid skill event")
	}
	chat, err := i.registeredChat(ctx, event.ChatID)
	if err != nil {
		return err
	}
	user := &event.Actor
	switch event.Trigger {
	case "skill.captcha.passed":
		skillCtx := i.buildSkillContext(&telebot.Message{ID: event.MessageID, Chat: chat, Sender: user}, event.ChatID)
		if err := skills.ContinueOnboardingAfterVerification(skillCtx, chat, user); err != nil {
			return err
		}
	case "skill.rules.accepted":
		skillCtx := i.buildSkillContext(&telebot.Message{ID: event.MessageID, Chat: chat, Sender: user}, event.ChatID)
		if err := skills.SendOnboardingWelcome(skillCtx, chat, user); err != nil {
			return err
		}
	}
	return i.evaluateRulesForEvent(ctx, &telebot.Message{ID: event.MessageID, Chat: chat, Sender: &event.Actor}, event.Trigger, event.EventID, event.Values)
}

func (i *Instance) registeredChat(ctx context.Context, chatID int64) (*telebot.Chat, error) {
	chat := &telebot.Chat{ID: chatID}
	err := database.Pool.QueryRow(ctx, `SELECT c.title,c.type FROM bots b JOIN chats c ON c.bot_id=b.id WHERE b.id=$1 AND b.tenant_id=$2 AND c.id=$3`, i.ID, i.TenantID, chatID).Scan(&chat.Title, &chat.Type)
	if err != nil {
		return nil, fmt.Errorf("skill event scope is unavailable: %w", err)
	}
	return chat, nil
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
		i.safeHandle("join", si.SkillID, func() error {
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
	ctx := i.buildSkillContext(msg, msg.Chat.ID)
	for _, si := range i.sortedEnabledSkills(msg.Chat.ID) {
		if skill, ok := i.Registry.Get(si.SkillID); ok {
			ctx.Config = si.Config
			i.safeHandle("leave", si.SkillID, func() error { return skill.HandleMemberLeave(ctx, msg) })
		}
	}
	// 执行规则引擎「成员退群」触发型规则
	i.evaluateMemberRules(msg, ruleengine.TriggerMemberLeave)

	// R7 事件订阅：成员离开推送
	events.Dispatch(database.Pool, i.ID, events.EventMemberLeave, map[string]interface{}{
		"chat_id":    msg.Chat.ID,
		"chat_title": msg.Chat.Title,
		"user":       eventUser(msg.UserLeft),
	})
}

func (i *Instance) evaluateMemberRules(msg *telebot.Message, triggerType string) {
	event := *msg
	if event.Sender == nil {
		if triggerType == ruleengine.TriggerMemberJoin {
			event.Sender = msg.UserJoined
		} else {
			event.Sender = msg.UserLeft
		}
	}
	i.evaluateRules(&event, triggerType)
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

func (i *Instance) processCallback(cb *telebot.Callback) error {
	if cb == nil || cb.Message == nil || cb.Message.Chat == nil || cb.Sender == nil {
		return nil
	}

	if i.handleStudioCallback(cb) {
		return nil
	}

	// 处理按钮面板回调
	if strings.HasPrefix(cb.Data, "menu_cmd:") {
		cmdName := strings.TrimPrefix(cb.Data, "menu_cmd:")
		log.Printf("🔧 按钮回调: /%s chat_id=%d", cmdName, cb.Message.Chat.ID)
		i.handleMenuCallback(cb, cmdName)
		return nil
	}

	owner := ""
	switch {
	case skills.IsCaptchaCallback(cb.Data):
		owner = "captcha"
	case cb.Data == "lottery_join":
		owner = "lottery"
	case strings.HasPrefix(cb.Data, "rules_accept:"):
		owner = "rules"
	}
	skill, ok := i.Registry.Get(owner)
	if !ok {
		_ = i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "按钮已失效"})
		return nil
	}
	ctx := i.buildSkillContext(cb.Message, cb.Message.Chat.ID)
	ctx.Config, ok = i.ScheduledSkillConfig(owner, ctx.ChatID)
	if !ok {
		_ = i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "该技能已暂停"})
		return nil
	}
	if owner == "rules" {
		_ = i.Bot.Respond(cb, &telebot.CallbackResponse{})
	}
	return i.safeHandle("callback", owner, func() error { return skill.HandleCallback(ctx, cb) })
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
		BotID:      i.ID,
		ChatID:     chatID,
		DB:         database.Pool,
		Redis:      database.Redis,
		Bot:        i.Bot,
		LiveConfig: i.ScheduledSkillConfig,
		Emit: func(trigger string, actor *telebot.User) {
			if err := i.enqueueSkillEvent(msg, chatID, trigger, actor); err != nil {
				log.Printf("skill event enqueue failed bot=%s trigger=%s: %v", i.ID, trigger, err)
			}
		},
		EmitRequired: func(trigger string, actor *telebot.User) error {
			return i.enqueueSkillEvent(msg, chatID, trigger, actor)
		},
		Logger: func(action, skillName, detail string) {
			skills.LogMessage(i.ID, msg.Chat.ID, action, skillName)
		},
	}
}

func (i *Instance) enqueueSkillEvent(msg *telebot.Message, chatID int64, trigger string, actor *telebot.User) error {
	if msg == nil || msg.Chat == nil || msg.Chat.ID != chatID || msg.ID == 0 || actor == nil || actor.ID <= 0 || ruleengine.SkillFor(trigger, ruleengine.SkillEvents) == "" {
		return fmt.Errorf("invalid skill event")
	}
	eventID := fmt.Sprintf("%s:%s:%d:%d:%d", i.ID, trigger, chatID, msg.ID, actor.ID)
	payload, err := json.Marshal(SkillEvent{BotID: i.ID, EventID: eventID, Trigger: trigger, ChatID: chatID, MessageID: msg.ID, Actor: *actor})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return taskqueue.EnqueueOnce(ctx, database.Pool, i.ID, "skill_event", eventID, payload)
}

func moderationSkill(id string) bool {
	return id == "type-locks" || id == "anti-flood" || id == "anti-spam" || id == "content-filter"
}

func (i *Instance) moderateCommand(next telebot.HandlerFunc) telebot.HandlerFunc {
	return func(c telebot.Context) error {
		msg := c.Message()
		if msg != nil && msg.Chat != nil && (msg.Chat.Type == telebot.ChatGroup || msg.Chat.Type == telebot.ChatSuperGroup) {
			if i.blocked(msg, i.buildSkillContext(msg, msg.Chat.ID), i.sortedEnabledSkills(msg.Chat.ID)) {
				return nil
			}
		}
		return next(c)
	}
}

func (i *Instance) blocked(msg *telebot.Message, ctx skills.SkillContext, enabled []SkillInstanceData) bool {
	handle := func(si SkillInstanceData) error {
		skill, _ := i.Registry.Get(si.SkillID)
		ctx.Config = si.Config
		return i.safeHandle("message", si.SkillID, func() error { return skill.HandleMessage(ctx, msg) })
	}
	for _, si := range enabled {
		if moderationSkill(si.SkillID) && handle(si) != nil {
			for _, alert := range enabled {
				if alert.SkillID == "alert" {
					handle(alert)
				}
			}
			return true
		}
	}
	return false
}

func (i *Instance) safeHandle(eventType, skillID string, fn func() error) (err error) {
	start := time.Now()
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("skill panic")
		}
		failed := err != nil && err != skills.ErrBlocked
		skillmetrics.Observe(skillID, eventType, time.Since(start), failed)
		if failed {
			log.Printf("skill=%s event=%s failed type=%T", skillID, eventType, err)
		}
	}()
	return fn()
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
	ctx := context.Background()
	plan := planutil.EffectivePlanByBot(ctx, database.Pool, i.ID)
	rows, err := database.Pool.Query(ctx, `SELECT s.id,s.skill_id,s.config,s.enabled,coalesce(e.value,'true'),coalesce(p.value,'') FROM skill_instances s
        LEFT JOIN system_settings e ON e.key='skill_enabled.'||s.skill_id
        LEFT JOIN system_settings p ON p.key='skill_min_plan.'||s.skill_id
        WHERE s.bot_id=$1 AND s.chat_id=$2 AND s.enabled`, i.ID, chatID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var result []SkillInstanceData
	for rows.Next() {
		var si SkillInstanceData
		var cfg []byte
		var active, minPlan string
		if err := rows.Scan(&si.ID, &si.SkillID, &cfg, &si.Enabled, &active, &minPlan); err != nil {
			continue
		}
		if cfg != nil {
			_ = json.Unmarshal(cfg, &si.Config)
		}
		skills.NormalizeConfig(si.SkillID, si.Config)
		skill, ok := i.Registry.Get(si.SkillID)
		if !ok {
			continue
		}
		if minPlan == "" {
			minPlan = skill.Manifest().Tier
		}
		if !database.ParseBoolSetting(active, true) || !planutil.Allows(plan, minPlan) {
			continue
		}
		result = append(result, si)
	}
	return result
}

func (i *Instance) PlatformAllowsSkill(skillID string) bool {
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
	if !i.PlatformAllowsSkill(skillID) {
		return nil, false
	}
	var config map[string]interface{}
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3 AND enabled`,
		i.ID, chatID, skillID).Scan(&config)
	skills.NormalizeConfig(skillID, config)
	return config, err == nil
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

func (i *Instance) handleMenuCallback(cb *telebot.Callback, cmdName string) {
	if !i.runButtonCommand(cb, cmdName, "", false) {
		i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "命令不可用"})
		return
	}
	i.Bot.Respond(cb, &telebot.CallbackResponse{})
}

func (i *Instance) runButtonCommand(cb *telebot.Callback, name, args string, studio bool) bool {
	if cb == nil || cb.Message == nil || cb.Message.Chat == nil || cb.Sender == nil {
		return false
	}
	name = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "/"))
	msg := *cb.Message
	msg.Sender = cb.Sender
	msg.Text = strings.TrimSpace("/" + name + " " + args)
	msg.Payload = args
	cfg, loaded := i.loadStudioConfig(msg.Chat.ID)
	if studio && !loaded {
		return false
	}
	if loaded {
		for _, entry := range cfg.Commands {
			if strings.ToLower(strings.TrimPrefix(entry.Name, "/")) != name {
				continue
			}
			if !entry.Enabled || !studioCommandAllowed(i.Bot, &msg, entry.Scope) {
				return false
			}
			if !entry.MenuOnly {
				return studio && i.executeStudioCommand(&msg)
			}
			if !studioRateLimitAllowed(i.ID, &msg, entry) {
				return false
			}
			break
		}
	}
	cmd, ok := i.Registry.CommandRegistry().Get(name)
	if !ok {
		return false
	}
	c := i.Bot.NewContext(telebot.Update{Message: &msg})
	c.Set("telegram_callback_id", cb.ID)
	return i.executeNativeCommand(c, *cmd) == nil
}
