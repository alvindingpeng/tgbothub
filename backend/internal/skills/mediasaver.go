package skills

// MediaSaver 媒体收藏技能
// 功能: 保存群内媒体消息，支持按索引检索和重新发送
// 类别: content
// 命令: save (user), saved_list (user), saved_get (user), saved_remove (user), saved_clear (admin)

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

// SavedMedia 保存的媒体项
type SavedMedia struct {
	Type       string `json:"type"`        // photo, video, document, voice, video_note, animation, audio
	FileID     string `json:"file_id"`     // Telegram file_id
	SenderName string `json:"sender_name"` // 发送者显示名
	Note       string `json:"note"`        // 用户附带的备注
	SavedAt    int64  `json:"saved_at"`    // 保存时间 (unix timestamp)
}

// MediaSaver 媒体收藏技能
type MediaSaver struct{}

func (s *MediaSaver) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "media-saver",
		Name:        "媒体收藏",
		Description: "保存群内媒体消息 · 按索引检索 · 重新发送",
		Category:    "content",
		Icon:        "save",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "max_saved", Label: "最大收藏数", Type: "number", Default: 100,
				Min: intPtr(1), Max: intPtr(500), Hint: "每个群组最多保存的媒体数量"},
		},
	}
}

func (s *MediaSaver) Priority() int { return 5 }

func (s *MediaSaver) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "save", Description: "保存媒体消息（回复媒体消息使用）", AdminOnly: false, Handler: s.handleSave,
			Usage:    "/save [备注]",
			Examples: []string{"/save 旅行照片", "/save"}},
		{Name: "saved_list", Description: "查看收藏列表", AdminOnly: false, Handler: s.handleList,
			Usage:    "/saved_list",
			Examples: []string{"/saved_list"}},
		{Name: "saved_get", Description: "按索引获取收藏的媒体", AdminOnly: false, Handler: s.handleGet,
			Usage:    "/saved_get <序号>",
			Examples: []string{"/saved_get 1"}},
		{Name: "saved_remove", Description: "按索引删除收藏", AdminOnly: false, Handler: s.handleRemove,
			Usage:    "/saved_remove <序号>",
			Examples: []string{"/saved_remove 1"}},
		{Name: "saved_clear", Description: "清空所有收藏", AdminOnly: true, Handler: s.handleClear,
			Usage:    "/saved_clear",
			Examples: []string{"/saved_clear"}},
	}
}

// ============ 消息处理（仅命令触发，不处理普通消息） ============

func (s *MediaSaver) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *MediaSaver) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *MediaSaver) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *MediaSaver) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 命令处理器 ============

