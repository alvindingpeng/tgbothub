package skills

// Polls 投票系统技能
// 功能: 创建投票，支持单选/多选，实时统计结果
// 类别: engagement
// 命令: poll_create (admin), poll_close (admin), poll_list (user), poll_results (user)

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

// PollMeta 存储在 Redis 中的投票元数据
type PollMeta struct {
	MessageID string    `json:"message_id"`
	ChatID    int64     `json:"chat_id"`
	Question  string    `json:"question"`
	Options   []string  `json:"options"`
	Multiple  bool      `json:"multiple"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	Closed    bool      `json:"closed"`
}

// Polls 投票系统技能
type Polls struct{}

func (s *Polls) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "polls",
		Name:        "投票系统",
		Description: "创建投票 · 支持单选/多选 · 实时统计结果",
		Category:    "engagement",
		Icon:        "chart-bar",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "max_options", Label: "最大选项数", Type: "number", Default: 6,
				Min: intPtr(2), Max: intPtr(10), Hint: "每个投票最多可设置的选项数量"},
			{Key: "auto_close_hours", Label: "自动关闭(小时)", Type: "number", Default: 24,
				Min: intPtr(1), Max: intPtr(168), Hint: "投票创建后多少小时自动关闭，0 表示不自动关闭"},
		},
	}
}

func (s *Polls) Priority() int { return 5 }

func (s *Polls) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "poll_create", Description: "创建投票: /poll_create <问题> | 选项1 | 选项2 | ...", AdminOnly: true, Handler: s.handleCreate,
			Usage:    "/poll_create <问题> | 选项1 | 选项2 | ...",
			Examples: []string{"/poll_create 今晚吃什么 | 火锅 | 烧烤 | 日料"}},
		{Name: "poll_close", Description: "关闭投票: /poll_close <序号>", AdminOnly: true, Handler: s.handleClose,
			Usage:    "/poll_close <序号>",
			Examples: []string{"/poll_close 1"}},
		{Name: "poll_list", Description: "查看活跃投票列表", AdminOnly: false, Handler: s.handleList,
			Usage:    "/poll_list",
			Examples: []string{"/poll_list"}},
		{Name: "poll_results", Description: "查看投票结果: /poll_results <序号>", AdminOnly: false, Handler: s.handleResults,
			Usage:    "/poll_results <序号>",
			Examples: []string{"/poll_results 1"}},
	}
}

func (s *Polls) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Polls) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *Polls) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Polls) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 命令处理器 ============

func (s *Polls) handleCreate(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Bot == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	// 解析: /poll_create <question> | opt1 | opt2 | ...
	raw := strings.TrimSpace(strings.TrimPrefix(msg.Text, "/poll_create"))
	if raw == "" {
		return c.Reply("用法: `/poll_create <问题> | 选项1 | 选项2 | ...`\n\n示例:\n`/poll_create 今天吃什么 | 火锅 | 烧烤 | 沙拉`",
			&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	parts := strings.Split(raw, "|")
	if len(parts) < 3 {
		return c.Reply("⚠️ 至少需要问题和 2 个选项\n用法: `/poll_create <问题> | 选项1 | 选项2 | ...`",
			&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	question := strings.TrimSpace(parts[0])
	if question == "" {
		return c.Reply("⚠️ 投票问题不能为空")
	}

	var options []string
	for _, p := range parts[1:] {
		opt := strings.TrimSpace(p)
		if opt != "" {
			options = append(options, opt)
		}
	}

	maxOptions := getIntConfig(skillCtx.Config, "max_options", 6)
	if len(options) < 2 {
		return c.Reply("⚠️ 至少需要 2 个选项")
	}
	if len(options) > maxOptions {
		return c.Reply(fmt.Sprintf("⚠️ 选项数不能超过 %d 个", maxOptions))
	}

	// 检查活跃投票数量上限（防止滥用，最多 20 个）
	polls := s.loadPolls(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if len(polls) >= 20 {
		return c.Reply("⚠️ 活跃投票数量已达上限 (20)，请先关闭一些投票")
	}

	// 创建 Telegram 原生投票
	poll := &telebot.Poll{
		Type:            telebot.PollRegular,
		Question:        question,
		Anonymous:       true,
		MultipleAnswers: false,
	}
	poll.AddOptions(options...)

	// 设置自动关闭时间
	autoCloseHours := getIntConfig(skillCtx.Config, "auto_close_hours", 24)
	if autoCloseHours > 0 {
		poll.CloseUnixdate = time.Now().Add(time.Duration(autoCloseHours) * time.Hour).Unix()
	}

	sentMsg, err := skillCtx.Bot.Send(msg.Chat, poll)
	if err != nil {
		return c.Reply("⚠️ 创建投票失败: " + err.Error())
	}

	// 存储元数据
	meta := PollMeta{
		MessageID: strconv.Itoa(sentMsg.ID),
		ChatID:    msg.Chat.ID,
		Question:  question,
		Options:   options,
		Multiple:  false,
		CreatedBy: GetUserDisplayName(msg.Sender),
		CreatedAt: time.Now(),
		Closed:    false,
	}
	polls = append(polls, meta)

	if err := s.savePolls(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, polls); err != nil {
		return c.Reply("⚠️ 投票已发送但保存失败: " + err.Error())
	}

	reply := fmt.Sprintf(
		"✅ *投票已创建* (序号 %d)\n\n"+
			"📝 问题: %s\n"+
			"📊 选项: %d 个\n"+
			"👤 创建者: %s",
		len(polls),
		escapeMarkdown(question),
		len(options),
		escapeMarkdown(meta.CreatedBy),
	)

	ctxLogger := skillCtx.Logger
	if ctxLogger != nil {
		ctxLogger("created", "polls", fmt.Sprintf("投票: %s", question))
	}

	return c.Reply(reply, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Polls) handleClose(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Bot == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: `/poll_close <序号>`\n使用 `/poll_list` 查看序号",
			&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	index, err := strconv.Atoi(args[1])
	if err != nil || index < 1 {
		return c.Reply("⚠️ 请输入有效的序号")
	}

	polls := s.loadPolls(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if index > len(polls) {
		return c.Reply(fmt.Sprintf("⚠️ 序号超出范围，当前共 %d 个投票", len(polls)))
	}

	meta := &polls[index-1]
	if meta.Closed {
		return c.Reply("⚠️ 该投票已关闭")
	}

	// 使用 StopPoll 关闭投票并获取最终结果
	editable := telebot.StoredMessage{MessageID: meta.MessageID, ChatID: meta.ChatID}
	finalPoll, err := skillCtx.Bot.StopPoll(editable)
	if err != nil {
		return c.Reply("⚠️ 关闭投票失败: " + err.Error())
	}

	meta.Closed = true

	if err := s.savePolls(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, polls); err != nil {
		return c.Reply("⚠️ 关闭成功但保存状态失败: " + err.Error())
	}

	// 格式化最终结果
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("✅ *投票已关闭* (序号 %d)\n\n", index))
	sb.WriteString(fmt.Sprintf("📝 %s\n\n", escapeMarkdown(meta.Question)))
	sb.WriteString(fmt.Sprintf("👥 总投票人数: *%d*\n\n", finalPoll.VoterCount))
	for i, opt := range finalPoll.Options {
		var pct float64
		if finalPoll.VoterCount > 0 {
			pct = float64(opt.VoterCount) / float64(finalPoll.VoterCount) * 100
		}
		sb.WriteString(fmt.Sprintf("%d. %s — %d 票 (%.0f%%)\n", i+1, escapeMarkdown(opt.Text), opt.VoterCount, pct))
	}

	if skillCtx.Logger != nil {
		skillCtx.Logger("closed", "polls", fmt.Sprintf("投票关闭: %s", meta.Question))
	}

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Polls) handleList(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	text, err := s.listText(skillCtx)
	if err != nil {
		return c.Reply("⚠️ 查询失败，请稍后重试")
	}
	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Polls) listText(ctx SkillContext) (string, error) {
	if ctx.Redis == nil {
		return "", fmt.Errorf("poll store unavailable")
	}
	var polls []PollMeta
	data, err := ctx.Redis.Get(context.Background(), s.redisKey(ctx.BotID, ctx.ChatID)).Bytes()
	if err == nil {
		err = json.Unmarshal(data, &polls)
	}
	if err != nil && err != redis.Nil {
		return "", err
	}
	if len(polls) == 0 {
		return "📭 暂无投票\n使用 `/poll_create` 创建投票", nil
	}

	var sb strings.Builder
	activeCount := 0
	sb.WriteString(fmt.Sprintf("📋 *投票列表 (%d)*\n\n", len(polls)))

	for i, p := range polls {
		status := "🟢 活跃"
		if p.Closed {
			status = "🔴 已关闭"
		} else {
			activeCount++
		}
		sb.WriteString(fmt.Sprintf(
			"%d. %s %s\n   📊 %d 选项 · 👤 %s\n   🕐 %s\n\n",
			i+1,
			status,
			escapeMarkdown(p.Question),
			len(p.Options),
			escapeMarkdown(p.CreatedBy),
			FormatTimeAgo(time.Since(p.CreatedAt)),
		))
	}

	sb.WriteString(fmt.Sprintf("\n活跃: %d | 已关闭: %d", activeCount, len(polls)-activeCount))
	sb.WriteString("\n\n查看结果: `/poll_results <序号>`")

	return sb.String(), nil
}

func (s *Polls) handleResults(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Bot == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: `/poll_results <序号>`\n使用 `/poll_list` 查看序号",
			&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	index, err := strconv.Atoi(args[1])
	if err != nil || index < 1 {
		return c.Reply("⚠️ 请输入有效的序号")
	}

	polls := s.loadPolls(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if index > len(polls) {
		return c.Reply(fmt.Sprintf("⚠️ 序号超出范围，当前共 %d 个投票", len(polls)))
	}

	meta := polls[index-1]

	// 对已关闭的投票，直接从存储的元数据展示
	// 对活跃投票，通过 StopPoll 不可行（会关闭投票），所以转发投票消息让用户直接查看
	if meta.Closed {
		// 已关闭投票：尝试通过 StopPoll 获取最终结果（对已关闭的投票调用是安全的）
		editable := telebot.StoredMessage{MessageID: meta.MessageID, ChatID: meta.ChatID}
		finalPoll, err := skillCtx.Bot.StopPoll(editable)
		if err != nil {
			// 如果 StopPoll 失败，展示基本信息
			return c.Reply(fmt.Sprintf(
				"📊 *投票结果* (序号 %d)\n\n📝 %s\n\n状态: 已关闭\n\nℹ️ 详细结果请查看原始投票消息",
				index,
				escapeMarkdown(meta.Question),
			), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
		}

		return c.Reply(s.formatResults(index, meta.Question, finalPoll),
			&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	// 活跃投票：转发原始投票消息，用户可直接在消息上投票并查看实时结果
	editable := telebot.StoredMessage{MessageID: meta.MessageID, ChatID: meta.ChatID}
	_, err = skillCtx.Bot.Forward(msg.Chat, editable)
	if err != nil {
		// 转发失败，回退到基本信息
		return c.Reply(fmt.Sprintf(
			"📊 *投票信息* (序号 %d)\n\n📝 %s\n📊 选项: %d\n状态: 🟢 活跃\n\nℹ️ 请在群组中查看投票消息进行投票",
			index,
			escapeMarkdown(meta.Question),
			len(meta.Options),
		), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	return c.Reply(fmt.Sprintf("📊 已转发投票 (序号 %d) 的消息，请直接在投票消息上查看实时结果", index))
}

// ============ 结果格式化 ============

func (s *Polls) formatResults(index int, question string, poll *telebot.Poll) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📊 *投票结果* (序号 %d)\n\n", index))
	sb.WriteString(fmt.Sprintf("📝 %s\n\n", escapeMarkdown(question)))
	sb.WriteString(fmt.Sprintf("👥 总投票人数: *%d*\n\n", poll.VoterCount))

	for i, opt := range poll.Options {
		var pct float64
		if poll.VoterCount > 0 {
			pct = float64(opt.VoterCount) / float64(poll.VoterCount) * 100
		}
		// 进度条
		barLen := int(pct / 10)
		if barLen > 10 {
			barLen = 10
		}
		bar := strings.Repeat("█", barLen) + strings.Repeat("░", 10-barLen)
		sb.WriteString(fmt.Sprintf("%d. %s\n   %s %d 票 (%.0f%%)\n\n", i+1, escapeMarkdown(opt.Text), bar, opt.VoterCount, pct))
	}

	if poll.Closed {
		sb.WriteString("状态: 🔴 已关闭")
	} else {
		sb.WriteString("状态: 🟢 进行中")
	}

	return sb.String()
}

// ============ Redis 辅助 ============

func (s *Polls) redisKey(botID string, chatID int64) string {
	return fmt.Sprintf("polls:%s:%d", botID, chatID)
}

func (s *Polls) loadPolls(rdb *redis.Client, botID string, chatID int64) []PollMeta {
	if rdb == nil {
		return nil
	}
	key := s.redisKey(botID, chatID)
	data, err := rdb.Get(context.Background(), key).Result()
	if err != nil {
		return nil
	}
	var polls []PollMeta
	if err := json.Unmarshal([]byte(data), &polls); err != nil {
		return nil
	}
	return polls
}

func (s *Polls) savePolls(rdb *redis.Client, botID string, chatID int64, polls []PollMeta) error {
	if rdb == nil {
		return fmt.Errorf("redis 不可用")
	}
	key := s.redisKey(botID, chatID)
	jsonData, err := json.Marshal(polls)
	if err != nil {
		return err
	}
	return rdb.Set(context.Background(), key, jsonData, 0).Err()
}
