package skills

// Lottery 抽奖系统技能
// 功能: 创建群抽奖，用户通过按钮参与，自动/手动开奖
// 类别: engagement
// 命令: lottery_create (admin), lottery_draw (admin), lottery_status (user), lottery_cancel (admin)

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

// Lottery 抽奖系统技能
type Lottery struct{}

// lotteryParticipant 抽奖参与者
type lotteryParticipant struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

// lotteryData 抽奖数据
type lotteryData struct {
	ID           string               `json:"id"`
	Prize        string               `json:"prize"`
	CreatedAt    int64                `json:"created_at"`
	DrawAt       int64                `json:"draw_at"`
	MessageID    int                  `json:"message_id"`
	Participants []lotteryParticipant `json:"participants"`
}

func (s *Lottery) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "lottery",
		Name:        "抽奖系统",
		Description: "群抽奖 · 按钮参与 · 自动/手动开奖",
		Category:    "engagement",
		Icon:        "gift",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "max_participants", Label: "最大参与人数", Type: "number", Default: 100,
				Min: intPtr(2), Max: intPtr(1000), Hint: "单个抽奖的最大参与人数"},
			{Key: "draw_delay_minutes", Label: "默认开奖延迟(分钟)", Type: "number", Default: 1,
				Min: intPtr(0), Max: intPtr(60), Hint: "创建抽奖时默认的开奖延迟时间"},
		},
	}
}

func (s *Lottery) Priority() int { return 5 }

func (s *Lottery) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "lottery_create", Description: "创建抽奖 /lottery_create <奖品> [时长(分钟)]", AdminOnly: true, Handler: s.handleCreate,
			Usage:    "/lottery_create <奖品> [时长分钟(0-60)]",
			Examples: []string{"/lottery_create 一个月大会员", "/lottery_create 红包 30"}},
		{Name: "lottery_draw", Description: "手动开奖", AdminOnly: true, Handler: s.handleDraw,
			Usage:    "/lottery_draw",
			Examples: []string{"/lottery_draw"}},
		{Name: "lottery_status", Description: "查看当前抽奖状态", AdminOnly: false, Handler: s.handleStatus,
			Usage:    "/lottery_status",
			Examples: []string{"/lottery_status"}},
		{Name: "lottery_cancel", Description: "取消抽奖", AdminOnly: true, Handler: s.handleCancel,
			Usage:    "/lottery_cancel",
			Examples: []string{"/lottery_cancel"}},
	}
}

// ============ 事件处理 ============

func (s *Lottery) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Lottery) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	if cb.Data != "lottery_join" {
		return nil
	}

	if ctx.Redis == nil || ctx.Bot == nil {
		_ = ctx.Bot.Respond(cb, &telebot.CallbackResponse{Text: "⚠️ 服务不可用"})
		return nil
	}

	// 加载当前抽奖
	lot, err := s.loadLottery(ctx.Redis, ctx.BotID, ctx.ChatID)
	if err != nil || lot == nil {
		_ = ctx.Bot.Respond(cb, &telebot.CallbackResponse{Text: "⚠️ 当前没有进行中的抽奖"})
		return nil
	}

	// 检查是否已过期
	if lot.DrawAt > 0 && time.Now().Unix() > lot.DrawAt {
		_ = ctx.Bot.Respond(cb, &telebot.CallbackResponse{Text: "⚠️ 抽奖已结束"})
		return nil
	}

	user := cb.Sender
	if user == nil {
		return nil
	}

	// 检查是否已参与
	for _, p := range lot.Participants {
		if p.ID == user.ID {
			_ = ctx.Bot.Respond(cb, &telebot.CallbackResponse{Text: "您已参与此抽奖"})
			return nil
		}
	}

	// 检查人数上限
	maxParticipants := getIntConfig(ctx.Config, "max_participants", 100)
	if len(lot.Participants) >= maxParticipants {
		_ = ctx.Bot.Respond(cb, &telebot.CallbackResponse{Text: fmt.Sprintf("⚠️ 已达到参与人数上限 (%d)", maxParticipants)})
		return nil
	}

	// 添加参与者
	lot.Participants = append(lot.Participants, lotteryParticipant{
		ID:        user.ID,
		Username:  user.Username,
		FirstName: user.FirstName,
	})

	if err := s.saveLottery(ctx.Redis, ctx.BotID, ctx.ChatID, lot); err != nil {
		_ = ctx.Bot.Respond(cb, &telebot.CallbackResponse{Text: "⚠️ 参与失败，请稍后重试"})
		return nil
	}

	_ = ctx.Bot.Respond(cb, &telebot.CallbackResponse{Text: fmt.Sprintf("✅ 参与成功！当前共 %d 人", len(lot.Participants))})

	// 更新抽奖消息
	if lot.MessageID != 0 {
		s.updateLotteryMessage(ctx.Bot, cb.Message, lot)
	}

	return nil
}

