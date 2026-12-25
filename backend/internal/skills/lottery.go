package skills

// Lottery 抽奖系统技能
// 功能: 创建群抽奖，用户通过按钮参与，自动/手动开奖
// 类别: engagement
// 命令: lottery_create (admin), lottery_draw (admin), lottery_status (user), lottery_cancel (admin)

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/telegrambothub/backend/internal/skillmetrics"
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

	if ctx.Bot == nil || ctx.Redis == nil || cb.Sender == nil || cb.Message == nil {
		return nil
	}
	count, err := s.join(ctx, cb.Message.ID, cb.Sender)
	text := fmt.Sprintf("✅ 参与成功！当前共 %d 人", count)
	if err != nil {
		text = "⚠️ 参与失败，请稍后重试"
	}
	if errors.Is(err, redis.Nil) {
		text = "⚠️ 抽奖已结束"
	}
	if errors.Is(err, errAlreadyJoined) {
		text = "您已参与此抽奖"
	}
	if errors.Is(err, errFull) {
		text = "⚠️ 已达到参与人数上限"
	}
	return ctx.Bot.Respond(cb, &telebot.CallbackResponse{Text: text})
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
		return c.Reply("⚠️ 发送抽奖消息失败")
	}
	lot.MessageID = sentMsg.ID
	if err := s.create(skillCtx, lot); err != nil {
		_ = c.Bot().Delete(sentMsg)
		return c.Reply("⚠️ 抽奖未创建，请检查当前抽奖状态")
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

	result, err := s.finish(skillCtx, false, false)
	if errors.Is(err, redis.Nil) {
		return c.Reply("⚠️ 当前没有进行中的抽奖")
	}
	if err != nil {
		return c.Reply("⚠️ 开奖失败，请稍后重试")
	}
	return publishDraw(skillCtx, result)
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

	text, opts, err := s.statusText(skillCtx)
	if err != nil {
		return c.Reply("⚠️ 查询失败，请稍后重试")
	}
	return c.Reply(text, opts)
}

func (s *Lottery) statusText(ctx SkillContext) (string, *telebot.SendOptions, error) {
	if ctx.Redis == nil {
		return "", nil, errors.New("lottery store unavailable")
	}
	lot, err := s.loadLottery(ctx.Redis, ctx.BotID, ctx.ChatID)
	if errors.Is(err, redis.Nil) {
		last, err := ctx.Redis.Get(context.Background(), s.redisKey(ctx.BotID, ctx.ChatID)+":last").Result()
		if errors.Is(err, redis.Nil) {
			last, err = "📭 当前没有进行中的抽奖", nil
		}
		return last, &telebot.SendOptions{}, err
	}
	if err != nil {
		return "", nil, err
	}
	text := s.formatLotteryMessage(lot) + fmt.Sprintf("\n👥 当前参与人数: %d", len(lot.Participants))
	return text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown}, nil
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

	lot, err := s.finish(skillCtx, false, true)
	if err != nil {
		return c.Reply("⚠️ 无法取消，请检查抽奖状态")
	}

	// 尝试删除抽奖消息
	if skillCtx.Bot != nil && lot.MessageID != 0 {
		_ = skillCtx.Bot.Delete(&telebot.Message{ID: lot.MessageID, Chat: msg.Chat})
	}

	if skillCtx.Logger != nil {
		skillCtx.Logger("cancelled", "lottery", "抽奖已取消")
	}

	return c.Reply("✅ 抽奖已取消")
}

// ============ 核心逻辑 ============

func publishDraw(ctx SkillContext, result drawResult) error {
	chat := &telebot.Chat{ID: ctx.ChatID}
	_, err := ctx.Bot.Edit(&telebot.Message{Chat: chat, ID: result.MessageID}, result.Text, &telebot.SendOptions{ReplyMarkup: &telebot.ReplyMarkup{}})
	if err != nil {
		return err
	}
	if ctx.Logger != nil {
		ctx.Logger("drawn", "lottery", "开奖完成")
	}
	return nil
}

