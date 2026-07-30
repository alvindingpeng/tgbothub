package skills

// Quotes 名言系统技能
// 功能: 保存群消息为名言，随机展示，管理名言库
// 类别: content
// 命令: quote (user), quote_list (user), quote_remove (admin), quote_random (user)

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// Quotes 名言系统技能
type Quotes struct{}

// quoteEntry 名言条目
type quoteEntry struct {
	Text    string `json:"text"`
	Author  string `json:"author"`
	SavedBy string `json:"saved_by"`
	SavedAt int64  `json:"saved_at"`
	MsgID   int    `json:"msg_id"`
}

func (s *Quotes) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "quotes",
		Name:        "名言系统",
		Description: "保存群消息名言 · 随机展示 · 名言管理",
		Category:    "content",
		Icon:        "quote",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "max_quotes", Label: "最大名言数", Type: "number", Default: 50,
				Min: intPtr(1), Max: intPtr(200), Hint: "每个群组保存的名言上限"},
		},
	}
}

func (s *Quotes) Priority() int { return 5 }

func (s *Quotes) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "quote", Description: "随机名言 / 回复消息保存名言", AdminOnly: false, Handler: s.handleQuote,
			Usage:    "/quote",
			Examples: []string{"/quote"}},
		{Name: "quote_list", Description: "查看名言列表", AdminOnly: false, Handler: s.handleList,
			Usage:    "/quote_list",
			Examples: []string{"/quote_list"}},
		{Name: "quote_remove", Description: "删除名言 /quote_remove <序号>", AdminOnly: true, Handler: s.handleRemove,
			Usage:    "/quote_remove <序号>",
			Examples: []string{"/quote_remove 3"}},
		{Name: "quote_random", Description: "随机名言", AdminOnly: false, Handler: s.handleRandom,
			Usage:    "/quote_random",
			Examples: []string{"/quote_random"}},
	}
}

// ============ 事件处理 ============

func (s *Quotes) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Quotes) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *Quotes) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Quotes) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 命令处理器 ============

func (s *Quotes) handleQuote(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试")
	}

	// 如果回复了消息，保存为名言
	if msg.ReplyTo != nil && msg.ReplyTo.Text != "" {
		return s.saveQuote(c, skillCtx, msg.ReplyTo)
	}

	// 否则随机展示一条名言
	return s.showRandom(c, skillCtx)
}

func (s *Quotes) handleRandom(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试")
	}

	return s.showRandom(c, skillCtx)
}

func (s *Quotes) handleList(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试")
	}

	quotes := s.loadQuotes(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if len(quotes) == 0 {
		return c.Reply("📭 暂无名言\n回复消息 + `/quote` 可保存名言", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📋 *名言列表 (%d 条)*\n\n", len(quotes)))

	// 只显示最后5条
	start := 0
	if len(quotes) > 5 {
		start = len(quotes) - 5
	}
	for i := start; i < len(quotes); i++ {
		q := quotes[i]
		savedTime := time.Unix(q.SavedAt, 0).Format("2006-01-02")
		sb.WriteString(fmt.Sprintf(
			"%d. \"%s\"\n   — %s (%s)\n\n",
			i+1,
			escapeMarkdown(q.Text),
			escapeMarkdown(q.Author),
			savedTime,
		))
	}

	if len(quotes) > 5 {
		sb.WriteString(fmt.Sprintf("...还有 %d 条更早的名言\n", len(quotes)-5))
	}
	sb.WriteString("\n删除: `/quote_remove <序号>`")

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Quotes) handleRemove(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: `/quote_remove <序号>`\n使用 `/quote_list` 查看序号", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	index, err := strconv.Atoi(args[1])
	if err != nil || index < 1 {
		return c.Reply("⚠️ 请输入有效的序号")
	}

	quotes := s.loadQuotes(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if index > len(quotes) {
		return c.Reply(fmt.Sprintf("⚠️ 序号超出范围，当前共 %d 条名言", len(quotes)))
	}

	removed := quotes[index-1]
	quotes = append(quotes[:index-1], quotes[index:]...)

	if len(quotes) == 0 {
		skillCtx.Redis.Del(context.Background(), s.redisKey(skillCtx.BotID, skillCtx.ChatID))
	} else {
		if err := s.saveQuotes(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, quotes); err != nil {
			return c.Reply("⚠️ 删除失败，请稍后重试")
		}
	}

	return c.Reply(fmt.Sprintf("✅ 已删除名言:\n\"%s\"", escapeMarkdown(removed.Text)),
		&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

// ============ 核心逻辑 ============

// saveQuote 保存回复的消息为名言
func (s *Quotes) saveQuote(c telebot.Context, skillCtx SkillContext, replied *telebot.Message) error {
	maxQuotes := getIntConfig(skillCtx.Config, "max_quotes", 50)

	quotes := s.loadQuotes(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if len(quotes) >= maxQuotes {
		return c.Reply(fmt.Sprintf("⚠️ 已达到名言上限 (%d)，请先删除一些名言", maxQuotes))
	}

	text := strings.TrimSpace(replied.Text)
	if text == "" {
		return c.Reply("⚠️ 被回复的消息没有文本内容")
	}

	entry := quoteEntry{
		Text:    text,
		Author:  GetUserDisplayName(replied.Sender),
		SavedBy: GetUserDisplayName(c.Message().Sender),
		SavedAt: time.Now().Unix(),
		MsgID:   replied.ID,
	}

	quotes = append(quotes, entry)

	if err := s.saveQuotes(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, quotes); err != nil {
		return c.Reply("⚠️ 保存失败，请稍后重试")
	}

	if skillCtx.Logger != nil {
		skillCtx.Logger("saved", "quotes", fmt.Sprintf("保存名言: %s", text))
	}

	return c.Reply(fmt.Sprintf("✅ 名言已保存 (共 %d 条)\n\n\"%s\"\n— %s",
		len(quotes), escapeMarkdown(entry.Text), escapeMarkdown(entry.Author)),
		&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

// showRandom 随机展示一条名言
func (s *Quotes) showRandom(c telebot.Context, skillCtx SkillContext) error {
	quotes := s.loadQuotes(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if len(quotes) == 0 {
		return c.Reply("📭 暂无名言\n回复消息 + `/quote` 可保存名言", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	// 随机选择一条
	idx := rand.Intn(len(quotes))
	q := quotes[idx]
	savedTime := time.Unix(q.SavedAt, 0).Format("2006-01-02 15:04")

	text := fmt.Sprintf(
		"💬 *随机名言*\n\n\"%s\"\n\n— %s\n📅 %s",
		escapeMarkdown(q.Text),
		escapeMarkdown(q.Author),
		savedTime,
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

// ============ Redis 辅助 ============

func (s *Quotes) redisKey(botID string, chatID int64) string {
	return fmt.Sprintf("quotes:%s:%d", botID, chatID)
}

func (s *Quotes) loadQuotes(rdb *redis.Client, botID string, chatID int64) []quoteEntry {
	key := s.redisKey(botID, chatID)
	data, err := rdb.Get(context.Background(), key).Result()
	if err != nil {
		return nil
	}
	var quotes []quoteEntry
	if err := json.Unmarshal([]byte(data), &quotes); err != nil {
		return nil
	}
	return quotes
}

func (s *Quotes) saveQuotes(rdb *redis.Client, botID string, chatID int64, quotes []quoteEntry) error {
	key := s.redisKey(botID, chatID)
	jsonData, err := json.Marshal(quotes)
	if err != nil {
		return err
	}
	return rdb.Set(context.Background(), key, jsonData, 0).Err()
}
