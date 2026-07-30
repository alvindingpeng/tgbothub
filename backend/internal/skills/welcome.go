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

// Welcome 欢迎系统技能
type Welcome struct{}

func (s *Welcome) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "welcome",
		Name:        "欢迎系统",
		Description: "新成员欢迎语 · 变量模板 · 欢迎按钮 · 自动清理",
		Category:    "member",
		Icon:        "hand-wave",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "welcome_text", Label: "欢迎文案", Type: "richtext", Default: "<div style=\"font-family:'PingFang SC','Microsoft YaHei',sans-serif;padding:4px\"><div style=\"font-size:22px;font-weight:bold;color:#229ed9;margin-bottom:10px\">🎉 欢迎加入 {chat_title}！</div><p>你好 {name}，请先阅读群规，友善交流。</p></div>",
				Placeholder: "支持 {name} {first_name} {last_name} {username} {chat_title} {user_id} 等变量",
				Hint:        "支持富文本（字体/字号/配图），保存为 HTML 后以图片形式发送；纯文本则按原样发送"},
			{Key: "auto_delete", Label: "自动删除欢迎消息", Type: "toggle", Default: false, Hint: "发送后自动删除欢迎消息（需要删除消息权限）"},
			{Key: "auto_delete_delay", Label: "自动删除延迟(秒)", Type: "number", Default: 60, Min: intPtr(10), Max: intPtr(600), Hint: "欢迎消息发送后多少秒自动删除"},
			{Key: "send_as_reply", Label: "以回复形式发送", Type: "toggle", Default: false, Hint: "欢迎消息回复到新成员的入群消息"},
		},
	}
}

func (s *Welcome) Priority() int { return 4 }

func (s *Welcome) Commands() []SkillCommand {
	return []SkillCommand{
		{
			Name:        "welcome_text",
			Description: "设置欢迎语模板",
			AdminOnly:   true,
			Handler:     s.handleWelcomeText,

			Usage:    "/welcome_text <欢迎语>",
			Examples: []string{"/welcome_text 欢迎加入我们的大家庭"}},
		{
			Name:        "welcome_reset",
			Description: "恢复默认欢迎语",
			AdminOnly:   true,
			Handler:     s.handleWelcomeReset,

			Usage:    "/welcome_reset",
			Examples: []string{"/welcome_reset"}},
		{
			Name:        "welcome_test",
			Description: "预览当前欢迎语",
			AdminOnly:   true,
			Handler:     s.handleWelcomeTest,

			Usage:    "/welcome_test",
			Examples: []string{"/welcome_test"}},
		{
			Name:        "welcome_button",
			Description: "添加欢迎按钮（文本;URL）",
			AdminOnly:   true,
			Handler:     s.handleWelcomeButton,

			Usage:    "/welcome_button <文本>;<链接>",
			Examples: []string{"/welcome_button 点击加群;https://t.me/example"}},
		{
			Name:        "welcome_clean",
			Description: "开关自动清理系统入群消息",
			AdminOnly:   true,
			Handler:     s.handleWelcomeClean,

			Usage:    "/welcome_clean <on|off>",
			Examples: []string{"/welcome_clean on"}},
		{
			Name:        "welcome_delay",
			Description: "欢迎消息自动删除延迟（秒，0=不删）",
			AdminOnly:   true,
			Handler:     s.handleWelcomeDelay,

			Usage:    "/welcome_delay <秒数>",
			Examples: []string{"/welcome_delay 5"}},
	}
}

// ============ 事件处理 ============

func (s *Welcome) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	// 欢迎系统不处理普通消息
	return nil
}

