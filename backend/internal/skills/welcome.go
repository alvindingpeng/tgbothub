package skills

import (
	"fmt"
	"strconv"
	"strings"
	"time"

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
			{Key: "welcome_clean", Label: "删除入群系统消息", Type: "toggle", Default: false},
			{Key: "welcome_buttons", Label: "欢迎按钮", Type: "array", Default: []any{}, Items: []ConfigField{{Key: "text", Label: "文字", Type: "text", Required: true}, {Key: "url", Label: "链接", Type: "text", Required: true}}},
			{Key: "welcome_text", Label: "欢迎文案", Type: "richtext", Default: "<div style=\"font-family:'PingFang SC','Microsoft YaHei',sans-serif;padding:4px\"><div style=\"font-size:22px;font-weight:bold;color:#229ed9;margin-bottom:10px\">🎉 欢迎加入 {chat_title}！</div><p>你好 {name}，请先阅读群规，友善交流。</p></div>",
				Placeholder: "支持 {name} {first_name} {last_name} {username} {chat_title} {user_id} 等变量",
				Hint:        "支持富文本（字体/字号/配图），保存为 HTML 后以图片形式发送；纯文本则按原样发送"},
			{Key: "auto_delete", Label: "自动删除欢迎消息", Type: "toggle", Default: false, Hint: "发送后自动删除欢迎消息（需要删除消息权限）"},
			{Key: "auto_delete_delay", Label: "自动删除延迟(秒)", Type: "number", Default: 60, Min: intPtr(1), Max: intPtr(600), Hint: "欢迎消息发送后多少秒自动删除"},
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
	if shouldDeferWelcome(ctx, msg) {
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
	opts := &telebot.SendOptions{ReplyMarkup: markup}
	if !cleanEnabled && msg.ID > 0 && getBoolConfig(ctx.Config, "send_as_reply", false) {
		opts.ReplyTo, opts.AllowWithoutReply = msg, true
	}

	for _, member := range msg.UsersJoined {
		text := welcomeText(ctx.Config, msg.Chat.Title, member)

		var sentMsg *telebot.Message
		var err error
		sentMsg, err = SendRichContent(ctx, msg.Chat, text, opts)
		if err != nil {
			ctx.Logger("error", "welcome", fmt.Sprintf("发送欢迎消息失败: %v", err))
			continue
		}

		ctx.Logger("replied", "welcome", fmt.Sprintf("已发送欢迎消息给 %s", GetUserDisplayName(&member)))

		// 自动删除欢迎消息
		delay := getIntConfig(ctx.Config, "auto_delete_delay", 60)
		if getBoolConfig(ctx.Config, "auto_delete", false) && delay > 0 && sentMsg != nil {
			time.AfterFunc(time.Duration(delay)*time.Second, func() { _ = ctx.Bot.Delete(sentMsg) })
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
	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"welcome_text": text}); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply("✅ 欢迎语已更新")
}

func (s *Welcome) handleWelcomeReset(c telebot.Context) error {
	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"welcome_text": nil}); err != nil {
		return c.Reply("重置失败，请稍后重试。")
	}

	return c.Reply("✅ 欢迎语已恢复为默认")
}

func welcomeText(cfg map[string]any, title string, member telebot.User) string {
	return strings.NewReplacer("{name}", GetUserDisplayName(&member), "{first_name}", member.FirstName, "{last_name}", member.LastName, "{username}", member.Username, "{chat_title}", title, "{user_id}", strconv.FormatInt(member.ID, 10)).Replace(getStringConfig(cfg, "welcome_text", "欢迎 {name} 加入 {chat_title}！"))
}

func demoWelcome(cfg map[string]any, title string) string {
	return welcomeText(cfg, title, telebot.User{FirstName: "张三", Username: "zhangsan", ID: 123456789})
}

func (s *Welcome) handleWelcomeTest(c telebot.Context) error {
	demoText := demoWelcome(getSkillCtx(c).Config, c.Chat().Title)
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

	config := getSkillCtx(c).Config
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
	err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"welcome_buttons": buttons})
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
	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"welcome_clean": value}); err != nil {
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
	if err != nil || n < 0 || n > 600 {
		return c.Reply("请输入有效的非负整数。")
	}

	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"welcome_delay": n}); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	if n == 0 {
		return c.Reply("✅ 欢迎消息将不会自动删除")
	}
	return c.Reply(fmt.Sprintf("✅ 欢迎消息将在 %d 秒后自动删除", n))
}
