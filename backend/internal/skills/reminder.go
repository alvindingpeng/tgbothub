package skills

// Reminder 提醒系统技能
// 功能: 用户设置个人提醒，到时间 bot 发送提醒消息
// 类别: engagement
// 命令: remind (user), remind_list (user), remind_cancel (user)
//
// 注意: 与定时消息类似，本技能采用"惰性求值"方式触发提醒。
// 每次 HandleMessage 被调用时检查是否有到期提醒。
// 活跃群组延迟很小，不活跃群组可能略有延迟。

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// ReminderEntry 提醒条目
type ReminderEntry struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Text     string `json:"text"`
	RemindAt int64  `json:"remind_at"` // unix timestamp
}

// Reminder 提醒系统技能
type Reminder struct{}

func (s *Reminder) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "reminder",
		Name:        "提醒系统",
		Description: "个人定时提醒 · 到时间自动 @你 · 支持相对/绝对时间",
		Category:    "engagement",
		Icon:        "bell",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "max_reminders", Label: "最大提醒数", Type: "number", Default: 20,
				Min: intPtr(1), Max: intPtr(100), Hint: "每个群组最多可创建的提醒数量"},
			{Key: "reminder_prefix", Label: "提醒前缀", Type: "text", Default: "⏰ 提醒",
				Hint: "提醒消息的前缀文案", Placeholder: "⏰ 提醒"},
		},
	}
}

func (s *Reminder) Priority() int { return 5 }

func (s *Reminder) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "remind", Description: "设置提醒 /remind <时间> <内容>", AdminOnly: false, Handler: s.handleRemind},
		{Name: "remind_list", Description: "查看我的提醒列表", AdminOnly: false, Handler: s.handleList},
		{Name: "remind_cancel", Description: "取消提醒 /remind_cancel <序号>", AdminOnly: false, Handler: s.handleCancel},
	}
}

// ============ 消息处理（惰性求值） ============

func (s *Reminder) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg == nil || msg.Chat == nil || ctx.Redis == nil {
		return nil
	}

	// 惰性求值: 检查并发放到期提醒
	s.checkAndSendDue(ctx, msg.Chat)
	return nil
}

func (s *Reminder) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *Reminder) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Reminder) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 核心逻辑 ============