func (s *Welcome) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *Welcome) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	if msg.UsersJoined == nil || len(msg.UsersJoined) == 0 {
		return nil
	}

	// 清理原始系统入群消息
	cleanEnabled := false
	if v, ok := ctx.Config["welcome_clean"].(bool); ok {
		cleanEnabled = v
	}
	if cleanEnabled && ctx.Bot != nil {
		_ = ctx.Bot.Delete(msg)
	}

	// 注册群组
	EnsureChatRegistered(ctx.BotID, msg.Chat, ctx.Bot)

	// 获取欢迎语模板
	template := "欢迎 {name} 加入 {chat_title}！"
	if t, ok := ctx.Config["welcome_text"].(string); ok && t != "" {
		template = t
	}

	// 构建欢迎按钮
	var markup *telebot.ReplyMarkup
	buttons := s.getWelcomeButtons(ctx.Config)
	if len(buttons) > 0 {
		markup = &telebot.ReplyMarkup{}
		rows := make([][]telebot.InlineButton, 0)
		for _, btn := range buttons {
			rows = append(rows, []telebot.InlineButton{btn})
		}
		markup.InlineKeyboard = rows
	}

	for _, member := range msg.UsersJoined {
		text := template
		text = strings.ReplaceAll(text, "{name}", GetUserDisplayName(&member))
		text = strings.ReplaceAll(text, "{first_name}", member.FirstName)
		text = strings.ReplaceAll(text, "{last_name}", member.LastName)
		text = strings.ReplaceAll(text, "{username}", member.Username)
		text = strings.ReplaceAll(text, "{chat_title}", msg.Chat.Title)
		text = strings.ReplaceAll(text, "{user_id}", strconv.FormatInt(member.ID, 10))

		var sentMsg *telebot.Message
		var err error
		sentMsg, err = SendRichContent(ctx, msg.Chat, text, markup)
		if err != nil {
			ctx.Logger("error", "welcome", fmt.Sprintf("发送欢迎消息失败: %v", err))
			continue
		}

		ctx.Logger("replied", "welcome", fmt.Sprintf("已发送欢迎消息给 %s", GetUserDisplayName(&member)))

		// 自动删除欢迎消息
		delay := 0
		if v, ok := ctx.Config["welcome_delay"].(float64); ok {
			delay = int(v)
		} else if v, ok := ctx.Config["welcome_delay"].(int); ok {
			delay = v
		}
		if delay > 0 && sentMsg != nil {
			go func() {
				time.AfterFunc(time.Duration(delay)*time.Second, func() {
					_ = ctx.Bot.Delete(sentMsg)
				})
			}()
		}
	}

	return nil
}

func (s *Welcome) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 欢迎按钮辅助 ============

type welcomeButton struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

func (s *Welcome) getWelcomeButtons(config map[string]interface{}) []telebot.InlineButton {
	buttons := make([]telebot.InlineButton, 0)

	raw, ok := config["welcome_buttons"]
	if !ok {
		return buttons
	}

	switch v := raw.(type) {
	case []interface{}:
		for _, item := range v {
			if m, ok := item.(map[string]interface{}); ok {
				text, _ := m["text"].(string)
				url, _ := m["url"].(string)
				if text != "" && url != "" {
					buttons = append(buttons, telebot.InlineButton{
						Text: text,
						URL:  url,
					})
				}
			}
		}
	}

	return buttons
}

// ============ 命令处理器 ============

func (s *Welcome) handleWelcomeText(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /welcome_text <text>\n\n可用变量: {name} {first_name} {last_name} {username} {chat_title} {user_id}")
	}

	text := strings.Join(args[1:], " ")
	if err := s.updateConfig(c, "welcome_text", text); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply("✅ 欢迎语已更新")
}

func (s *Welcome) handleWelcomeReset(c telebot.Context) error {
	if err := s.updateConfig(c, "welcome_text", nil); err != nil {
		return c.Reply("重置失败，请稍后重试。")
	}

	return c.Reply("✅ 欢迎语已恢复为默认")
}

func (s *Welcome) handleWelcomeTest(c telebot.Context) error {
	config := s.loadConfigFromDB(c)

	template := "欢迎 {name} 加入 {chat_title}！"
	if t, ok := config["welcome_text"].(string); ok && t != "" {
		template = t
	}

	// 构造模拟用户
	demoText := template
	demoText = strings.ReplaceAll(demoText, "{name}", "张三")
	demoText = strings.ReplaceAll(demoText, "{first_name}", "三")
	demoText = strings.ReplaceAll(demoText, "{last_name}", "张")
	demoText = strings.ReplaceAll(demoText, "{username}", "zhangsan")
	demoText = strings.ReplaceAll(demoText, "{chat_title}", c.Chat().Title)
	demoText = strings.ReplaceAll(demoText, "{user_id}", "123456789")

	return c.Reply("📋 当前欢迎语预览:\n\n" + demoText)
}

