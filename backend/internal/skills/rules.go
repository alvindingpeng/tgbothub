package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

// Rules 群规系统技能
// 参考 Rose Rules：/rules 查看群规、入群强制阅读确认、群规支持富文本+按钮
type Rules struct{}

func (s *Rules) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "rules",
		Name:        "群规系统",
		Description: "/rules 查看群规 · 入群强制阅读确认 · 群规支持富文本+按钮 · 违规可关联警告系统",
		Category:    "content",
		Icon:        "file-text",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "rules_text", Label: "群规内容", Type: "richtext", Default: "📋 **群规**\n\n1. 请保持友善交流\n2. 禁止发布广告和垃圾信息\n3. 尊重他人隐私\n4. 遵守社区准则\n\n违反群规将被警告或移除。", Placeholder: "群规内容，支持 Markdown/富文本", Hint: "支持富文本（字体/字号/配图），保存为 HTML 后以图片形式发送；纯文本则按原样发送"},
			{Key: "force_accept", Label: "入群强制确认", Type: "toggle", Default: false, Hint: "新成员入群后需点击确认按钮，否则超时踢出"},
			{Key: "accept_timeout", Label: "确认超时(分钟)", Type: "number", Default: 5, Min: intPtr(1), Max: intPtr(60), Hint: "入群后多久未确认视为违规"},
			{Key: "accept_button_text", Label: "确认按钮文字", Type: "text", Default: "我已阅读并同意群规 ✅", Placeholder: "入群确认按钮上显示的文字"},
			{Key: "show_on_join", Label: "入群显示群规", Type: "toggle", Default: true, Hint: "新成员入群时自动发送群规"},
			{Key: "clean_after", Label: "自动删除(秒)", Type: "number", Default: 0, Min: intPtr(0), Max: intPtr(300), Hint: "入群欢迎消息多少秒后自动删除，0 表示不删除"},
			{Key: "link_warn_system", Label: "关联警告系统", Type: "toggle", Default: false, Hint: "确认超时自动通过警告系统记录一次违规"},
		},
	}
}

func (s *Rules) Priority() int { return 5 } // 低优先级，不影响其他技能

func (s *Rules) Commands() []SkillCommand {
	return []SkillCommand{
		{
			Name:        "rules",
			Description: "查看群规",
			AdminOnly:   false,
			Handler:     s.handleRules,

			Usage:    "/rules",
			Examples: []string{"/rules"}},
		{
			Name:        "rules_set",
			Description: "设置群规内容（支持 Markdown）",
			AdminOnly:   true,
			Handler:     s.handleSet,

			Usage:    "/rules_set <群规内容>",
			Examples: []string{"/rules_set 1. 禁止广告 2. 友善交流"}},
		{
			Name:        "rules_force",
			Description: "开关入群强制确认: /rules_force on/off",
			AdminOnly:   true,
			Handler:     s.handleForce,

			Usage:    "/rules_force <on|off>",
			Examples: []string{"/rules_force on"}},
		{
			Name:        "rules_timeout",
			Description: "设置确认超时时间(分钟): /rules_timeout <n>",
			AdminOnly:   true,
			Handler:     s.handleTimeout,

			Usage:    "/rules_timeout <分钟(1-60)>",
			Examples: []string{"/rules_timeout 10"}},
	}
}

func (s *Rules) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	// Rules 技能不在普通消息中触发
	return nil
}

