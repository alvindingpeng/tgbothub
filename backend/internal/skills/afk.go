package skills

// AFK 离开键盘技能
// 功能: 用户设置离开状态，被 @提及时自动回复原因和时间
// 类别: member
// 命令: afk (user), unafk (user), afk_list (user)

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// AFK 离开键盘技能
type AFK struct{}

// afkEntry 存储在 Redis 中的 AFK 状态
type afkEntry struct {
	Username string `json:"username"`
	Reason   string `json:"reason"`
	SetAt    int64  `json:"set_at"`
}

func (s *AFK) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "afk",
		Name:        "AFK 系统",
		Description: "设置离开状态 · 被 @提及时自动回复原因和离开时长",
		Category:    "member",
		Icon:        "moon",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "auto_clear_hours", Label: "自动清除时间(小时)", Type: "number", Default: 72, Min: intPtr(1), Max: intPtr(168), Hint: "超过此时间自动清除 AFK 状态"},
			{Key: "reply_template", Label: "回复模板", Type: "text", Default: "💤 {user} 当前不在 ({reason})，已离开 {duration}", Placeholder: "支持占位符: {user} {reason} {duration}", Hint: "提及 AFK 用户时的自动回复模板"},
		},
	}
}

func (s *AFK) Priority() int { return 3 }

func (s *AFK) Commands() []SkillCommand {
	return []SkillCommand{
		{
			Name:        "afk",
			Description: "设置离开状态 /afk [原因]",
			AdminOnly:   false,
			Handler:     s.handleSetAFK,

			Usage:    "/afk [原因]",
			Examples: []string{"/afk 去吃饭", "/afk"}},
		{
			Name:        "unafk",
			Description: "清除自己的离开状态 /unafk",
			AdminOnly:   false,
			Handler:     s.handleUnAFK,

			Usage:    "/unafk",
			Examples: []string{"/unafk"}},
		{
			Name:        "afk_list",
			Description: "查看所有离开的用户 /afk_list",
			AdminOnly:   false,
			Handler:     s.handleAFKList,

			Usage:    "/afk_list",
			Examples: []string{"/afk_list"}},
	}
}

func (s *AFK) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg.Text == "" || msg.Chat == nil || msg.Sender == nil || ctx.Redis == nil {
		return nil
	}

	key := fmt.Sprintf("afk:%s:%d", ctx.BotID, msg.Chat.ID)
	cctx := context.Background()

	// 1. 检查发送者是否处于 AFK 状态 — 如果是，自动清除（回来了）
	senderKey := fmt.Sprintf("%d", msg.Sender.ID)
	val, err := ctx.Redis.HGet(cctx, key, senderKey).Result()
	if err == nil && val != "" {
		var entry afkEntry
		if json.Unmarshal([]byte(val), &entry) == nil {
			ctx.Redis.HDel(cctx, key, senderKey)
			if ctx.Bot != nil {
				duration := FormatTimeAgo(time.Since(time.Unix(entry.SetAt, 0)))
				ctx.Bot.Send(msg.Chat, fmt.Sprintf("👋 %s 回来了！已离开 %s", GetUserDisplayName(msg.Sender), duration))
			}
		}
	}

	// 2. 检查消息中是否 @提及了 AFK 用户
	for _, entity := range msg.Entities {
		if entity.Type != telebot.EntityMention {
			continue
		}

		// 提取被提及的用户名（包含 @ 前缀）
		mentionedUsername := msg.EntityText(entity)
		if mentionedUsername == "" {
			continue
		}

		// 去掉 @ 前缀后查找
		lookupName := strings.TrimPrefix(mentionedUsername, "@")
		entry, found := s.findAFKByUsername(ctx.Redis, key, lookupName)
		if !found {
			continue
		}

		// 用模板回复
		template := getAFKReplyTemplate(ctx.Config)
		duration := FormatTimeAgo(time.Since(time.Unix(entry.SetAt, 0)))
		reply := strings.NewReplacer(
			"{user}", mentionedUsername,
			"{reason}", entry.Reason,
			"{duration}", duration,
		).Replace(template)

		if ctx.Bot != nil {
			ctx.Bot.Send(msg.Chat, reply)
		}
	}

	return nil
}

