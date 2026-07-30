package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telegrambothub/backend/internal/database"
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

			Usage:    "/antiflood_limit <数量(1-100)>",
			Examples: []string{"/antiflood_limit 8"}},
		{
			Name:        "antiflood_window",
			Description: "设置时间窗口秒（默认10）",
			AdminOnly:   true,
			Handler:     s.handleWindow,

			Usage:    "/antiflood_window <秒数(1-300)>",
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

// ============ 默认配置 ============

func defaultAntiFloodConfig() map[string]interface{} {
	return map[string]interface{}{
		"message_limit":    5,
		"window_seconds":   10,
		"action":           "mute",
		"duration_minutes": 5,
		"admin_exempt":     true,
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
	duration := s.getDurationMinutes(ctx.Config)

	key := floodKey(ctx.BotID, ctx.ChatID, msg.Sender.ID)
	cctx := context.Background()
	now := float64(time.Now().Unix())
	windowStart := now - float64(window)

	// 1. 清理窗口外的旧记录
	ctx.Redis.ZRemRangeByScore(cctx, key, "-inf", fmt.Sprintf("%d", int(windowStart)))

	// 2. 添加当前消息
	ctx.Redis.ZAdd(cctx, key, redis.Z{Score: now, Member: strconv.FormatInt(time.Now().UnixNano(), 36)})

	// 3. 获取窗口内消息数
	count, err := ctx.Redis.ZCard(cctx, key).Result()
	if err != nil {
		return nil
	}

	// 设置 key 过期时间（窗口时间的2倍，防止僵尸key）
	ctx.Redis.Expire(cctx, key, time.Duration(window*2)*time.Second)

	// 4. 如果 >= limit → 检查冷却后触发处罚
	if count >= int64(limit) {
		cooldownKey := floodCooldownKey(ctx.BotID, ctx.ChatID, msg.Sender.ID)
		// 检查冷却期，防止同一用户连续被处罚
		exists, err := ctx.Redis.Exists(cctx, cooldownKey).Result()
		if err == nil && exists > 0 {
			return nil
		}

		// 执行处罚
		s.executeAction(ctx, msg, action, duration)

		// 设置冷却期 TTL = window * 2
		ctx.Redis.Set(cctx, cooldownKey, "1", time.Duration(window*2)*time.Second)

		// 清理该用户的计数器
		ctx.Redis.Del(cctx, key)

		ctx.Logger("punished", "anti-flood", fmt.Sprintf("%s 刷屏处罚（动作：%s，时长：%dm）", GetUserDisplayName(msg.Sender), action, duration))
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

func (s *AntiFlood) executeAction(ctx SkillContext, msg *telebot.Message, action string, durationMinutes int) {
	if ctx.Bot == nil || msg.Chat == nil || msg.Sender == nil {
		return
	}

	switch action {
	case "mute":
		restrictUntil := time.Now().Add(time.Duration(durationMinutes) * time.Minute).Unix()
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
		_ = ctx.Bot.Restrict(msg.Chat, memberRestrict)
		ctx.Bot.Send(msg.Chat, fmt.Sprintf("%s 因刷屏被禁言 %d 分钟。", GetUserDisplayName(msg.Sender), durationMinutes))

	case "kick":
		_ = ctx.Bot.Unban(msg.Chat, msg.Sender) // unban=true，允许重新加入
		ctx.Bot.Send(msg.Chat, fmt.Sprintf("%s 因刷屏被踢出群组。", GetUserDisplayName(msg.Sender)))

	case "ban":
		memberBan := &telebot.ChatMember{
			User:            msg.Sender,
			RestrictedUntil: time.Now().Add(367 * 24 * time.Hour).Unix(),
		}
		_ = ctx.Bot.Ban(msg.Chat, memberBan)
		ctx.Bot.Send(msg.Chat, fmt.Sprintf("%s 因刷屏被永久封禁。", GetUserDisplayName(msg.Sender)))
	}
}

// ============ 配置辅助 ============

func (s *AntiFlood) getMessageLimit(config map[string]interface{}) int {
	if v, ok := config["message_limit"].(float64); ok && v > 0 {
		return int(v)
	}
	if v, ok := config["message_limit"].(int); ok && v > 0 {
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
	if v, ok := config["action"].(string); ok && (v == "mute" || v == "kick" || v == "ban") {
		return v
	}
	return "mute"
}

func (s *AntiFlood) getDurationMinutes(config map[string]interface{}) int {
	if v, ok := config["duration_minutes"].(float64); ok && v > 0 {
		return int(v)
	}
	if v, ok := config["duration_minutes"].(int); ok && v > 0 {
		return v
	}
	return 5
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
	if err != nil || n < 1 || n > 100 {
		return c.Reply("请输入 1-100 之间的有效数字。")
	}

	if err := s.updateConfig(c, "message_limit", n); err != nil {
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
	if err != nil || n < 1 || n > 300 {
		return c.Reply("请输入 1-300 之间的有效秒数。")
	}

	if err := s.updateConfig(c, "window_seconds", n); err != nil {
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
	if err := s.updateConfig(c, "action", action); err != nil {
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

	if minutes < 1 || minutes > 365*24*60 {
		return c.Reply("时长范围为 1分钟 到 365天。")
	}

	if err := s.updateConfig(c, "duration_minutes", minutes); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 处罚时长已设为 %d 分钟", minutes))
}

func (s *AntiFlood) handleStatus(c telebot.Context) error {
	config := s.loadConfigFromDB(c)

	limit := s.getMessageLimit(config)
	window := s.getWindowSeconds(config)
	action := s.getAction(config)
	duration := s.getDurationMinutes(config)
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
			"• 处罚时长: %d 分钟\n"+
			"• 管理员豁免: %s",
		limit,
		window,
		actionLabels[action],
		duration,
		boolToOnOff(adminExempt),
	)

	return c.Reply(status)
}

// ============ 数据库配置辅助 ============

func (s *AntiFlood) updateConfig(c telebot.Context, key string, value interface{}) error {
	config := s.loadConfigFromDB(c)
	config[key] = value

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
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'anti-flood'`,
		configJSON, botID, chatID)
	return err
}

func (s *AntiFlood) loadConfigFromDB(c telebot.Context) map[string]interface{} {
	botID, chatID := s.getBotAndChatID(c)

	config := defaultAntiFloodConfig()

	if botID == "" {
		return config
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'anti-flood'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	return config
}

func (s *AntiFlood) getBotAndChatID(c telebot.Context) (string, int64) {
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
