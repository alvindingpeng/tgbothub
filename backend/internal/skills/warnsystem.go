package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/telegrambothub/backend/internal/ruleengine"
	telebot "gopkg.in/telebot.v3"
)

// ============ WARN SYSTEM 警告系统技能 ============

// WarnSystem 警告系统技能 - 多级警告 · 阈值自动处罚 · 渐进式禁言 · 警告记录可查
type WarnSystem struct{}

func (s *WarnSystem) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "warn-system",
		Name:        "警告系统",
		Description: "多级警告 · 阈值自动处罚 · 渐进式禁言 · 警告记录可查",
		Category:    "member",
		Icon:        "alert-triangle",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "max_warns", Label: "最大警告次数", Type: "number", Default: 3, Min: intPtr(1), Max: intPtr(10),
				Hint: "达到此次数后自动执行处罚"},
			{Key: "punish_action", Label: "处罚方式", Type: "select", Default: "mute",
				Options: []ConfigOption{
					{Label: "静音", Value: "mute"},
					{Label: "踢出", Value: "kick"},
					{Label: "封禁", Value: "ban"},
				},
				Hint: "达到最大警告次数后的处罚方式"},
			{Key: "punish_duration", Label: "处罚时长(秒)", Type: "number", Default: 3600, Min: intPtr(60), Max: intPtr(2592000),
				Hint: "静音持续时间（秒）；封禁为永久"},
			{Key: "warn_expire_days", Label: "警告过期天数", Type: "number", Default: 30, Min: intPtr(1), Max: intPtr(365),
				Hint: "警告记录在此天数后自动清除"},
			{Key: "notify_user", Label: "通知被警告用户", Type: "toggle", Default: true,
				Hint: "是否通过私聊通知被警告的用户"},
		},
	}
}

func (s *WarnSystem) Priority() int { return 2 }

func (s *WarnSystem) Commands() []SkillCommand {
	return []SkillCommand{
		{
			Name:        "warn",
			Description: "警告用户（回复目标消息）",
			AdminOnly:   true,
			Handler:     s.handleWarnAdd,

			Usage:    "/warn [原因]",
			Examples: []string{"/warn 刷屏", "/warn"}},
		{
			Name:        "dwarn",
			Description: "警告 + 删除消息",
			AdminOnly:   true,
			Handler:     s.handleDWarn,

			Usage:    "/dwarn [原因]",
			Examples: []string{"/dwarn 广告"}},
		{
			Name:        "swarn",
			Description: "静默警告（删除命令消息）",
			AdminOnly:   true,
			Handler:     s.handleSWarn,

			Usage:    "/swarn [原因]",
			Examples: []string{"/swarn 违规"}},
		{
			Name:        "warn_remove",
			Description: "减少1次警告",
			AdminOnly:   true,
			Handler:     s.handleWarnRemove,

			Usage:    "/warn_remove",
			Examples: []string{"/warn_remove"}},
		{
			Name:        "warn_list",
			Description: "查看用户警告数（不reply则看自己）",
			AdminOnly:   false,
			Handler:     s.handleWarnList,

			Usage:    "/warn_list",
			Examples: []string{"/warn_list"}},
		{
			Name:        "max_warns",
			Description: "设置封禁阈值（默认3）",
			AdminOnly:   true,
			Handler:     s.handleWarnLimit,

			Usage:    "/warn_limit <次数(1-10)>",
			Examples: []string{"/warn_limit 3"}},
		{
			Name:        "warn_reset",
			Description: "清除用户所有警告",
			AdminOnly:   true,
			Handler:     s.handleWarnReset,

			Usage:    "/warn_reset",
			Examples: []string{"/warn_reset"}},
		{
			Name:        "warn_status",
			Description: "查看警告配置",
			AdminOnly:   false,
			Handler:     s.handleWarnStatus,

			Usage:    "/warn_status",
			Examples: []string{"/warn_status"}},
	}
}

// ============ Redis key 辅助 ============

func warnHashKey(botID string, chatID int64) string {
	return fmt.Sprintf("warns:%s:%d", botID, chatID)
}

// ============ 警告数据结构 ============

type warnRecord struct {
	Count      int      `json:"count"`
	LastWarned string   `json:"last_warned"`
	Reasons    []string `json:"reasons"`
}

// ============ 事件处理 ============

func (s *WarnSystem) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *WarnSystem) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *WarnSystem) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *WarnSystem) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 核心警告逻辑 ============

