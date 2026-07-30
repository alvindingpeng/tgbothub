package skills

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

// ============ ALERT 告警通知技能 ============

// Alert 告警通知 - 异常行为告警 · @admin 提醒 · 跨群通知
type Alert struct{}

func (s *Alert) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "alert",
		Name:        "告警通知",
		Description: "异常行为告警 · @admin 提醒 · 跨群通知 · 可配告警规则",
		Category:    "moderation",
		Icon:        "bell",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "block_threshold", Label: "拦截告警阈值", Type: "number", Default: 10, Min: intPtr(3), Max: intPtr(100),
				Hint: "短时间内拦截消息数达到此值触发告警"},
			{Key: "alert_window", Label: "告警时间窗口(分)", Type: "number", Default: 5, Min: intPtr(1), Max: intPtr(60),
				Hint: "统计拦截数量的时间窗口"},
			{Key: "alert_cooldown", Label: "告警冷却(分)", Type: "number", Default: 30, Min: intPtr(5), Max: intPtr(360),
				Hint: "两次告警之间的最小间隔"},
			{Key: "notify_all_admins", Label: "通知所有管理员", Type: "toggle", Default: true,
				Hint: "开启后将 @ 所有在线管理员"},
			{Key: "alert_message_template", Label: "告警消息模板", Type: "textarea", Default: "🚨 安全告警\n\n群组: {chat_title}\n事件: 短时间内拦截 {count} 条违规消息\n时间: {time}\n\n请管理员检查群内情况！",
				Placeholder: "使用 {chat_title} {count} {time} 变量",
				Hint:        "可用变量: {chat_title}, {count}, {time}"},
		},
	}
}

func (s *Alert) Priority() int { return 5 }

func (s *Alert) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "alert_status", Description: "查看告警配置状态", AdminOnly: true, Handler: s.handleStatus,
			Usage:    "/alert_status",
			Examples: []string{"/alert_status"}},
		{Name: "alert_threshold", Description: "设置告警阈值", AdminOnly: true, Handler: s.handleThreshold,
			Usage:    "/alert_threshold <数量> [窗口分钟]",
			Examples: []string{"/alert_threshold 15 10", "/alert_threshold 20"}},
		{Name: "alert_test", Description: "发送测试告警", AdminOnly: true, Handler: s.handleTest,
			Usage:    "/alert_test",
			Examples: []string{"/alert_test"}},
		{Name: "report", Description: "向管理员举报消息（回复消息使用）", AdminOnly: true, Handler: s.handleReport,
			Usage:    "/report [原因]",
			Examples: []string{"/report 广告", "/report"}},
	}
}

// ============ 消息处理 ============

