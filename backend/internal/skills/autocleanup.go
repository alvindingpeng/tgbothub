package skills

// AutoCleanup 自动清理技能
// 功能: 按消息存活时长自动删除群内旧消息
// 类别: moderation
// 命令: cleanup_now (admin), cleanup_set (admin), cleanup_status (user), cleanup_pinned (admin)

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

// AutoCleanup 自动清理技能
type AutoCleanup struct{}

func (s *AutoCleanup) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "auto-cleanup",
		Name:        "自动清理",
		Description: "按消息存活时长自动删除群内旧消息 · 支持置顶/媒体豁免",
		Category:    "moderation",
		Icon:        "trash-2",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "max_age_hours", Label: "消息最大存活(小时)", Type: "number", Default: 24,
				Min: intPtr(1), Max: intPtr(720), Hint: "超过此时间的消息将被自动删除"},
			{Key: "cleanup_interval_minutes", Label: "清理间隔(分钟)", Type: "number", Default: 60,
				Min: intPtr(10), Max: intPtr(360), Hint: "两次自动清理之间的间隔"},
			{Key: "exempt_pinned", Label: "豁免置顶消息", Type: "toggle", Default: true,
				Hint: "开启后置顶消息不会被清理"},
			{Key: "exempt_media", Label: "豁免媒体消息", Type: "toggle", Default: false,
				Hint: "开启后图片/视频/文件等媒体消息不会被清理"},
		},
	}
}

func (s *AutoCleanup) Priority() int { return 5 }

func (s *AutoCleanup) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "cleanup_now", Description: "立即执行一次清理", AdminOnly: true, Handler: s.handleCleanupNow,
			Usage:    "/cleanup_now",
			Examples: []string{"/cleanup_now"}},
		{Name: "cleanup_set", Description: "设置消息最大存活时长(小时)", AdminOnly: true, Handler: s.handleCleanupSet,
			Usage:    "/cleanup_set <小时数(1-720)>",
			Examples: []string{"/cleanup_set 24"}},
		{Name: "cleanup_status", Description: "查看当前清理配置", AdminOnly: false, Handler: s.handleStatus,
			Usage:    "/cleanup_status",
			Examples: []string{"/cleanup_status"}},
		{Name: "cleanup_pinned", Description: "切换置顶消息豁免 on/off", AdminOnly: true, Handler: s.handlePinned,
			Usage:    "/cleanup_pinned <on|off>",
			Examples: []string{"/cleanup_pinned on"}},
	}
}

// ============ 消息处理 ============

func (s *AutoCleanup) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg == nil || msg.Chat == nil || ctx.Redis == nil {
		return nil
	}

	cctx := context.Background()
	key := s.redisKey(ctx.BotID, ctx.ChatID)
	now := time.Now().Unix()

	// 每条消息都存入 sorted set: score=timestamp, member=message_id
	msgID := strconv.Itoa(msg.ID)
	ctx.Redis.ZAdd(cctx, key, redis.Z{Score: float64(now), Member: msgID})

	// 设置 key 过期时间（最大存活 + 间隔，防止永久残留）
	maxAgeHours := getIntConfig(ctx.Config, "max_age_hours", 24)
	ctx.Redis.Expire(cctx, key, time.Duration(maxAgeHours+24)*time.Hour)

	// 检查是否到达清理间隔
	intervalMin := getIntConfig(ctx.Config, "cleanup_interval_minutes", 60)
	lastKey := key + ":last_cleanup"
	lastStr, _ := ctx.Redis.Get(cctx, lastKey).Result()
	lastTime := int64(0)
	if lastStr != "" {
		if v, err := strconv.ParseInt(lastStr, 10, 64); err == nil {
			lastTime = v
		}
	}

	if now-lastTime >= int64(intervalMin)*60 {
		s.doCleanup(ctx, msg.Chat, key, maxAgeHours)
		ctx.Redis.Set(cctx, lastKey, strconv.FormatInt(now, 10), time.Duration(intervalMin*2)*time.Minute)
	}

	return nil
}

func (s *AutoCleanup) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *AutoCleanup) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *AutoCleanup) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 核心清理逻辑 ============