// addWarn 增加用户警告计数，返回新的计数和是否达到阈值
func (s *WarnSystem) addWarn(ctx SkillContext, userID int64, reason string) (int, bool, error) {
	count, err := ruleengine.ChangeWarning(context.Background(), ctx.Redis, ctx.BotID, ctx.ChatID, userID, reason, s.getAutoExpireDays(ctx.Config), false)
	return count, err == nil && count >= s.getWarnLimit(ctx.Config), err
}

// getWarnRecord 获取用户警告记录
func (s *WarnSystem) getWarnRecord(ctx SkillContext, userID int64) warnRecord {
	cctx := context.Background()
	key := warnHashKey(ctx.BotID, ctx.ChatID)
	field := strconv.FormatInt(userID, 10)

	val, err := ctx.Redis.HGet(cctx, key, field).Result()
	if err != nil {
		return warnRecord{Count: 0, Reasons: []string{}}
	}

	var record warnRecord
	if err := json.Unmarshal([]byte(val), &record); err != nil {
		return warnRecord{Count: 0, Reasons: []string{}}
	}
	if record.Reasons == nil {
		record.Reasons = []string{}
	}
	return record
}

// removeWarn 减少1次警告，最低0
func (s *WarnSystem) removeWarn(ctx SkillContext, userID int64) (int, error) {
	return ruleengine.ChangeWarning(context.Background(), ctx.Redis, ctx.BotID, ctx.ChatID, userID, "", 0, true)
}

// resetWarn 清除用户所有警告
func (s *WarnSystem) resetWarn(ctx SkillContext, userID int64) error {
	cctx := context.Background()
	key := warnHashKey(ctx.BotID, ctx.ChatID)
	field := strconv.FormatInt(userID, 10)

	return ctx.Redis.HDel(cctx, key, field).Err()
}

// executeWarnAction 执行达到阈值的处罚
func (s *WarnSystem) executeWarnAction(ctx SkillContext, targetUser *telebot.User, chat *telebot.Chat) error {
	if ctx.Bot == nil || chat == nil || targetUser == nil {
		return fmt.Errorf("missing Telegram context")
	}

	action := s.getWarnAction(ctx.Config)
	durationStr := s.getWarnDuration(ctx.Config)

	switch action {
	case "mute":
		duration, _ := time.ParseDuration(durationStr)
		restrictUntil := time.Now().Add(duration).Unix()
		memberRestrict := &telebot.ChatMember{
			User: targetUser,
			Rights: telebot.Rights{
				CanSendMessages: false,
				CanSendPolls:    false,
				CanSendOther:    false,
				CanAddPreviews:  false,
			},
			RestrictedUntil: restrictUntil,
		}
		if err := ctx.Bot.Restrict(chat, memberRestrict); err != nil {
			return err
		}
		ctx.Bot.Send(chat, fmt.Sprintf("⛔️ %s 因警告达到阈值已被禁言 %s。", GetUserDisplayName(targetUser), durationStr))

	case "kick":
		if err := ctx.Bot.Unban(chat, targetUser); err != nil {
			return err
		}
		ctx.Bot.Send(chat, fmt.Sprintf("⛔️ %s 因警告达到阈值已被踢出群组。", GetUserDisplayName(targetUser)))

	case "ban":
		memberBan := &telebot.ChatMember{
			User:            targetUser,
			RestrictedUntil: time.Now().Add(367 * 24 * time.Hour).Unix(),
		}
		if err := ctx.Bot.Ban(chat, memberBan); err != nil {
			return err
		}
		ctx.Bot.Send(chat, fmt.Sprintf("⛔️ %s 因警告达到阈值已被永久封禁。", GetUserDisplayName(targetUser)))
	}
	return nil
}

// ============ 命令处理器 ============

