package skills

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	telebot "gopkg.in/telebot.v3"
)

// ============ ANTI-FLOOD 防刷屏技能 ============

// AntiFlood 防刷屏技能 - 滑动窗口限流 · 超频自动静音 · 可配阈值与时长
type AntiFlood struct{}

func (s *AntiFlood) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "anti-flood",
		Name:        "防刷屏",
		Description: "滑动窗口限流 · 超频自动静音 · 可配阈值与时长",
		Category:    "moderation",
		Icon:        "waves",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "admin_exempt", Label: "管理员豁免", Type: "toggle", Default: true},
			{Key: "max_messages", Label: "窗口内最大消息数", Type: "number", Default: 5, Min: intPtr(2), Max: intPtr(50), Hint: "在时间窗口内允许发送的最大消息数"},
			{Key: "window_seconds", Label: "时间窗口(秒)", Type: "number", Default: 10, Min: intPtr(3), Max: intPtr(120), Hint: "限流检测的滑动窗口大小"},
			{Key: "punish_action", Label: "处罚方式", Type: "select", Default: "mute",
				Options: []ConfigOption{
					{Label: "静音", Value: "mute"},
					{Label: "踢出", Value: "kick"},
					{Label: "封禁", Value: "ban"},
				},
				Hint: "触发刷屏限制后的处罚方式"},
			{Key: "punish_duration", Label: "处罚时长(秒)", Type: "number", Default: 300, Min: intPtr(60), Max: intPtr(86400), Hint: "静音/封禁的持续时间"},
		},
	}
}

func (s *AntiFlood) Priority() int { return 2 }

func (s *AntiFlood) Commands() []SkillCommand {
	return []SkillCommand{
		{
			Name:        "antiflood_limit",
			Description: "设置消息数阈值（默认5）",
			AdminOnly:   true,
			Handler:     s.handleLimit,

			Usage:    "/antiflood_limit <数量(2-50)>",
			Examples: []string{"/antiflood_limit 8"}},
		{
			Name:        "antiflood_window",
			Description: "设置时间窗口秒（默认10）",
			AdminOnly:   true,
			Handler:     s.handleWindow,

			Usage:    "/antiflood_window <秒数(3-120)>",
			Examples: []string{"/antiflood_window 10"}},
		{
			Name:        "antiflood_action",
			Description: "超限后动作 mute/kick/ban（默认mute）",
			AdminOnly:   true,
			Handler:     s.handleAction,

			Usage:    "/antiflood_action <mute|kick|ban>",
			Examples: []string{"/antiflood_action mute"}},
		{
			Name:        "antiflood_duration",
			Description: "处罚时长 m/h/d（默认5m）",
			AdminOnly:   true,
			Handler:     s.handleDuration,

			Usage:    "/antiflood_duration <时长(m|h|d)>",
			Examples: []string{"/antiflood_duration 1h"}},
		{
			Name:        "antiflood_status",
			Description: "查看当前配置",
			AdminOnly:   true,
			Handler:     s.handleStatus,

			Usage:    "/antiflood_status",
			Examples: []string{"/antiflood_status"}},
	}
}

// ============ Redis key 辅助 ============

func floodKey(botID string, chatID int64, userID int64) string {
	return fmt.Sprintf("flood:%s:%d:%d", botID, chatID, userID)
}

func floodCooldownKey(botID string, chatID int64, userID int64) string {
	return fmt.Sprintf("flood_cooldown:%s:%d:%d", botID, chatID, userID)
}

// ============ 事件处理 ============