func (s *Alert) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	// 监控 message_logs 中最近的拦截数量
	// 检查是否需要触发告警
	threshold := getIntConfig(ctx.Config, "block_threshold", 10)
	windowMinutes := getIntConfig(ctx.Config, "alert_window", 5)
	cooldownMinutes := getIntConfig(ctx.Config, "alert_cooldown", 30)

	chatID := strconv.FormatInt(ctx.ChatID, 10)
	prefix := fmt.Sprintf("alert:%s:%s", ctx.BotID, chatID)

	// 增加拦截计数（仅当 action 不是 "passed" 时）
	// 这里由 bot engine 的 LogMessage 触发后，我们在每个消息到达时检查

	// 检查冷却时间
	cooldownKey := fmt.Sprintf("%s:cooldown", prefix)
	exists, _ := ctx.Redis.Exists(context.Background(), cooldownKey).Result()
	if exists > 0 {
		return nil
	}

	// 查询最近 windowMinutes 内的拦截数量
	windowStart := time.Now().Add(-time.Duration(windowMinutes) * time.Minute)
	var blockedCount int
	err := ctx.DB.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM message_logs
		 WHERE bot_id = $1 AND chat_id = $2
		 AND action != 'passed' AND action != ''
		 AND created_at > $3`,
		ctx.BotID, ctx.ChatID, windowStart,
	).Scan(&blockedCount)

	if err != nil || blockedCount < threshold {
		return nil
	}

	// 触发告警
	alertMsg := s.buildAlertMessage(ctx, msg.Chat, blockedCount)
	if alertMsg == "" {
		return nil
	}

	// 发送告警到群内
	sent, err := ctx.Bot.Send(msg.Chat, alertMsg, &telebot.SendOptions{
		ParseMode: telebot.ModeMarkdown,
	})
	if err != nil {
		return fmt.Errorf("alert send: %w", err)
	}

	// 设置冷却
	ctx.Redis.Set(context.Background(), cooldownKey, "1", time.Duration(cooldownMinutes)*time.Minute)

	// 记录告警
	LogMessage(ctx.BotID, ctx.ChatID, 0, "system", fmt.Sprintf("告警触发: %d 条拦截 (msg_id: %d)", blockedCount, sent.ID), "alert", "alert")

	return nil
}

func (s *Alert) HandleCallback(ctx SkillContext, cb *telebot.Callback) error    { return nil }
func (s *Alert) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error  { return nil }
func (s *Alert) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error { return nil }

// ============ 命令处理 ============

func (s *Alert) handleStatus(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	ctx := c.Get("skill_ctx")
	skillCtx, _ := ctx.(SkillContext)

	threshold := getIntConfig(skillCtx.Config, "block_threshold", 10)
	window := getIntConfig(skillCtx.Config, "alert_window", 5)
	cooldown := getIntConfig(skillCtx.Config, "alert_cooldown", 30)
	notifyAll := getBoolConfig(skillCtx.Config, "notify_all_admins", true)

	text := fmt.Sprintf(
		"🔔 *告警配置状态*\n\n"+
			"📊 拦截阈值: *%d 条/%d 分钟*\n"+
			"⏱️ 告警冷却: *%d 分钟*\n"+
			"📢 通知范围: *%s*\n"+
			"🔍 当前状态: *监控中*",
		threshold, window,
		cooldown,
		map[bool]string{true: "所有管理员", false: "仅群主"}[notifyAll],
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Alert) handleThreshold(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: `/alert_threshold <数量> [窗口分钟]`\n示例: `/alert_threshold 15 10`", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	threshold, err := strconv.Atoi(args[1])
	if err != nil || threshold < 3 || threshold > 100 {
		return c.Reply("⚠️ 阈值范围: 3-100")
	}

	window := 5
	if len(args) >= 3 {
		if w, err := strconv.Atoi(args[2]); err == nil && w >= 1 && w <= 60 {
			window = w
		}
	}

	// 从 SkillContext 获取 bot_id 和 chat_id
	botID := ""
	chatID := msg.Chat.ID
	if ctx := c.Get("skill_ctx"); ctx != nil {
		if skillCtx, ok := ctx.(SkillContext); ok {
			botID = skillCtx.BotID
			chatID = skillCtx.ChatID
		}
	}

	// 更新数据库中的配置
	configJSON := fmt.Sprintf(`{"block_threshold": %d, "alert_window": %d}`, threshold, window)
	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO skill_instances (bot_id, chat_id, skill_id, config, enabled)
		 VALUES ($1, $2, 'alert', $3::jsonb, true)
		 ON CONFLICT (bot_id, chat_id, skill_id)
		 DO UPDATE SET config = $3::jsonb, updated_at = NOW()`,
		botID, chatID, configJSON)

	if err != nil {
		return c.Reply("⚠️ 配置更新失败: " + err.Error())
	}

	return c.Reply(fmt.Sprintf("✅ 告警阈值已更新: %d 条/%d 分钟", threshold, window), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Alert) handleTest(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	alertMsg := fmt.Sprintf(
		"🧪 *测试��警*\n\n这是一条测试告警消息。\n如果你看到这条消息，说明告警系统工作正常。\n\n群组: *%s*\n时间: %s",
		escapeMarkdown(msg.Chat.Title),
		time.Now().Format("2006-01-02 15:04:05"),
	)

	return c.Reply(alertMsg, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Alert) handleReport(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	// 检查是否回复了某条消息
	if msg.ReplyTo == nil {
		return c.Reply("⚠️ 请回复要举报的消息使用此命令\n用法: 回复违规消息并输入 /report [原因]")
	}

	reason := ""
	parts := strings.SplitN(msg.Text, " ", 2)
	if len(parts) > 1 {
		reason = parts[1]
	}
	if reason == "" {
		reason = "未提供原因"
	}

	// 获取被举报消息的信息
	reportedUser := msg.ReplyTo.Sender
	reportedText := msg.ReplyTo.Text
	if len(reportedText) > 100 {
		reportedText = reportedText[:100] + "..."
	}

	// 通知所有管理员
	admins, err := c.Bot().AdminsOf(msg.Chat)
	if err != nil {
		return c.Reply("⚠️ 获取管理员列表失败")
	}

	var adminMentions []string
	for _, admin := range admins {
		if admin.User.ID != msg.Sender.ID { // 不通知举报者自己
			name := admin.User.FirstName
			if name == "" {
				name = "@" + admin.User.Username
			}
			adminMentions = append(adminMentions, fmt.Sprintf("[%s](tg://user?id=%d)", name, admin.User.ID))
		}
	}

	reportMsg := fmt.Sprintf(
		"🚨 *用户举报*\n\n"+
			"👤 举报人: %s\n"+
			"🎯 被举报用户: %s (ID: %d)\n"+
			"📝 举报原因: %s\n"+
			"💬 违规消息: %s\n"+
			"⏰ 时间: %s",
		GetUserDisplayName(msg.Sender),
		GetUserDisplayName(reportedUser),
		reportedUser.ID,
		reason,
		reportedText,
		time.Now().Format("2006-01-02 15:04:05"),
	)

	if len(adminMentions) > 0 && len(adminMentions) <= 5 {
		reportMsg += "\n\n📢 " + strings.Join(adminMentions, " ")
	}

	_, err = c.Bot().Send(msg.Chat, reportMsg, &telebot.SendOptions{
		ParseMode: telebot.ModeMarkdown,
	})
	if err != nil {
		return c.Reply("⚠️ 举报发送失败")
	}

	// 记录举报
	LogMessage("", msg.Chat.ID, msg.Sender.ID, GetUserDisplayName(msg.Sender), fmt.Sprintf("举报 %s: %s", GetUserDisplayName(reportedUser), reason), "report", "alert")

	// 悄悄告诉举报者已收到
	return c.Reply("✅ 举报已提交，管理员将尽快处理。")
}

// ============ 辅助函数 ============

func (s *Alert) buildAlertMessage(ctx SkillContext, chat *telebot.Chat, count int) string {
	template := getStringConfig(ctx.Config, "alert_message_template",
		"🚨 安全告警\n\n群组: {chat_title}\n事件: 短时间内拦截 {count} 条违规消息\n时间: {time}\n\n请管理员检查群内情况！")

	title := "未知群组"
	if chat != nil {
		title = chat.Title
	}

	result := template
	result = strings.ReplaceAll(result, "{chat_title}", escapeMarkdown(title))
	result = strings.ReplaceAll(result, "{count}", strconv.Itoa(count))
	result = strings.ReplaceAll(result, "{time}", time.Now().Format("2006-01-02 15:04:05"))

	return result
}

func getStringConfig(config map[string]interface{}, key string, defaultVal string) string {
	if val, ok := config[key]; ok {
		if s, ok := val.(string); ok {
			return s
		}
	}
	return defaultVal
}

func escapeMarkdown(s string) string {
	s = strings.ReplaceAll(s, "_", "\\_")
	s = strings.ReplaceAll(s, "*", "\\*")
	s = strings.ReplaceAll(s, "[", "\\[")
	s = strings.ReplaceAll(s, "]", "\\]")
	s = strings.ReplaceAll(s, "(", "\\(")
	s = strings.ReplaceAll(s, ")", "\\)")
	s = strings.ReplaceAll(s, "~", "\\~")
	s = strings.ReplaceAll(s, "`", "\\`")
	s = strings.ReplaceAll(s, ">", "\\>")
	s = strings.ReplaceAll(s, "#", "\\#")
	s = strings.ReplaceAll(s, "+", "\\+")
	s = strings.ReplaceAll(s, "-", "\\-")
	s = strings.ReplaceAll(s, "=", "\\=")
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "{", "\\{")
	s = strings.ReplaceAll(s, "}", "\\}")
	s = strings.ReplaceAll(s, ".", "\\.")
	s = strings.ReplaceAll(s, "!", "\\!")
	return s
}