// handleWarnAdd 警告用户（回复目标消息）
func (s *WarnSystem) handleWarnAdd(c telebot.Context) error {
	msg := c.Message()
	if msg == nil {
		return nil
	}

	// 检查管理员权限
	if !IsAdmin(c.Bot(), msg.Chat, msg.Sender) {
		return c.Reply("⚠️ 只有管理员可以执行警告操作。")
	}

	// 检查是否回复了消息
	if msg.ReplyTo == nil || msg.ReplyTo.Sender == nil {
		return c.Reply("用法: 回复目标用户的消息并使用 /warn [reason]")
	}

	targetUser := msg.ReplyTo.Sender

	// 不能警告管理员
	if IsAdmin(c.Bot(), msg.Chat, targetUser) {
		return c.Reply("⚠️ 无法警告管理员。")
	}

	// 不能警告自己
	if targetUser.ID == msg.Sender.ID {
		return c.Reply("⚠️ 无法警告自己。")
	}

	// 解析原因
	reason := ""
	args := strings.Fields(msg.Text)
	if len(args) > 1 {
		reason = strings.Join(args[1:], " ")
	}

	ctx := getSkillCtx(c)

	count, reached, err := s.addWarn(ctx, targetUser.ID, reason)
	if err != nil {
		return c.Reply("⚠️ 警告操作失败，请稍后重试。")
	}

	limit := s.getWarnLimit(ctx.Config)

	// 发送警告通知
	notify := fmt.Sprintf("⚠️ %s 你已被警告（%d/%d），原因：%s",
		s.userMention(targetUser), count, limit, reason)
	if reason == "" {
		notify = fmt.Sprintf("⚠️ %s 你已被警告（%d/%d）",
			s.userMention(targetUser), count, limit)
	}
	s.notify(ctx, msg.Chat, targetUser, notify)

	ctx.Logger("warned", "warn-system", fmt.Sprintf("%s 被警告（%d/%d），原因：%s", GetUserDisplayName(targetUser), count, limit, reason))

	// 达到阈值 → 执行处罚
	if reached {
		if err := s.executeWarnAction(ctx, targetUser, msg.Chat); err != nil {
			return c.Reply("⚠️ 已记录警告，但处罚失败，请检查机器人权限。")
		}
		ctx.Logger("punished", "warn-system", fmt.Sprintf("%s 警告达阈值，执行处罚", GetUserDisplayName(targetUser)))
	}

	return nil
}

func (s *WarnSystem) notify(ctx SkillContext, chat *telebot.Chat, user *telebot.User, text string) {
	_, _ = ctx.Bot.Send(chat, text)
	if getBoolConfig(ctx.Config, "notify_user", true) {
		_, _ = ctx.Bot.Send(user, text)
	}
}

// handleDWarn 警告 + 删除消息
func (s *WarnSystem) handleDWarn(c telebot.Context) error {
	msg := c.Message()
	if msg == nil {
		return nil
	}

	// 检查管理员权限
	if !IsAdmin(c.Bot(), msg.Chat, msg.Sender) {
		return c.Reply("⚠️ 只有管理员可以执行警告操作。")
	}

	// 检查是否回复了消息
	if msg.ReplyTo == nil || msg.ReplyTo.Sender == nil {
		return c.Reply("用法: 回复目标用户的消息并使用 /dwarn [reason]")
	}

	targetUser := msg.ReplyTo.Sender

	// 不能警告管理员
	if IsAdmin(c.Bot(), msg.Chat, targetUser) {
		return c.Reply("⚠️ 无法警告管理员。")
	}

	// 不能警告自己
	if targetUser.ID == msg.Sender.ID {
		return c.Reply("⚠️ 无法警告自己。")
	}

	// 解析原因
	reason := ""
	args := strings.Fields(msg.Text)
	if len(args) > 1 {
		reason = strings.Join(args[1:], " ")
	}

	ctx := getSkillCtx(c)

	count, reached, err := s.addWarn(ctx, targetUser.ID, reason)
	if err != nil {
		return c.Reply("⚠️ 警告操作失败，请稍后重试。")
	}

	limit := s.getWarnLimit(ctx.Config)

	// 删除被回复的消息
	_ = c.Bot().Delete(msg.ReplyTo)

	// 发送警告通知
	notify := fmt.Sprintf("⚠️ %s 你已被警告（%d/%d），原因：%s\n（原消息已删除）",
		s.userMention(targetUser), count, limit, reason)
	if reason == "" {
		notify = fmt.Sprintf("⚠️ %s 你已被警告（%d/%d）\n（原消息已删除）",
			s.userMention(targetUser), count, limit)
	}
	s.notify(ctx, msg.Chat, targetUser, notify)

	ctx.Logger("dwarned", "warn-system", fmt.Sprintf("%s 被警告+删消息（%d/%d），原因：%s", GetUserDisplayName(targetUser), count, limit, reason))

	// 达到阈值 → 执行处罚
	if reached {
		if err := s.executeWarnAction(ctx, targetUser, msg.Chat); err != nil {
			return c.Reply("⚠️ 已记录警告，但处罚失败，请检查机器人权限。")
		}
		ctx.Logger("punished", "warn-system", fmt.Sprintf("%s 警告达阈值，执行处罚", GetUserDisplayName(targetUser)))
	}

	return nil
}