// HandleMessage 检测刷屏行为
func (s *AntiFlood) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg.Sender == nil || msg.Chat == nil || ctx.Redis == nil {
		return nil
	}

	// 管理员豁免
	adminExempt := true
	if v, ok := ctx.Config["admin_exempt"].(bool); ok {
		adminExempt = v
	}
	if adminExempt && IsAdmin(ctx.Bot, msg.Chat, msg.Sender) {
		return nil
	}

	limit := s.getMessageLimit(ctx.Config)
	window := s.getWindowSeconds(ctx.Config)
	action := s.getAction(ctx.Config)
	duration := s.getDurationSeconds(ctx.Config)

	key := floodKey(ctx.BotID, ctx.ChatID, msg.Sender.ID)
	cctx := context.Background()
	count, err := countRepeat.Run(cctx, ctx.Redis, []string{key}, time.Now().Unix(), window, msg.ID).Int()
	if err != nil {
		return err
	}
	if count >= limit {
		cooldownKey := floodCooldownKey(ctx.BotID, ctx.ChatID, msg.Sender.ID)
		ok, err := ctx.Redis.SetNX(cctx, cooldownKey, "1", time.Duration(window*2)*time.Second).Result()
		if err != nil {
			return err
		}
		if !ok {
			return ErrBlocked
		}
		if err := s.executeAction(ctx, msg, action, duration); err != nil {
			return err
		}
		ctx.Redis.Del(cctx, key)

		ctx.Logger("punished", "anti-flood", fmt.Sprintf("%s 刷屏处罚（动作：%s，时长：%ds）", GetUserDisplayName(msg.Sender), action, duration))
		return ErrBlocked
	}

	return nil
}

// HandleCallback 返回 nil
func (s *AntiFlood) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

// HandleMemberJoin 返回 nil
func (s *AntiFlood) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// HandleMemberLeave 返回 nil
func (s *AntiFlood) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 处罚逻辑 ============

func (s *AntiFlood) executeAction(ctx SkillContext, msg *telebot.Message, action string, durationSeconds int) error {
	if ctx.Bot == nil || msg.Chat == nil || msg.Sender == nil {
		return fmt.Errorf("missing Telegram context")
	}

	switch action {
	case "mute":
		restrictUntil := time.Now().Add(time.Duration(durationSeconds) * time.Second).Unix()
		memberRestrict := &telebot.ChatMember{
			User: msg.Sender,
			Rights: telebot.Rights{
				CanSendMessages: false,
				CanSendPolls:    false,
				CanSendOther:    false,
				CanAddPreviews:  false,
			},
			RestrictedUntil: restrictUntil,
		}
		if err := ctx.Bot.Restrict(msg.Chat, memberRestrict); err != nil {
			return err
		}
		ctx.Bot.Send(msg.Chat, fmt.Sprintf("%s 因刷屏被禁言 %d 秒。", GetUserDisplayName(msg.Sender), durationSeconds))

	case "kick":
		if err := ctx.Bot.Unban(msg.Chat, msg.Sender); err != nil {
			return err
		}
		ctx.Bot.Send(msg.Chat, fmt.Sprintf("%s 因刷屏被踢出群组。", GetUserDisplayName(msg.Sender)))

	case "ban":
		memberBan := &telebot.ChatMember{
			User:            msg.Sender,
			RestrictedUntil: time.Now().Add(time.Duration(durationSeconds) * time.Second).Unix(),
		}
		if err := ctx.Bot.Ban(msg.Chat, memberBan); err != nil {
			return err
		}
		ctx.Bot.Send(msg.Chat, fmt.Sprintf("%s 因刷屏被封禁 %d 秒。", GetUserDisplayName(msg.Sender), durationSeconds))
	}
	return nil
}

// ============ 配置辅助 ============

func (s *AntiFlood) getMessageLimit(config map[string]interface{}) int {
	if v, ok := config["max_messages"].(float64); ok && v > 0 {
		return int(v)
	}
	if v, ok := config["max_messages"].(int); ok && v > 0 {
		return v
	}
	return 5
}

func (s *AntiFlood) getWindowSeconds(config map[string]interface{}) int {
	if v, ok := config["window_seconds"].(float64); ok && v > 0 {
		return int(v)
	}
	if v, ok := config["window_seconds"].(int); ok && v > 0 {
		return v
	}
	return 10
}