func (s *Welcome) handleWelcomeButton(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /welcome_button <text>;<url>\n\n用分号分隔按钮文本和URL")
	}

	parts := strings.SplitN(strings.Join(args[1:], " "), ";", 2)
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return c.Reply("格式错误。用法: /welcome_button <text>;<url>")
	}

	btnText := strings.TrimSpace(parts[0])
	btnURL := strings.TrimSpace(parts[1])

	config := s.loadConfigFromDB(c)
	buttons := make([]welcomeButton, 0)

	// 加载现有按钮
	if raw, ok := config["welcome_buttons"]; ok {
		switch v := raw.(type) {
		case []interface{}:
			for _, item := range v {
				if m, ok := item.(map[string]interface{}); ok {
					t, _ := m["text"].(string)
					u, _ := m["url"].(string)
					if t != "" && u != "" {
						buttons = append(buttons, welcomeButton{Text: t, URL: u})
					}
				}
			}
		}
	}

	buttons = append(buttons, welcomeButton{Text: btnText, URL: btnURL})
	config["welcome_buttons"] = buttons

	configJSON, err := json.Marshal(config)
	if err != nil {
		return c.Reply("序列化配置失败")
	}

	botID, chatID := s.getBotAndChatID(c)
	if botID == "" {
		return c.Reply("无法获取机器人信息")
	}

	_, err = database.Pool.Exec(context.Background(),
		`UPDATE skill_instances SET config = $1
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'welcome'`,
		configJSON, botID, chatID)
	if err != nil {
		return c.Reply("保存失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 欢迎按钮已添加: %s → %s", btnText, btnURL))
}

func (s *Welcome) handleWelcomeClean(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 || (args[1] != "on" && args[1] != "off") {
		return c.Reply("用法: /welcome_clean on/off")
	}

	value := args[1] == "on"
	if err := s.updateConfig(c, "welcome_clean", value); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	status := "关闭"
	if value {
		status = "开启"
	}
	return c.Reply(fmt.Sprintf("✅ 自动清理系统入群消息已%s", status))
}

func (s *Welcome) handleWelcomeDelay(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /welcome_delay <n>\n\nn 为延迟秒数，0 表示不删除")
	}

	n, err := strconv.Atoi(args[1])
	if err != nil || n < 0 {
		return c.Reply("请输入有效的非负整数。")
	}

	if err := s.updateConfig(c, "welcome_delay", n); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	if n == 0 {
		return c.Reply("✅ 欢迎消息将不会自动删除")
	}
	return c.Reply(fmt.Sprintf("✅ 欢迎消息将在 %d 秒后自动删除", n))
}

// ============ 配置辅助 ============

func (s *Welcome) updateConfig(c telebot.Context, key string, value interface{}) error {
	config := s.loadConfigFromDB(c)

	if value == nil {
		delete(config, key)
	} else {
		config[key] = value
	}

	configJSON, err := json.Marshal(config)
	if err != nil {
		return err
	}

	botID, chatID := s.getBotAndChatID(c)
	if botID == "" {
		return fmt.Errorf("无法获取 botID")
	}

	_, err = database.Pool.Exec(context.Background(),
		`UPDATE skill_instances SET config = $1
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'welcome'`,
		configJSON, botID, chatID)
	return err
}

func (s *Welcome) loadConfigFromDB(c telebot.Context) map[string]interface{} {
	botID, chatID := s.getBotAndChatID(c)

	config := map[string]interface{}{}

	if botID == "" {
		return config
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'welcome'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	return config
}

func (s *Welcome) getBotAndChatID(c telebot.Context) (string, int64) {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return "", 0
	}

	botUsername := ""
	if c.Bot().Me != nil {
		botUsername = c.Bot().Me.Username
	}

	var dbBotID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT id FROM bots WHERE username = $1`, botUsername).Scan(&dbBotID)
	if err != nil {
		return "", msg.Chat.ID
	}

	return dbBotID, msg.Chat.ID
}