// checkAndSendDue 检查并发送到期的提醒
// Redis sorted set: reminders:{botID}:{chatID}, score=unix_timestamp, member=JSON{userID, username, text, remind_at}
func (s *Reminder) checkAndSendDue(ctx SkillContext, chat *telebot.Chat) {
	key := s.redisKey(ctx.BotID, ctx.ChatID)
	cctx := context.Background()
	now := float64(time.Now().Unix())

	// 获取所有 score <= now 的提醒
	results, err := ctx.Redis.ZRangeByScore(cctx, key, &redis.ZRangeBy{
		Min: "-inf",
		Max: fmt.Sprintf("%d", int(now)),
	}).Result()
	if err != nil || len(results) == 0 {
		return
	}

	prefix := getStringConfig(ctx.Config, "reminder_prefix", "⏰ 提醒")

	for _, member := range results {
		var entry ReminderEntry
		if err := json.Unmarshal([]byte(member), &entry); err != nil {
			continue
		}

		// 构建提醒消息，@对应用户
		mention := fmt.Sprintf("[%s](tg://user?id=%d)", escapeMarkdown(entry.Username), entry.UserID)
		remindTime := time.Unix(entry.RemindAt, 0).Format("2006-01-02 15:04")

		msgText := fmt.Sprintf("%s %s\n\n📝 %s\n⏰ 设定时间: %s",
			prefix,
			mention,
			escapeMarkdown(entry.Text),
			remindTime,
		)

		if ctx.Bot != nil {
			_, _ = ctx.Bot.Send(chat, msgText, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
		}

		ctx.Logger("sent", "reminder", fmt.Sprintf("提醒已发送给 %s: %s", entry.Username, entry.Text))
	}

	// 移除已发送的提醒
	ctx.Redis.ZRemRangeByScore(cctx, key, "-inf", fmt.Sprintf("%d", int(now)))
}

// parseReminderTime 解析提醒时间参数
// 支持: "30m" (30分钟), "2h" (2小时), "1d" (1天), "HH:MM" (今天指定时间)
func (s *Reminder) parseReminderTime(arg string) (int64, error) {
	now := time.Now()

	// 相对时间: Nm, Nh, Nd
	if len(arg) >= 2 {
		suffix := arg[len(arg)-1]
		numStr := arg[:len(arg)-1]
		num, err := strconv.Atoi(numStr)
		if err == nil && num > 0 {
			switch suffix {
			case 'm':
				return now.Add(time.Duration(num) * time.Minute).Unix(), nil
			case 'h':
				return now.Add(time.Duration(num) * time.Hour).Unix(), nil
			case 'd':
				return now.AddDate(0, 0, num).Unix(), nil
			}
		}
	}

	// 绝对时间: HH:MM (今天指定时间，已过则明天)
	t, err := time.ParseInLocation("15:04", arg, time.Local)
	if err == nil {
		next := time.Date(now.Year(), now.Month(), now.Day(),
			t.Hour(), t.Minute(), 0, 0, time.Local)
		if next.Before(now) {
			next = next.AddDate(0, 0, 1)
		}
		return next.Unix(), nil
	}

	return 0, fmt.Errorf("无法解析时间格式，支持: 30m, 2h, 1d, HH:MM")
}

// ============ 命令处理器 ============

func (s *Reminder) handleRemind(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil || msg.Sender == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	args := strings.SplitN(msg.Text, " ", 3)
	if len(args) < 3 {
		help := "用法: `/remind <时间> <内容>`\n\n" +
			"时间格式:\n" +
			"• `30m` — 30分钟后\n" +
			"• `2h` — 2小时后\n" +
			"• `1d` — 1天后\n" +
			"• `HH:MM` — 今天指定时间（已过则明天）\n\n" +
			"示例:\n" +
			"`/remind 30m 开会了`\n" +
			"`/remind 2h 提交报告`\n" +
			"`/remind 14:30 下午开会`"
		return c.Reply(help, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	timeArg := args[1]
	text := args[2]
	if text == "" {
		return c.Reply("⚠️ 提醒内容不能为空")
	}

	// 解析时间
	remindAt, err := s.parseReminderTime(timeArg)
	if err != nil {
		return c.Reply("⚠️ " + err.Error())
	}

	// 检查数量限制
	maxReminders := getIntConfig(skillCtx.Config, "max_reminders", 20)
	count := s.getReminderCount(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if count >= int64(maxReminders) {
		return c.Reply(fmt.Sprintf("⚠️ 已达到最大提醒数 (%d)", maxReminders))
	}

	// 创建提醒
	entry := ReminderEntry{
		UserID:   msg.Sender.ID,
		Username: GetUserDisplayName(msg.Sender),
		Text:     text,
		RemindAt: remindAt,
	}

	member, _ := json.Marshal(entry)
	key := s.redisKey(skillCtx.BotID, skillCtx.ChatID)
	if err := skillCtx.Redis.ZAdd(context.Background(), key, redis.Z{
		Score:  float64(remindAt),
		Member: string(member),
	}).Err(); err != nil {
		return c.Reply("⚠️ 设置失败: " + err.Error())
	}

	remindTime := time.Unix(remindAt, 0)
	reply := fmt.Sprintf(
		"✅ *提醒已设置*\n\n"+
			"📝 内容: %s\n"+
			"⏰ 时间: %s\n"+
			"⏳ 距离提醒: %s",
		escapeMarkdown(text),
		remindTime.Format("2006-01-02 15:04"),
		formatDuration(time.Until(remindTime)),
	)

	return c.Reply(reply, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Reminder) handleList(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil || msg.Sender == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	// 获取该用户的所有提醒
	key := s.redisKey(skillCtx.BotID, skillCtx.ChatID)
	results, err := skillCtx.Redis.ZRangeWithScores(context.Background(), key, 0, -1).Result()
	if err != nil || len(results) == 0 {
		return c.Reply("📭 你还没有设置提醒\n使用 `/remind <时间> <内容>` 设置", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	// 筛选当前用户的提醒
	var userReminders []struct {
		entry ReminderEntry
		score float64
	}
	for _, z := range results {
		var entry ReminderEntry
		if err := json.Unmarshal([]byte(z.Member.(string)), &entry); err != nil {
			continue
		}
		if entry.UserID == msg.Sender.ID {
			userReminders = append(userReminders, struct {
				entry ReminderEntry
				score float64
			}{entry, z.Score})
		}
	}

	if len(userReminders) == 0 {
		return c.Reply("📭 你还没有设置提醒\n使用 `/remind <时间> <内容>` 设置", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("🔔 *我的提醒 (%d)*\n\n", len(userReminders)))

	for i, r := range userReminders {
		remindTime := time.Unix(int64(r.score), 0)
		text := r.entry.Text
		if len(text) > 30 {
			text = text[:30] + "..."
		}
		sb.WriteString(fmt.Sprintf(
			"%d. %s\n   ⏰ %s (%s)\n\n",
			i+1,
			escapeMarkdown(text),
			remindTime.Format("2006-01-02 15:04"),
			formatDuration(time.Until(remindTime)),
		))
	}

	sb.WriteString("取消: `/remind_cancel <序号>`")

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Reminder) handleCancel(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil || msg.Sender == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: `/remind_cancel <序号>`\n使用 `/remind_list` 查看序号", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	index, err := strconv.Atoi(args[1])
	if err != nil || index < 1 {
		return c.Reply("⚠️ 请输入有效的序号")
	}

	// 获取用户提醒列表
	key := s.redisKey(skillCtx.BotID, skillCtx.ChatID)
	results, err := skillCtx.Redis.ZRangeWithScores(context.Background(), key, 0, -1).Result()
	if err != nil {
		return c.Reply("⚠️ 获取提醒列表失败")
	}

	// 找到对应序号的用户提醒
	currentIndex := 0
	var targetMember string
	for _, z := range results {
		var entry ReminderEntry
		if err := json.Unmarshal([]byte(z.Member.(string)), &entry); err != nil {
			continue
		}
		if entry.UserID == msg.Sender.ID {
			currentIndex++
			if currentIndex == index {
				targetMember = z.Member.(string)
				break
			}
		}
	}

	if targetMember == "" {
		return c.Reply(fmt.Sprintf("⚠️ 序号超出范围，你共有 %d 条提醒", currentIndex))
	}

	// 从 sorted set 中移除
	removed, err := skillCtx.Redis.ZRem(context.Background(), key, targetMember).Result()
	if err != nil || removed == 0 {
		return c.Reply("⚠️ 取消失败，请稍后重试")
	}

	return c.Reply("✅ 提醒已取消")
}

// ============ Redis 辅助 ============

func (s *Reminder) redisKey(botID string, chatID int64) string {
	return fmt.Sprintf("reminders:%s:%d", botID, chatID)
}

func (s *Reminder) getReminderCount(rdb *redis.Client, botID string, chatID int64) int64 {
	key := s.redisKey(botID, chatID)
	count, err := rdb.ZCard(context.Background(), key).Result()
	if err != nil {
		return 0
	}
	return count
}

// formatDuration 格式化时间差为中文
func formatDuration(d time.Duration) string {
	if d < 0 {
		return "已到期"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d分钟后", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d小时后", int(d.Hours()))
	}
	return fmt.Sprintf("%d天后", int(d.Hours()/24))
}