// formatLotteryMessage 格式化抽奖消息
func (s *Lottery) formatLotteryMessage(lot *lotteryData) string {
	var sb strings.Builder
	sb.WriteString("🎉 *群抽奖*\n\n")
	sb.WriteString(fmt.Sprintf("🏆 奖品: %s\n", escapeMarkdown(lot.Prize)))
	sb.WriteString("👥 实时人数请使用 /lottery_status 查看\n")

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

var errAlreadyJoined = errors.New("already joined")
var errFull = errors.New("lottery full")

type drawResult struct {
	MessageID int
	Text      string
}

func (s *Lottery) create(ctx SkillContext, lot *lotteryData) error {
	data, err := json.Marshal(lot)
	if err != nil {
		return err
	}
	ok, err := ctx.Redis.SetNX(context.Background(), s.redisKey(ctx.BotID, ctx.ChatID), data, 30*24*time.Hour).Result()
	if err == nil && !ok {
		return redis.TxFailedErr
	}
	return err
}

// CAS the exact snapshot so a stale callback cannot reopen a finished round.
var changeLottery = redis.NewScript(`if redis.call('GET',KEYS[1])~=ARGV[1] then return 0 end
if ARGV[2]~='' then redis.call('SET',KEYS[1],ARGV[2],'EX',2592000)
else
 redis.call('DEL',KEYS[1])
 if ARGV[3]~='' then redis.call('SET',KEYS[1]..':last',ARGV[3],'EX',604800)
 else redis.call('DEL',KEYS[1]..':last') end
end
return 1`)

func (s *Lottery) change(ctx SkillContext, update func(*lotteryData) (bool, string, error)) error {
	key := s.redisKey(ctx.BotID, ctx.ChatID)
	bg, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var round string
	for {
		old, err := ctx.Redis.Get(bg, key).Result()
		if err != nil {
			return err
		}
		var lot lotteryData
		if err = json.Unmarshal([]byte(old), &lot); err != nil {
			return err
		}
		if round != "" && round != lot.ID {
			return redis.Nil
		}
		round = lot.ID
		finish, result, err := update(&lot)
		if err != nil {
			return err
		}
		var next []byte
		if !finish {
			next, err = json.Marshal(lot)
			if err != nil {
				return err
			}
		}
		n, err := changeLottery.Run(bg, ctx.Redis, []string{key}, old, string(next), result).Int()
		if err != nil || n == 1 {
			return err
		}
	}
}

func (s *Lottery) join(ctx SkillContext, messageID int, user *telebot.User) (int, error) {
	count := 0
	err := s.change(ctx, func(lot *lotteryData) (bool, string, error) {
		if lot.MessageID != messageID || lot.DrawAt > 0 && time.Now().Unix() >= lot.DrawAt {
			return false, "", redis.Nil
		}
		for _, p := range lot.Participants {
			if p.ID == user.ID {
				return false, "", errAlreadyJoined
			}
		}
		if len(lot.Participants) >= getIntConfig(ctx.Config, "max_participants", 100) {
			return false, "", errFull
		}
		lot.Participants = append(lot.Participants, lotteryParticipant{ID: user.ID, Username: user.Username, FirstName: user.FirstName})
		count = len(lot.Participants)
		return false, "", nil
	})
	return count, err
}

func (s *Lottery) finish(ctx SkillContext, dueOnly, cancel bool) (drawResult, error) {
	var result drawResult
	err := s.change(ctx, func(lot *lotteryData) (bool, string, error) {
		if dueOnly && (lot.DrawAt == 0 || lot.DrawAt > time.Now().Unix()) {
			return false, "", redis.Nil
		}
		result.MessageID = lot.MessageID
		if cancel {
			return true, "", nil
		}
		n := len(lot.Participants)
		result.Text = "没有参与者，抽奖已取消"
		if n > 0 {
			idx, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
			if err != nil {
				return false, "", err
			}
			winner := lot.Participants[idx.Int64()]
			name := winner.FirstName
			if winner.Username != "" {
				name = "@" + winner.Username
			}
			result.Text = fmt.Sprintf("🎉 抽奖结果\n🏆 奖品: %s\n👥 参与人数: %d\n👑 中奖者: %s (%d)", lot.Prize, n, name, winner.ID)
		}
		return true, result.Text, nil
	})
	return result, err
}

func (s *Lottery) tick(botID string, db *pgxpool.Pool, rdb *redis.Client, bot *telebot.Bot, config scheduledSkillConfig) {
	if rdb == nil {
		return
	}
	rows, err := db.Query(context.Background(), "SELECT chat_id FROM skill_instances WHERE bot_id=$1 AND skill_id='lottery' AND enabled", botID)
	if err != nil {
		return
	}
	var chats []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			chats = append(chats, id)
		}
	}
	rows.Close()
	for _, id := range chats {
		lot, err := s.loadLottery(rdb, botID, id)
		if err != nil || lot.DrawAt == 0 || lot.DrawAt > time.Now().Unix() {
			continue
		}
		if _, allowed := config("lottery", id); !allowed {
			continue
		}
		ctx := SkillContext{BotID: botID, ChatID: id, Bot: bot, Redis: rdb}
		start := time.Now()
		result, err := s.finish(ctx, true, false)
		if errors.Is(err, redis.Nil) {
			continue
		}
		if err == nil {
			err = publishDraw(ctx, result)
		}
		skillmetrics.Observe("lottery", "delivery", time.Since(start), err != nil)
	}
}