func (s *AntiFlood) getAction(config map[string]interface{}) string {
	if v, ok := config["punish_action"].(string); ok && (v == "mute" || v == "kick" || v == "ban") {
		return v
	}
	return "mute"
}

func (s *AntiFlood) getDurationSeconds(config map[string]interface{}) int {
	return getIntConfig(config, "punish_duration", 300)
}

// parseDuration 解析 m/h/d 格式时长为分钟数
func parseDuration(input string) (int, error) {
	input = strings.TrimSpace(input)
	if len(input) < 2 {
		return 0, fmt.Errorf("无效时长格式")
	}

	unit := input[len(input)-1]
	valueStr := input[:len(input)-1]
	value, err := strconv.Atoi(valueStr)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("无效时长数值")
	}

	switch unit {
	case 'm':
		return value, nil
	case 'h':
		return value * 60, nil
	case 'd':
		return value * 24 * 60, nil
	default:
		return 0, fmt.Errorf("无效时长单位（支持 m/h/d）")
	}
}

// ============ 命令处理器 ============

func (s *AntiFlood) handleLimit(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /antiflood_limit <n>\n\nn 为消息数阈值（默认5）")
	}

	n, err := strconv.Atoi(args[1])
	if err != nil || n < 2 || n > 50 {
		return c.Reply("请输入 2-50 之间的有效数字。")
	}

	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"max_messages": n}); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 消息数阈值已设为 %d", n))
}

func (s *AntiFlood) handleWindow(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /antiflood_window <n>\n\nn 为时间窗口秒数（默认10）")
	}

	n, err := strconv.Atoi(args[1])
	if err != nil || n < 3 || n > 120 {
		return c.Reply("请输入 3-120 之间的有效秒数。")
	}

	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"window_seconds": n}); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 时间窗口已设为 %d 秒", n))
}

func (s *AntiFlood) handleAction(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 || (args[1] != "mute" && args[1] != "kick" && args[1] != "ban") {
		return c.Reply("用法: /antiflood_action mute/kick/ban")
	}

	action := args[1]
	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"punish_action": action}); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	labels := map[string]string{
		"mute": "禁言",
		"kick": "踢出",
		"ban":  "封禁",
	}
	return c.Reply(fmt.Sprintf("✅ 超限动作已设为: %s", labels[action]))
}

func (s *AntiFlood) handleDuration(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /antiflood_duration <n>m/h/d\n\n示例: 5m（5分钟）、1h（1小时）、1d（1天）")
	}

	minutes, err := parseDuration(args[1])
	if err != nil {
		return c.Reply(fmt.Sprintf("时长格式错误: %v\n支持格式: <n>m/h/d（如 5m、1h、1d）", err))
	}

	if minutes < 1 || minutes > 24*60 {
		return c.Reply("时长范围为 1分钟 到 1天。")
	}

	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"punish_duration": minutes * 60}); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 处罚时长已设为 %d 分钟", minutes))
}

func (s *AntiFlood) handleStatus(c telebot.Context) error {
	config := getSkillCtx(c).Config

	limit := s.getMessageLimit(config)
	window := s.getWindowSeconds(config)
	action := s.getAction(config)
	duration := s.getDurationSeconds(config)
	adminExempt := true
	if v, ok := config["admin_exempt"].(bool); ok {
		adminExempt = v
	}

	actionLabels := map[string]string{
		"mute": "禁言",
		"kick": "踢出",
		"ban":  "封禁",
	}

	status := fmt.Sprintf(
		"🌊 防刷屏配置状态:\n"+
			"• 消息阈值: %d 条/窗口\n"+
			"• 时间窗口: %d 秒\n"+
			"• 超限动作: %s\n"+
			"• 处罚时长: %d 秒\n"+
			"• 管理员豁免: %s",
		limit,
		window,
		actionLabels[action],
		duration,
		boolToOnOff(adminExempt),
	)

	return c.Reply(status)
}