func (s *AFK) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *AFK) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *AFK) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 命令处理器 ============

func (s *AFK) handleSetAFK(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil || msg.Sender == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试。")
	}

	reason := ""
	args := strings.Fields(msg.Text)
	if len(args) > 1 {
		reason = strings.Join(args[1:], " ")
	}
	if reason == "" {
		reason = "未说明原因"
	}

	entry := afkEntry{
		Username: msg.Sender.Username,
		Reason:   reason,
		SetAt:    time.Now().Unix(),
	}
	data, _ := json.Marshal(entry)

	key := fmt.Sprintf("afk:%s:%d", skillCtx.BotID, msg.Chat.ID)
	field := fmt.Sprintf("%d", msg.Sender.ID)
	ctx := context.Background()
	skillCtx.Redis.HSet(ctx, key, field, string(data))

	// 设置自动清除过期
	clearHours := getAutoClearHours(skillCtx.Config)
	skillCtx.Redis.Expire(ctx, key, time.Duration(clearHours)*time.Hour)

	displayName := GetUserDisplayName(msg.Sender)
	return c.Reply(fmt.Sprintf("💤 %s 已离开: %s", displayName, reason))
}

func (s *AFK) handleUnAFK(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil || msg.Sender == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试。")
	}

	key := fmt.Sprintf("afk:%s:%d", skillCtx.BotID, msg.Chat.ID)
	field := fmt.Sprintf("%d", msg.Sender.ID)
	ctx := context.Background()

	val, err := skillCtx.Redis.HGet(ctx, key, field).Result()
	if err != nil || val == "" {
		return c.Reply("你当前不在 AFK 状态。")
	}

	skillCtx.Redis.HDel(ctx, key, field)

	var entry afkEntry
	duration := ""
	if json.Unmarshal([]byte(val), &entry) == nil {
		duration = FormatTimeAgo(time.Since(time.Unix(entry.SetAt, 0)))
	}

	displayName := GetUserDisplayName(msg.Sender)
	return c.Reply(fmt.Sprintf("👋 %s 回来了！已离开 %s", displayName, duration))
}

func (s *AFK) handleAFKList(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试。")
	}

	key := fmt.Sprintf("afk:%s:%d", skillCtx.BotID, msg.Chat.ID)
	ctx := context.Background()

	all, err := skillCtx.Redis.HGetAll(ctx, key).Result()
	if err != nil || len(all) == 0 {
		return c.Reply("📋 当前没有 AFK 用户。")
	}

	var sb strings.Builder
	sb.WriteString("📋 *AFK 用户列表*\n\n")
	now := time.Now()
	for _, val := range all {
		var entry afkEntry
		if json.Unmarshal([]byte(val), &entry) != nil {
			continue
		}
		duration := FormatTimeAgo(now.Sub(time.Unix(entry.SetAt, 0)))
		name := entry.Username
		if name == "" {
			name = "未知用户"
		} else {
			name = "@" + name
		}
		sb.WriteString(fmt.Sprintf("• %s — %s（已离开 %s）\n", name, entry.Reason, duration))
	}

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

// ============ 内部辅助 ============

// findAFKByUsername 遍历 Redis hash 查找匹配用户名的 AFK 条目
func (s *AFK) findAFKByUsername(rdb *redis.Client, key, username string) (afkEntry, bool) {
	var result afkEntry
	found := false

	all, err := rdb.HGetAll(context.Background(), key).Result()
	if err != nil {
		return result, false
	}

	for _, val := range all {
		var entry afkEntry
		if json.Unmarshal([]byte(val), &entry) != nil {
			continue
		}
		if strings.EqualFold(entry.Username, username) {
			result = entry
			found = true
			break
		}
	}

	return result, found
}

// getAutoClearHours 从配置获取自动清除小时数
func getAutoClearHours(config map[string]interface{}) int {
	if h := getIntConfig(config, "auto_clear_hours", 72); h > 0 {
		return h
	}
	return 72
}

// getAFKReplyTemplate 从配置获取回复模板
func getAFKReplyTemplate(config map[string]interface{}) string {
	if t, ok := config["reply_template"].(string); ok && t != "" {
		return t
	}
	return "💤 {user} 当前不在 ({reason})，已离开 {duration}"
}