func (s *Lottery) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Lottery) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 命令处理器 ============

func (s *Lottery) handleCreate(c telebot.Context) error {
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

	args := strings.SplitN(msg.Text, " ", 3)
	if len(args) < 2 {
		return c.Reply("用法: `/lottery_create <奖品> [时长(分钟)]`\n示例: `/lottery_create 100元红包 5`", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	prize := args[1]
	if prize == "" {
		return c.Reply("⚠️ 请输入奖品描述")
	}

	// 解析时长
	delayMinutes := getIntConfig(skillCtx.Config, "draw_delay_minutes", 1)
	if len(args) >= 3 {
		if n, err := strconv.Atoi(args[2]); err == nil && n >= 0 && n <= 60 {
			delayMinutes = n
		}
	}

	// 检查是否已有进行��的抽奖
	existing, _ := s.loadLottery(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if existing != nil {
		return c.Reply("⚠️ 当前已有进行中的抽奖，请先开奖或取消")
	}

	now := time.Now().Unix()
	drawAt := int64(0)
	if delayMinutes > 0 {
		drawAt = now + int64(delayMinutes)*60
	}

	lot := &lotteryData{
		ID:           fmt.Sprintf("lottery_%d", time.Now().UnixNano()),
		Prize:        prize,
		CreatedAt:    now,
		DrawAt:       drawAt,
		Participants: []lotteryParticipant{},
	}

	// 发送抽奖消息（带参与按钮）
	inlineBtn := telebot.InlineButton{
		Text: "🎁 参与",
		Data: "lottery_join",
	}

	msgText := s.formatLotteryMessage(lot)

	sentMsg, err := c.Bot().Send(msg.Chat, msgText, &telebot.SendOptions{
		ReplyMarkup: &telebot.ReplyMarkup{
			InlineKeyboard: [][]telebot.InlineButton{{inlineBtn}},
		},
		ParseMode: telebot.ModeMarkdown,
	})
	if err != nil {
		return c.Reply("⚠️ 发送抽奖消息失败: " + err.Error())
	}

	lot.MessageID = sentMsg.ID

	if err := s.saveLottery(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, lot); err != nil {
		return c.Reply("⚠️ 保存抽奖失败: " + err.Error())
	}

	if skillCtx.Logger != nil {
		skillCtx.Logger("created", "lottery", fmt.Sprintf("创建抽奖: %s", prize))
	}

	return nil
}

func (s *Lottery) handleDraw(c telebot.Context) error {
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

	lot, err := s.loadLottery(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if err != nil || lot == nil {
		return c.Reply("⚠️ 当前没有进行中的抽奖")
	}

	return s.drawLottery(c, skillCtx, lot)
}

func (s *Lottery) handleStatus(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试")
	}

	lot, err := s.loadLottery(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if err != nil || lot == nil {
		return c.Reply("📭 当前没有进行中的抽奖")
	}

	text := s.formatLotteryMessage(lot)
	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Lottery) handleCancel(c telebot.Context) error {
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

	lot, err := s.loadLottery(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if err != nil || lot == nil {
		return c.Reply("⚠️ 当前没有进行中的抽奖")
	}

	skillCtx.Redis.Del(context.Background(), s.redisKey(skillCtx.BotID, skillCtx.ChatID))

	// 尝试删除抽奖消息
	if skillCtx.Bot != nil && lot.MessageID != 0 {
		_ = skillCtx.Bot.Delete(&telebot.Message{ID: lot.MessageID, Chat: msg.Chat})
	}

	if skillCtx.Logger != nil {
		skillCtx.Logger("cancelled", "lottery", fmt.Sprintf("取消抽奖: %s", lot.Prize))
	}

	return c.Reply("✅ 抽奖已取消")
}

// ============ 核心逻辑 ============

// drawLottery 执行开奖
func (s *Lottery) drawLottery(c telebot.Context, skillCtx SkillContext, lot *lotteryData) error {
	if len(lot.Participants) == 0 {
		// 删除抽奖
		skillCtx.Redis.Del(context.Background(), s.redisKey(skillCtx.BotID, skillCtx.ChatID))
		return c.Reply("⚠️ 没有参与者，抽奖已取消")
	}

	// 随机选择获胜者
	winnerIdx := rand.Intn(len(lot.Participants))
	winner := lot.Participants[winnerIdx]

	winnerName := winner.FirstName
	if winner.Username != "" {
		winnerName = "@" + winner.Username
	}

	result := fmt.Sprintf(
		"🎉 *抽奖结果*\n\n"+
			"🏆 奖品: %s\n"+
			"👥 参与人数: %d\n"+
			"👑 中奖者: %s\n\n"+
			"恭喜中奖者！请联系管理员领取奖品。",
		escapeMarkdown(lot.Prize),
		len(lot.Participants),
		escapeMarkdown(winnerName),
	)

	// 发送结果
	if _, err := c.Bot().Send(msg_Chat(c), result, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown}); err != nil {
		// fallback: reply
		_ = c.Reply(result, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	// 更新原抽奖消息
	if skillCtx.Bot != nil && lot.MessageID != 0 {
		chat := msg_Chat(c)
		editText := fmt.Sprintf("🎉 *抽奖已结束*\n\n🏆 奖品: %s\n👥 参与人数: %d\n👑 中奖者: %s",
			escapeMarkdown(lot.Prize),
			len(lot.Participants),
			escapeMarkdown(winnerName))
		_, _ = skillCtx.Bot.Edit(&telebot.Message{ID: lot.MessageID, Chat: chat}, editText, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	// 删除抽奖数据
	skillCtx.Redis.Del(context.Background(), s.redisKey(skillCtx.BotID, skillCtx.ChatID))

	if skillCtx.Logger != nil {
		skillCtx.Logger("drawn", "lottery", fmt.Sprintf("抽奖开奖: %s, 中奖者: %s", lot.Prize, winnerName))
	}

	return nil
}

// updateLotteryMessage 更新抽奖消息（显示最新参与人数）
func (s *Lottery) updateLotteryMessage(bot *telebot.Bot, cbMsg *telebot.Message, lot *lotteryData) {
	if bot == nil || cbMsg == nil {
		return
	}
	text := s.formatLotteryMessage(lot)
	inlineBtn := telebot.InlineButton{
		Text: "🎁 参与",
		Data: "lottery_join",
	}
	_, _ = bot.Edit(cbMsg, text, &telebot.SendOptions{
		ReplyMarkup: &telebot.ReplyMarkup{
			InlineKeyboard: [][]telebot.InlineButton{{inlineBtn}},
		},
		ParseMode: telebot.ModeMarkdown,
	})
}

// formatLotteryMessage 格式化抽奖消息
func (s *Lottery) formatLotteryMessage(lot *lotteryData) string {
	var sb strings.Builder
	sb.WriteString("🎉 *群抽奖*\n\n")
	sb.WriteString(fmt.Sprintf("🏆 奖品: %s\n", escapeMarkdown(lot.Prize)))
	sb.WriteString(fmt.Sprintf("👥 参与人数: %d\n", len(lot.Participants)))

	if lot.DrawAt > 0 {
		remaining := lot.DrawAt - time.Now().Unix()
		if remaining > 0 {
			mins := remaining / 60
			secs := remaining % 60
			if mins > 0 {
				sb.WriteString(fmt.Sprintf("⏰ 剩余时间: %d分%d秒\n", mins, secs))
			} else {
				sb.WriteString(fmt.Sprintf("⏰ 剩余时间: %d秒\n", secs))
			}
		} else {
			sb.WriteString("⏰ 抽奖已到期，等待开奖\n")
		}
	} else {
		sb.WriteString("⏰ 手动开奖\n")
	}

	sb.WriteString("\n点击下方按钮参与抽奖！")
	return sb.String()
}

// msg_Chat 从 context 获取 chat
func msg_Chat(c telebot.Context) *telebot.Chat {
	msg := c.Message()
	if msg == nil {
		return nil
	}
	return msg.Chat
}

// ============ Redis 辅助 ============

func (s *Lottery) redisKey(botID string, chatID int64) string {
	return fmt.Sprintf("lottery:%s:%d", botID, chatID)
}

func (s *Lottery) loadLottery(rdb *redis.Client, botID string, chatID int64) (*lotteryData, error) {
	key := s.redisKey(botID, chatID)
	data, err := rdb.Get(context.Background(), key).Result()
	if err != nil {
		return nil, err
	}
	var lot lotteryData
	if err := json.Unmarshal([]byte(data), &lot); err != nil {
		return nil, err
	}
	return &lot, nil
}

func (s *Lottery) saveLottery(rdb *redis.Client, botID string, chatID int64, lot *lotteryData) error {
	key := s.redisKey(botID, chatID)
	jsonData, err := json.Marshal(lot)
	if err != nil {
		return err
	}
	return rdb.Set(context.Background(), key, jsonData, 0).Err()
}