// handleSWarn 静默警告（删除命令消息）
func (s *WarnSystem) handleSWarn(c telebot.Context) error {
	msg := c.Message()
	if msg == nil {
		return nil
	}

	// 检查管理员权限
	if !IsAdmin(c.Bot(), msg.Chat, msg.Sender) {
		return c.Reply("⚠️ 只有管理员可以执行警告操作。")
	}

	// 检查是否回复了消息
	if msg.ReplyTo == nil || msg.ReplyTo.Sender == nil {
		return c.Reply("用法: 回复目标用户的消息并使用 /swarn [reason]")
	}

	targetUser := msg.ReplyTo.Sender

	// 不能警告管理员
	if IsAdmin(c.Bot(), msg.Chat, targetUser) {
		return c.Reply("⚠️ 无法警告管理员。")
	}

	// 不能警告自己
	if targetUser.ID == msg.Sender.ID {
		return c.Reply("⚠️ 无法警告自己。")
	}

	// 解析原因
	reason := ""
	args := strings.Fields(msg.Text)
	if len(args) > 1 {
		reason = strings.Join(args[1:], " ")
	}

	ctx := getSkillCtx(c)

	count, reached, err := s.addWarn(ctx, targetUser.ID, reason)
	if err != nil {
		return c.Reply("⚠️ 警告操作失败，请稍后重试。")
	}

	limit := s.getWarnLimit(ctx.Config)

	// 删除命令消息（静默）
	_ = c.Bot().Delete(msg)

	// 私聊通知被警告用户
	notify := fmt.Sprintf("⚠️ 你在群组「%s」中被静默警告（%d/%d），原因：%s",
		msg.Chat.Title, count, limit, reason)
	if reason == "" {
		notify = fmt.Sprintf("⚠️ 你在群组「%s」中被静默警告（%d/%d）",
			msg.Chat.Title, count, limit)
	}
	_, _ = c.Bot().Send(targetUser, notify)

	ctx.Logger("swarned", "warn-system", fmt.Sprintf("%s 被静默警告（%d/%d），原因：%s", GetUserDisplayName(targetUser), count, limit, reason))

	// 达到阈值 → 执行处罚
	if reached {
		if err := s.executeWarnAction(ctx, targetUser, msg.Chat); err != nil {
			return c.Reply("⚠️ 已记录警告，但处罚失败，请检查机器人权限。")
		}
		ctx.Logger("punished", "warn-system", fmt.Sprintf("%s 警告达阈值，执行处罚", GetUserDisplayName(targetUser)))
	}

	return nil
}

// handleWarnRemove 减少1次警告
func (s *WarnSystem) handleWarnRemove(c telebot.Context) error {
	msg := c.Message()
	if msg == nil {
		return nil
	}

	// 检查管理员权限
	if !IsAdmin(c.Bot(), msg.Chat, msg.Sender) {
		return c.Reply("⚠️ 只有管理员可以执行此操作。")
	}

	// 检查是否回复了消息
	if msg.ReplyTo == nil || msg.ReplyTo.Sender == nil {
		return c.Reply("用法: 回复目标用户的消息并使用 /warn_remove")
	}

	targetUser := msg.ReplyTo.Sender

	ctx := getSkillCtx(c)

	count, err := s.removeWarn(ctx, targetUser.ID)
	if err != nil {
		return c.Reply("⚠️ 操作失败，请稍后重试。")
	}

	ctx.Logger("warn_removed", "warn-system", fmt.Sprintf("%s 警告减少1次，当前：%d", GetUserDisplayName(targetUser), count))

	return c.Reply(fmt.Sprintf("✅ %s 的警告已减少1次，当前警告数：%d", GetUserDisplayName(targetUser), count))
}

// handleWarnList 查看用户警告数（不reply则看自己）
func (s *WarnSystem) handleWarnList(c telebot.Context) error {
	msg := c.Message()
	if msg == nil {
		return nil
	}

	ctx := getSkillCtx(c)

	var targetUser *telebot.User
	if msg.ReplyTo != nil && msg.ReplyTo.Sender != nil {
		targetUser = msg.ReplyTo.Sender
	} else {
		targetUser = msg.Sender
	}

	record := s.getWarnRecord(ctx, targetUser.ID)
	limit := s.getWarnLimit(ctx.Config)

	var lastWarned string
	if record.LastWarned != "" {
		if t, err := time.Parse(time.RFC3339, record.LastWarned); err == nil {
			lastWarned = t.Format("2006-01-02 15:04:05")
		} else {
			lastWarned = record.LastWarned
		}
	} else {
		lastWarned = "无"
	}

	reasons := "无"
	if len(record.Reasons) > 0 {
		reasons = strings.Join(record.Reasons, "、")
	}

	status := fmt.Sprintf(
		"📋 警告记录 - %s:\n"+
			"• 当前警告: %d/%d\n"+
			"• 最近警告时间: %s\n"+
			"• 警告原因: %s",
		GetUserDisplayName(targetUser),
		record.Count,
		limit,
		lastWarned,
		reasons,
	)

	return c.Reply(status)
}