func (s *Rules) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	// 处理入群确认按钮回调
	if !strings.HasPrefix(cb.Data, "rules_accept:") {
		return nil
	}

	if ctx.Bot == nil || ctx.Redis == nil || cb.Sender == nil || cb.Message == nil || cb.Message.Chat == nil {
		return nil
	}

	// 解析回调数据: rules_accept:chatID:userID:joinToken
	parts := strings.Split(cb.Data, ":")
	if len(parts) != 4 {
		return nil
	}
	chatID, err1 := strconv.ParseInt(parts[1], 10, 64)
	expectedUserID, err2 := strconv.ParseInt(parts[2], 10, 64)
	if err1 != nil || err2 != nil {
		return nil
	}

	// 校验点击者就是被要求确认的用户（防止他人代点）
	if cb.Sender.ID != expectedUserID || cb.Message.Chat.ID != chatID {
		return nil
	}

	// 标记已确认：清除待确认状态（让超时踢人定时器失效）
	key := rulesPendingKey(ctx.BotID, chatID, expectedUserID)
	if removed, err := ctx.Redis.Eval(context.Background(), claimRulesPending, []string{key}, parts[3]).Int(); err != nil || removed != 1 {
		return err
	}

	// 删除确认消息并提示已确认
	_ = ctx.Bot.Delete(cb.Message)
	displayName := GetUserDisplayName(cb.Sender)
	_, _ = ctx.Bot.Send(cb.Message.Chat, fmt.Sprintf("✅ %s 已确认阅读群规", displayName))

	ctx.Logger("accepted", "rules", fmt.Sprintf("用户 %s 确认了群规", displayName))
	return nil
}

func rulesPendingKey(botID string, chatID, userID int64) string {
	return fmt.Sprintf("rules:accept:%s:%d:%d", botID, chatID, userID)
}

const claimRulesPending = `if redis.call('GET', KEYS[1]) == ARGV[1] then return redis.call('DEL', KEYS[1]) end return 0`

func (s *Rules) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	if msg.Chat == nil || msg.UserJoined == nil || ctx.Bot == nil {
		return nil
	}

	// 检查是否开启入群显示群规
	showOnJoin, _ := ctx.Config["show_on_join"].(bool)
	if !showOnJoin {
		return nil
	}

	// 获取群规内容
	rulesText := s.getRulesText(ctx)
	displayName := GetUserDisplayName(msg.UserJoined)

	forceAccept, _ := ctx.Config["force_accept"].(bool)
	forceAccept = forceAccept && ctx.Redis != nil
	token := strconv.FormatInt(time.Now().UnixNano(), 36)
	callbackData := fmt.Sprintf("rules_accept:%d:%d:%s", msg.Chat.ID, msg.UserJoined.ID, token)
	acceptButtonText := "我已阅读并同意群规 ✅"
	if bt, ok := ctx.Config["accept_button_text"].(string); ok && bt != "" {
		acceptButtonText = bt
	}

	var sentMsg *telebot.Message
	var err error

	if IsRichHTML(rulesText) {
		// 富文本群规：渲染为图片发送
		if _, e := ctx.Bot.Send(msg.Chat, fmt.Sprintf("👋 欢迎 %s 加入本群！", displayName)); e != nil {
			ctx.Logger("error", "rules", fmt.Sprintf("发送欢迎语失败: %v", e))
		}
		sentMsg, err = SendRichContent(ctx, msg.Chat, rulesText, nil)
		if err != nil {
			ctx.Logger("error", "rules", fmt.Sprintf("发送群规图片失败: %v", err))
		}
		if forceAccept {
			inlineKeys := [][]telebot.InlineButton{
				{{Data: callbackData, Text: acceptButtonText}},
			}
			if _, e := ctx.Bot.Send(msg.Chat, "请点击下方按钮确认已阅读群规 ✅", &telebot.SendOptions{ReplyMarkup: &telebot.ReplyMarkup{InlineKeyboard: inlineKeys}}); e != nil {
				return e
			}
		}
	} else {
		welcomeText := fmt.Sprintf("👋 欢迎 %s 加入本群！\n\n%s", displayName, rulesText)
		var inlineKeys [][]telebot.InlineButton
		if forceAccept {
			inlineKeys = [][]telebot.InlineButton{
				{{Data: callbackData, Text: acceptButtonText}},
			}
		}
		sentMsg, err = ctx.Bot.Send(msg.Chat, welcomeText, &telebot.SendOptions{
			ParseMode:   telebot.ModeMarkdown,
			ReplyMarkup: &telebot.ReplyMarkup{InlineKeyboard: inlineKeys},
		})
		if err != nil {
			return err
		}
	}

	// 强制确认：记录待确认状态，超时未确认则踢出
	if forceAccept {
		acceptTimeout := 5
		if at, ok := ctx.Config["accept_timeout"].(float64); ok && int(at) > 0 {
			acceptTimeout = int(at)
		}
		linkWarn, _ := ctx.Config["link_warn_system"].(bool)
		key := rulesPendingKey(ctx.BotID, msg.Chat.ID, msg.UserJoined.ID)
		delay := time.Duration(acceptTimeout) * time.Minute
		if err := ctx.Redis.Set(context.Background(), key, token, delay+time.Minute).Err(); err != nil {
			return err
		}
		chat := msg.Chat
		user := msg.UserJoined
		bot := ctx.Bot
		go func() {
			time.AfterFunc(delay, func() {
				// Claim only this join's pending confirmation; absence means no action.
				claimed, err := ctx.Redis.Eval(context.Background(), claimRulesPending, []string{key}, token).Int()
				if err != nil || claimed != 1 {
					return
				}
				// 超时未确认 → 踢出群组（封禁后立刻解封实现“踢人”效果）
				bot.Ban(chat, &telebot.ChatMember{User: user}, false)
				bot.Unban(chat, user, false)
				if linkWarn {
					bot.Send(chat, fmt.Sprintf("⚠️ %s 未在 %d 分钟内确认群规，已被移出群组。", displayName, acceptTimeout))
				}
				ctx.Logger("accept_timeout", "rules", fmt.Sprintf("用户 %s 超时未确认群规，已踢出", displayName))
			})
		}()
	}

	// 自动删除欢迎消息（clean_after 秒后）
	cleanAfter := 0
	if ca, ok := ctx.Config["clean_after"].(float64); ok {
		cleanAfter = int(ca)
	}
	if cleanAfter > 0 && sentMsg != nil {
		go func() {
			time.Sleep(time.Duration(cleanAfter) * time.Second)
			_ = ctx.Bot.Delete(sentMsg)
		}()
	}

	ctx.Logger("welcomed", "rules", fmt.Sprintf("向 %s 发送了群规", displayName))
	return nil
}