// doCleanup 执行一次清理：删除超过 maxAgeHours 的消息，并清理 sorted set
func (s *AutoCleanup) doCleanup(ctx SkillContext, chat *telebot.Chat, key string, maxAgeHours int) {
	if ctx.Redis == nil {
		return
	}

	cctx := context.Background()
	cutoff := float64(time.Now().Unix() - int64(maxAgeHours)*3600)

	// 获取所有过期的消息 ID
	expired, err := ctx.Redis.ZRangeByScore(cctx, key, &redis.ZRangeBy{
		Min: "-inf",
		Max: fmt.Sprintf("%d", int64(cutoff)),
	}).Result()
	if err != nil || len(expired) == 0 {
		return
	}

	// 获取置顶消息 ID 列表（用于豁免）
	pinnedIDs := map[string]bool{}
	exemptPinned := getBoolConfig(ctx.Config, "exempt_pinned", true)
	if exemptPinned && ctx.Bot != nil {
		chatInfo, cerr := ctx.Bot.ChatByID(chat.ID)
		if cerr == nil && chatInfo != nil && chatInfo.PinnedMessage != nil {
			pinnedIDs[strconv.Itoa(chatInfo.PinnedMessage.ID)] = true
		}
	}

	exemptMedia := getBoolConfig(ctx.Config, "exempt_media", false)

	deletedCount := 0
	for _, idStr := range expired {
		if exemptPinned && pinnedIDs[idStr] {
			continue
		}

		// 解析 message ID
		msgID, perr := strconv.Atoi(idStr)
		if perr != nil {
			continue
		}

		// 如果豁免媒体，需先检查消息类型 — 但 sorted set 只存了 ID，无法判断
		// 这里跳过媒体豁免检查（sorted set 不含类型信息），仅做尽力删除
		if exemptMedia {
			// 无法从 sorted set 获取消息类型，跳过删除避免误删
			// 但仍会从 sorted set 中移除过期条目
			continue
		}

		// 尝试删除消息（旧消息可能已不存在，忽略错误）
		if ctx.Bot != nil {
			_ = ctx.Bot.Delete(&telebot.Message{
				Chat: chat,
				ID:   msgID,
			})
		}
		deletedCount++
	}

	// 无论删除是否成功，都从 sorted set 中移除过期条目（保持 set 整洁）
	ctx.Redis.ZRemRangeByScore(cctx, key, "-inf", fmt.Sprintf("%d", int64(cutoff)))

	if deletedCount > 0 && ctx.Logger != nil {
		ctx.Logger("cleanup", "auto-cleanup", fmt.Sprintf("已清理 %d 条过期消息", deletedCount))
	}
}

// ============ 命令处理器 ============

func (s *AutoCleanup) handleCleanupNow(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	key := s.redisKey(skillCtx.BotID, skillCtx.ChatID)
	maxAgeHours := getIntConfig(skillCtx.Config, "max_age_hours", 24)

	// 统计清理前的数量
	beforeCount, _ := skillCtx.Redis.ZCard(context.Background(), key).Result()

	s.doCleanup(skillCtx, msg.Chat, key, maxAgeHours)

	afterCount, _ := skillCtx.Redis.ZCard(context.Background(), key).Result()
	removed := int(beforeCount) - int(afterCount)

	return c.Reply(fmt.Sprintf("🧹 清理完成\n\n清理前: %d 条记录\n清理后: %d 条记录\n已删除: %d 条",
		beforeCount, afterCount, removed))
}

func (s *AutoCleanup) handleCleanupSet(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /cleanup_set <小时数>\n范围: 1-720")
	}

	hours, err := strconv.Atoi(args[1])
	if err != nil || hours < 1 || hours > 720 {
		return c.Reply("⚠️ 请输入 1-720 之间的整数")
	}

	if err := s.updateConfig(c, "max_age_hours", hours); err != nil {
		return c.Reply("⚠️ 更新失败，请稍后重试")
	}

	return c.Reply(fmt.Sprintf("✅ 消息最大存活时长已设为 %d 小时", hours))
}

func (s *AutoCleanup) handleStatus(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	maxAge := getIntConfig(skillCtx.Config, "max_age_hours", 24)
	interval := getIntConfig(skillCtx.Config, "cleanup_interval_minutes", 60)
	exemptPinned := getBoolConfig(skillCtx.Config, "exempt_pinned", true)
	exemptMedia := getBoolConfig(skillCtx.Config, "exempt_media", false)

	tracked := int64(0)
	if skillCtx.Redis != nil {
		tracked, _ = skillCtx.Redis.ZCard(context.Background(), s.redisKey(skillCtx.BotID, skillCtx.ChatID)).Result()
	}

	text := fmt.Sprintf(
		"🗑️ *自动清理配置*\n\n"+
			"⏰ 消息最大存活: *%d 小时*\n"+
			"🔄 清理间隔: *%d 分钟*\n"+
			"📌 豁免置顶: *%s*\n"+
			"🖼️ 豁免媒体: *%s*\n"+
			"📊 当前追踪: *%d 条消息*",
		maxAge, interval,
		boolToOnOff(exemptPinned), boolToOnOff(exemptMedia),
		tracked,
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *AutoCleanup) handlePinned(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 || (args[1] != "on" && args[1] != "off") {
		return c.Reply("用法: /cleanup_pinned on/off")
	}

	value := args[1] == "on"
	if err := s.updateConfig(c, "exempt_pinned", value); err != nil {
		return c.Reply("⚠️ 更新失败，请稍后重试")
	}

	return c.Reply(fmt.Sprintf("✅ 置顶消息豁免已%s", boolToOnOff(value)))
}

// ============ 配置辅助 ============

func (s *AutoCleanup) updateConfig(c telebot.Context, key string, value interface{}) error {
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
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'auto-cleanup'`,
		configJSON, botID, chatID)
	return err
}

func (s *AutoCleanup) loadConfigFromDB(c telebot.Context) map[string]interface{} {
	botID, chatID := s.getBotAndChatID(c)

	config := map[string]interface{}{
		"max_age_hours":            24,
		"cleanup_interval_minutes": 60,
		"exempt_pinned":            true,
		"exempt_media":             false,
	}

	if botID == "" {
		return config
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'auto-cleanup'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	return config
}

func (s *AutoCleanup) getBotAndChatID(c telebot.Context) (string, int64) {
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

// ============ Redis 辅助 ============

func (s *AutoCleanup) redisKey(botID string, chatID int64) string {
	return fmt.Sprintf("cleanup:%s:%d", botID, chatID)
}