func (s *MediaSaver) handleSave(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	// 必须回复一条消息
	if msg.ReplyTo == nil {
		return c.Reply("⚠️ 请回复要保存的媒体消息\n用法: 回复媒体消息并输入 /save [备注]")
	}

	target := msg.ReplyTo
	mediaType, fileID := s.extractMedia(target)
	if mediaType == "" {
		return c.Reply("⚠️ 被回复的消息不包含可保存的媒体")
	}

	// 提取备注
	note := ""
	parts := strings.SplitN(msg.Text, " ", 2)
	if len(parts) > 1 {
		note = strings.TrimSpace(parts[1])
	}

	// 检查数量限制
	maxSaved := getIntConfig(skillCtx.Config, "max_saved", 100)
	items := s.loadItems(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if len(items) >= maxSaved {
		// 移除最旧的一条
		items = items[1:]
	}

	item := SavedMedia{
		Type:       mediaType,
		FileID:     fileID,
		SenderName: GetUserDisplayName(target.Sender),
		Note:       note,
		SavedAt:    time.Now().Unix(),
	}
	items = append(items, item)

	if err := s.saveItems(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, items); err != nil {
		return c.Reply("⚠️ 保存失败: " + err.Error())
	}

	index := len(items)

	reply := fmt.Sprintf(
		"✅ *已保存媒体*\n\n"+
			"📋 类型: *%s*\n"+
			"📝 备注: %s\n"+
			"👤 来源: %s\n"+
			"🔢 序号: *%d*",
		s.typeLabel(mediaType),
		escapeMarkdown(note),
		escapeMarkdown(item.SenderName),
		index,
	)

	return c.Reply(reply, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *MediaSaver) handleList(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	items := s.loadItems(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if len(items) == 0 {
		return c.Reply("📭 暂无收藏\n使用 `/save` 回复媒体消息来保存", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	// 最多显示最近 20 条
	start := 0
	if len(items) > 20 {
		start = len(items) - 20
	}
	display := items[start:]

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("💾 *媒体收藏列表 (%d/%d)*\n\n", len(items), len(items)))

	for i, item := range display {
		idx := start + i + 1
		noteDisplay := item.Note
		if noteDisplay == "" {
			noteDisplay = "(无备注)"
		}
		if len(noteDisplay) > 30 {
			noteDisplay = noteDisplay[:30] + "..."
		}
		sb.WriteString(fmt.Sprintf("%d. [%s] %s\n   👤 %s\n\n",
			idx, s.typeLabel(item.Type), escapeMarkdown(noteDisplay), escapeMarkdown(item.SenderName)))
	}

	sb.WriteString("获取: `/saved_get <序号>`\n删除: `/saved_remove <序号>`")

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *MediaSaver) handleGet(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /saved_get <序号>\n使用 /saved_list 查看序号")
	}

	index, err := strconv.Atoi(args[1])
	if err != nil || index < 1 {
		return c.Reply("⚠️ 请输入有效的序号")
	}

	items := s.loadItems(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if index > len(items) {
		return c.Reply(fmt.Sprintf("⚠️ 序号超出范围，当前共 %d 条收藏", len(items)))
	}

	item := items[index-1]

	if skillCtx.Bot == nil {
		return c.Reply("⚠️ 机器人未就绪")
	}

	// 根据类型发送媒体
	chat := msg.Chat
	file := telebot.File{FileID: item.FileID}

	caption := fmt.Sprintf("💾 收藏 #%d\n👤 %s\n📝 %s",
		index, item.SenderName, item.Note)

	var sendErr error
	switch item.Type {
	case "photo":
		_, sendErr = skillCtx.Bot.Send(chat, &telebot.Photo{File: file, Caption: caption})
	case "video":
		_, sendErr = skillCtx.Bot.Send(chat, &telebot.Video{File: file, Caption: caption})
	case "document":
		_, sendErr = skillCtx.Bot.Send(chat, &telebot.Document{File: file, Caption: caption})
	case "voice":
		_, sendErr = skillCtx.Bot.Send(chat, &telebot.Voice{File: file})
	case "video_note":
		_, sendErr = skillCtx.Bot.Send(chat, &telebot.VideoNote{File: file})
	case "animation":
		_, sendErr = skillCtx.Bot.Send(chat, &telebot.Animation{File: file, Caption: caption})
	case "audio":
		_, sendErr = skillCtx.Bot.Send(chat, &telebot.Audio{File: file, Caption: caption})
	default:
		return c.Reply(fmt.Sprintf("⚠️ 不支持的媒体类型: %s", item.Type))
	}

	if sendErr != nil {
		return c.Reply("⚠️ 发送失败，文件可能已失效: " + sendErr.Error())
	}

	return nil
}

func (s *MediaSaver) handleRemove(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /saved_remove <序号>")
	}

	index, err := strconv.Atoi(args[1])
	if err != nil || index < 1 {
		return c.Reply("⚠️ 请输入有效的序号")
	}

	items := s.loadItems(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if index > len(items) {
		return c.Reply(fmt.Sprintf("⚠️ 序号超出范围，当前共 %d 条收藏", len(items)))
	}

	removed := items[index-1]
	items = append(items[:index-1], items[index:]...)

	if len(items) == 0 {
		skillCtx.Redis.Del(context.Background(), s.redisKey(skillCtx.BotID, skillCtx.ChatID))
	} else {
		if err := s.saveItems(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, items); err != nil {
			return c.Reply("⚠️ 删除失败: " + err.Error())
		}
	}

	return c.Reply(fmt.Sprintf("✅ 已删除收藏 #%d [%s]", index, s.typeLabel(removed.Type)))
}

func (s *MediaSaver) handleClear(c telebot.Context) error {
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

	count, _ := skillCtx.Redis.LLen(context.Background(), s.redisKey(skillCtx.BotID, skillCtx.ChatID)).Result()
	skillCtx.Redis.Del(context.Background(), s.redisKey(skillCtx.BotID, skillCtx.ChatID))

	return c.Reply(fmt.Sprintf("✅ 已清空所有收藏 (%d 条)", count))
}

// ============ 媒体提取 ============

// extractMedia 从消息中提取媒体类型和 file_id
func (s *MediaSaver) extractMedia(msg *telebot.Message) (mediaType, fileID string) {
	if msg == nil {
		return "", ""
	}
	switch {
	case msg.Photo != nil:
		// Photo 是一个 PhotoSize 切片，取最大尺寸的 file_id
		// telebot 中 msg.Photo 是最后一张（最高分辨率）
		return "photo", msg.Photo.FileID
	case msg.Video != nil:
		return "video", msg.Video.FileID
	case msg.Document != nil:
		return "document", msg.Document.FileID
	case msg.Voice != nil:
		return "voice", msg.Voice.FileID
	case msg.VideoNote != nil:
		return "video_note", msg.VideoNote.FileID
	case msg.Animation != nil:
		return "animation", msg.Animation.FileID
	case msg.Audio != nil:
		return "audio", msg.Audio.FileID
	}
	return "", ""
}

// typeLabel 返回媒体类型的中文标签
func (s *MediaSaver) typeLabel(t string) string {
	labels := map[string]string{
		"photo":      "图片",
		"video":      "视频",
		"document":   "文件",
		"voice":      "语音",
		"video_note": "视频消息",
		"animation":  "动图",
		"audio":      "音频",
	}
	if label, ok := labels[t]; ok {
		return label
	}
	return t
}

// ============ Redis 辅助 ============

func (s *MediaSaver) redisKey(botID string, chatID int64) string {
	return fmt.Sprintf("saved:%s:%d", botID, chatID)
}

func (s *MediaSaver) loadItems(rdb *redis.Client, botID string, chatID int64) []SavedMedia {
	key := s.redisKey(botID, chatID)
	data, err := rdb.LRange(context.Background(), key, 0, -1).Result()
	if err != nil || len(data) == 0 {
		return nil
	}

	items := make([]SavedMedia, 0, len(data))
	for _, raw := range data {
		var item SavedMedia
		if err := json.Unmarshal([]byte(raw), &item); err == nil {
			items = append(items, item)
		}
	}
	return items
}

func (s *MediaSaver) saveItems(rdb *redis.Client, botID string, chatID int64, items []SavedMedia) error {
	key := s.redisKey(botID, chatID)
	cctx := context.Background()

	// 先删除旧数据，再重新写入
	rdb.Del(cctx, key)

	if len(items) == 0 {
		return nil
	}

	// 批量写入
	values := make([]interface{}, len(items))
	for i, item := range items {
		jsonData, err := json.Marshal(item)
		if err != nil {
			return err
		}
		values[i] = string(jsonData)
	}

	return rdb.RPush(cctx, key, values...).Err()
}