func (s *Rules) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 群规文本获取 ============

func (s *Rules) getRulesText(ctx SkillContext) string {
	// 优先从配置中获取
	if text, ok := ctx.Config["rules_text"].(string); ok && text != "" {
		return text
	}

	// 从数据库加载
	botID := ctx.BotID
	chatID := ctx.ChatID

	if botID == "" {
		return s.defaultRulesText()
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'rules'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		var config map[string]interface{}
		if err := json.Unmarshal(configJSON, &config); err == nil {
			if text, ok := config["rules_text"].(string); ok && text != "" {
				return text
			}
		}
	}

	return s.defaultRulesText()
}

func (s *Rules) defaultRulesText() string {
	return "📋 **群规**\n\n1. 请保持友善交流\n2. 禁止发布广告和垃圾信息\n3. 尊重他人隐私\n4. 遵守社区准则\n\n违反群规将被警告或移除。"
}

// ============ 命令处理器 ============

func (s *Rules) handleRules(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return c.Reply("❌ 无法获取群组信息")
	}

	// 获取群规内容
	rulesText := s.defaultRulesText()

	// 尝试从数据库加载
	botUsername := ""
	if c.Bot().Me != nil {
		botUsername = c.Bot().Me.Username
	}

	var dbBotID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT id FROM bots WHERE username = $1`, botUsername).Scan(&dbBotID)
	if err == nil {
		var configJSON []byte
		err := database.Pool.QueryRow(context.Background(),
			`SELECT config FROM skill_instances
			 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'rules'`,
			dbBotID, msg.Chat.ID).Scan(&configJSON)
		if err == nil && configJSON != nil {
			var config map[string]interface{}
			if err := json.Unmarshal(configJSON, &config); err == nil {
				if text, ok := config["rules_text"].(string); ok && text != "" {
					rulesText = text
				}
			}
		}
	}

	return c.Reply(rulesText, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Rules) handleSet(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	msg := c.Message()

	// 获取消息中 /rules_set 之后的文本
	fullText := msg.Text
	cmdPrefix := "/rules_set"
	var rulesText string
	if len(fullText) > len(cmdPrefix) {
		rulesText = strings.TrimSpace(fullText[len(cmdPrefix):])
	}

	if rulesText == "" && len(args) < 2 {
		return c.Reply("用法: /rules_set <群规内容>\n支持 Markdown 格式\n\n示例:\n/rules_set 📋 **群规**\n1. 禁止广告\n2. 友善交流")
	}

	// 如果 args 方式传入（用于简单文本）
	if rulesText == "" && len(args) >= 2 {
		rulesText = strings.Join(args[1:], " ")
	}

	botUsername := ""
	if c.Bot().Me != nil {
		botUsername = c.Bot().Me.Username
	}

	var dbBotID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT id FROM bots WHERE username = $1`, botUsername).Scan(&dbBotID)
	if err != nil {
		return c.Reply("❌ Bot 未在系统中注册")
	}

	// 更新或插入配置
	config := map[string]interface{}{
		"rules_text": rulesText,
	}
	configJSON, _ := json.Marshal(config)

	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO skill_instances (bot_id, chat_id, skill_id, config, enabled)
		 VALUES ($1, $2, 'rules', $3, true)
		 ON CONFLICT (bot_id, chat_id, skill_id) 
		 DO UPDATE SET config = $3, updated_at = NOW()`,
		dbBotID, msg.Chat.ID, configJSON)
	if err != nil {
		return c.Reply("❌ 保存群规失败: " + err.Error())
	}

	// 回显群规
	return c.Reply("✅ 群规已更新:\n\n"+rulesText, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Rules) handleForce(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 || (args[1] != "on" && args[1] != "off") {
		return c.Reply("用法: /rules_force on/off")
	}

	value := args[1] == "on"

	botUsername := ""
	if c.Bot().Me != nil {
		botUsername = c.Bot().Me.Username
	}

	var dbBotID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT id FROM bots WHERE username = $1`, botUsername).Scan(&dbBotID)
	if err != nil {
		return c.Reply("❌ Bot 未在系统中注册")
	}

	msg := c.Message()
	config := map[string]interface{}{
		"force_accept": value,
	}
	configJSON, _ := json.Marshal(config)

	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO skill_instances (bot_id, chat_id, skill_id, config, enabled)
		 VALUES ($1, $2, 'rules', $3, true)
		 ON CONFLICT (bot_id, chat_id, skill_id)
		 DO UPDATE SET config = skill_instances.config || $3::jsonb, updated_at = NOW()`,
		dbBotID, msg.Chat.ID, configJSON)
	if err != nil {
		return c.Reply("❌ 更新失败")
	}

	return c.Reply(fmt.Sprintf("✅ 入群强制确认已%s", boolToOnOff(value)))
}

func (s *Rules) handleTimeout(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /rules_timeout <分钟数>")
	}

	var timeout int
	fmt.Sscanf(args[1], "%d", &timeout)
	if timeout < 1 || timeout > 60 {
		return c.Reply("超时时间范围为 1-60 分钟")
	}

	botUsername := ""
	if c.Bot().Me != nil {
		botUsername = c.Bot().Me.Username
	}

	var dbBotID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT id FROM bots WHERE username = $1`, botUsername).Scan(&dbBotID)
	if err != nil {
		return c.Reply("❌ Bot 未在系统中注册")
	}

	msg := c.Message()
	config := map[string]interface{}{
		"accept_timeout": timeout,
	}
	configJSON, _ := json.Marshal(config)

	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO skill_instances (bot_id, chat_id, skill_id, config, enabled)
		 VALUES ($1, $2, 'rules', $3, true)
		 ON CONFLICT (bot_id, chat_id, skill_id)
		 DO UPDATE SET config = skill_instances.config || $3::jsonb, updated_at = NOW()`,
		dbBotID, msg.Chat.ID, configJSON)
	if err != nil {
		return c.Reply("❌ 更新失败")
	}

	return c.Reply(fmt.Sprintf("✅ 确认超时已设为 %d 分钟", timeout))
}