// handleWarnLimit 设置封禁阈值
func (s *WarnSystem) handleWarnLimit(c telebot.Context) error {
	msg := c.Message()
	if msg == nil {
		return nil
	}

	// 检查管理员权限
	if !IsAdmin(c.Bot(), msg.Chat, msg.Sender) {
		return c.Reply("⚠️ 只有管理员可以执行此操作。")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /warn_limit <n>\n\nn 为封禁阈值（默认3）")
	}

	n, err := strconv.Atoi(args[1])
	if err != nil || n < 1 || n > 10 {
		return c.Reply("请输入 1-10 之间的有效数字。")
	}

	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"max_warns": n}); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 警告阈值已设为 %d", n))
}

// handleWarnReset 清除用户所有警告
func (s *WarnSystem) handleWarnReset(c telebot.Context) error {
	msg := c.Message()
	if msg == nil {
		return nil
	}

	// 检查管理员权限
	if !IsAdmin(c.Bot(), msg.Chat, msg.Sender) {
		return c.Reply("⚠️ 只有管理员可以执行此操作。")
	}

	// 检查是否回复了消息
	if msg.ReplyTo == nil || msg.ReplyTo.Sender == nil {
		return c.Reply("用法: 回复目标用户的消息并使用 /warn_reset")
	}

	targetUser := msg.ReplyTo.Sender

	ctx := getSkillCtx(c)

	if err := s.resetWarn(ctx, targetUser.ID); err != nil {
		return c.Reply("⚠️ 操作失败，请稍后重试。")
	}

	ctx.Logger("warn_reset", "warn-system", fmt.Sprintf("%s 警告已全部清除", GetUserDisplayName(targetUser)))

	return c.Reply(fmt.Sprintf("✅ %s 的所有警告已清除", GetUserDisplayName(targetUser)))
}

// handleWarnStatus 查看警告配置
func (s *WarnSystem) handleWarnStatus(c telebot.Context) error {
	config := getSkillCtx(c).Config

	limit := s.getWarnLimit(config)
	action := s.getWarnAction(config)
	duration := s.getWarnDuration(config)
	expireDays := s.getAutoExpireDays(config)

	actionLabels := map[string]string{
		"mute": "禁言",
		"kick": "踢出",
		"ban":  "封禁",
	}

	status := fmt.Sprintf(
		"⚠️ 警告系统配置状态:\n"+
			"• 警告阈值: %d 次\n"+
			"• 处罚动作: %s\n"+
			"• 处罚时长: %s\n"+
			"• 警告自动过期: %d 天",
		limit,
		actionLabels[action],
		duration,
		expireDays,
	)

	return c.Reply(status)
}

// ============ 配置辅助 ============

func (s *WarnSystem) getWarnLimit(config map[string]interface{}) int {
	if v, ok := config["max_warns"].(float64); ok && v > 0 {
		return int(v)
	}
	if v, ok := config["max_warns"].(int); ok && v > 0 {
		return v
	}
	return 3
}

func (s *WarnSystem) getWarnAction(config map[string]interface{}) string {
	if v, ok := config["punish_action"].(string); ok && (v == "mute" || v == "kick" || v == "ban") {
		return v
	}
	return "mute"
}

func (s *WarnSystem) getWarnDuration(config map[string]interface{}) string {
	return (time.Duration(getIntConfig(config, "punish_duration", 3600)) * time.Second).String()
}

func (s *WarnSystem) getAutoExpireDays(config map[string]interface{}) int {
	if v, ok := config["warn_expire_days"].(float64); ok && v > 0 {
		return int(v)
	}
	if v, ok := config["warn_expire_days"].(int); ok && v > 0 {
		return v
	}
	return 30
}

// userMention 生成用户提及文本
func (s *WarnSystem) userMention(user *telebot.User) string {
	if user.Username != "" {
		return "@" + user.Username
	}
	return GetUserDisplayName(user)
}
