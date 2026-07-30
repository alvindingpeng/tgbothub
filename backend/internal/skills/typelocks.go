package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

// TypeLocks 消息类型锁定技能
// 参考 Rose Locks：支持锁定 sticker/photo/gif/video/voice/forward/URL/emoji 等消息类型
type TypeLocks struct{}

// 支持锁定的消息类型列表
var lockableTypes = []struct {
	Key  string
	Name string
	Icon string
}{
	{"lock_sticker", "贴纸", "🎭"},
	{"lock_photo", "图片", "🖼️"},
	{"lock_gif", "GIF 动图", "🎞️"},
	{"lock_video", "视频", "🎬"},
	{"lock_voice", "语音", "🎤"},
	{"lock_video_note", "视频消息", "📹"},
	{"lock_document", "文件", "📄"},
	{"lock_forward", "转发", "↩️"},
	{"lock_emoji", "表情包", "😀"},
	{"lock_contact", "联系人", "👤"},
	{"lock_location", "地理位置", "📍"},
	{"lock_poll", "投票", "📊"},
	{"lock_game", "游戏", "🎮"},
	{"lock_audio", "音乐", "🎵"},
	{"lock_text", "纯文本", "💬"},
}

func (s *TypeLocks) Manifest() SkillManifest {
	fields := []ConfigField{
		{Key: "admin_exempt", Label: "管理员豁免", Type: "toggle", Default: true, Hint: "管理员发送的消息不受类型锁定限制"},
		{Key: "warning_text", Label: "警告文案", Type: "text", Default: "⚠️ 该消息类型已被锁定，请勿发送。", Placeholder: "发送给违规用户的提示消息"},
		{Key: "delete_delay", Label: "警告删除延迟(秒)", Type: "number", Default: 5, Min: intPtr(0), Max: intPtr(60), Hint: "警告消息显示多少秒后自动删除，0 表示不删除"},
	}

	// 为每种可锁定类型生成配置项
	for _, lt := range lockableTypes {
		fields = append(fields, ConfigField{
			Key:     lt.Key,
			Label:   lt.Name,
			Type:    "toggle",
			Default: false,
			Hint:    fmt.Sprintf("锁定%s消息，发送后自动删除", lt.Name),
		})
	}

	return SkillManifest{
		ID:           "type-locks",
		Name:         "消息类型锁定",
		Description:  "锁定 sticker/photo/gif/video/voice/forward/emoji 等 15 种消息类型 · 管理员可白名单特定类型",
		Category:     "content",
		Icon:         "lock",
		Tier:         "free",
		Version:      "1.0.0",
		ConfigSchema: fields,
	}
}

func (s *TypeLocks) Priority() int { return 1 } // 优先于反垃圾执行

func (s *TypeLocks) Commands() []SkillCommand {
	return []SkillCommand{
		{
			Name:        "typelocks_status",
			Description: "查看当前消息类型锁定状态",
			AdminOnly:   false,
			Handler:     s.handleStatus,

			Usage:    "/typelocks_status",
			Examples: []string{"/typelocks_status"}},
		{
			Name:        "typelocks_lock",
			Description: "锁定某种消息类型: /typelocks_lock <类型>",
			AdminOnly:   true,
			Handler:     s.handleLock,

			Usage:    "/typelocks_lock <类型>",
			Examples: []string{"/typelocks_lock sticker"}},
		{
			Name:        "typelocks_unlock",
			Description: "解锁某种消息类型: /typelocks_unlock <类型>",
			AdminOnly:   true,
			Handler:     s.handleUnlock,

			Usage:    "/typelocks_unlock <类型>",
			Examples: []string{"/typelocks_unlock sticker"}},
		{
			Name:        "typelocks_lockall",
			Description: "一键锁定所有消息类型",
			AdminOnly:   true,
			Handler:     s.handleLockAll,

			Usage:    "/typelocks_lockall",
			Examples: []string{"/typelocks_lockall"}},
		{
			Name:        "typelocks_unlockall",
			Description: "一键解锁所有消息类型",
			AdminOnly:   true,
			Handler:     s.handleUnlockAll,

			Usage:    "/typelocks_unlockall",
			Examples: []string{"/typelocks_unlockall"}},
	}
}

func (s *TypeLocks) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg.Chat == nil || msg.Sender == nil {
		return nil
	}

	// 管理员豁免
	adminExempt, _ := ctx.Config["admin_exempt"].(bool)
	if adminExempt && ctx.Bot != nil && IsAdmin(ctx.Bot, msg.Chat, msg.Sender) {
		return nil
	}

	// 检测消息类型并判断是否被锁定
	lockedType := s.detectLockedType(ctx.Config, msg)
	if lockedType == "" {
		return nil
	}

	// 删除消息并发送警告
	if ctx.Bot != nil {
		_ = ctx.Bot.Delete(msg)

		warningText := "⚠️ 该消息类型已被锁定，请勿发送。"
		if wt, ok := ctx.Config["warning_text"].(string); ok && wt != "" {
			warningText = wt
		}

		_, err := ctx.Bot.Send(msg.Chat, fmt.Sprintf("%s\n（类型: %s）", warningText, lockedType))
		if err != nil {
			return nil
		}
	}

	ctx.Logger("deleted", "type-locks", fmt.Sprintf("%s 类型消息已删除", lockedType))
	return nil
}

func (s *TypeLocks) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *TypeLocks) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *TypeLocks) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 类型检测 ============

func (s *TypeLocks) detectLockedType(config map[string]interface{}, msg *telebot.Message) string {
	checks := []struct {
		key    string
		name   string
		locked func() bool
	}{
		{"lock_sticker", "贴纸", func() bool { return msg.Sticker != nil }},
		{"lock_photo", "图片", func() bool { return msg.Photo != nil }},
		{"lock_video", "视频", func() bool { return msg.Video != nil }},
		{"lock_voice", "语音", func() bool { return msg.Voice != nil }},
		{"lock_video_note", "视频消息", func() bool { return msg.VideoNote != nil }},
		{"lock_document", "文件", func() bool { return msg.Document != nil }},
		{"lock_forward", "转发", func() bool { return msg.IsForwarded() }},
		{"lock_emoji", "表情包", func() bool { return msg.Animation != nil }},
		{"lock_contact", "联系人", func() bool { return msg.Contact != nil }},
		{"lock_location", "地理位置", func() bool { return msg.Location != nil || msg.Venue != nil }},
		{"lock_poll", "投票", func() bool { return msg.Poll != nil }},
		{"lock_game", "游戏", func() bool { return msg.Game != nil }},
		{"lock_audio", "音乐", func() bool { return msg.Audio != nil }},
		{"lock_gif", "GIF 动图", func() bool { return msg.Animation != nil }},
	}

	for _, check := range checks {
		if locked, _ := config[check.key].(bool); locked && check.locked() {
			return check.name
		}
	}

	return ""
}

// ============ 命令处理器 ============

func (s *TypeLocks) handleStatus(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return c.Reply("❌ 无法获取群组信息")
	}

	config := s.loadConfig(c)

	var locked []string
	var unlocked []string
	for _, lt := range lockableTypes {
		if isLocked, _ := config[lt.Key].(bool); isLocked {
			locked = append(locked, lt.Icon+" "+lt.Name)
		} else {
			unlocked = append(unlocked, lt.Icon+" "+lt.Name)
		}
	}

	statusText := "🔒 **消息类型锁定状态**\n\n"
	if len(locked) > 0 {
		statusText += "🔴 已锁定:\n" + strings.Join(locked, "\n") + "\n\n"
	} else {
		statusText += "🔴 已锁定: 无\n\n"
	}
	if len(unlocked) > 0 {
		statusText += "🟢 未锁定:\n" + strings.Join(unlocked, "\n")
	}

	adminExempt, _ := config["admin_exempt"].(bool)
	statusText += fmt.Sprintf("\n\n管理员豁免: %s", boolToOnOff(adminExempt))

	return c.Reply(statusText, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *TypeLocks) handleLock(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /typelocks_lock <类型>\n可用类型: sticker, photo, gif, video, voice, video_note, document, forward, emoji, contact, location, poll, game, audio, text")
	}

	typeName := strings.ToLower(args[1])
	key := "lock_" + typeName

	// 验证是否是有效的类型
	valid := false
	for _, lt := range lockableTypes {
		if lt.Key == key {
			valid = true
			break
		}
	}
	if !valid {
		return c.Reply("❌ 无效的消息类型: " + typeName + "\n可用类型: sticker, photo, gif, video, voice, video_note, document, forward, emoji, contact, location, poll, game, audio, text")
	}

	if err := s.updateConfig(c, key, true); err != nil {
		return c.Reply("❌ 更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 已锁定 %s 消息类型", typeName))
}

func (s *TypeLocks) handleUnlock(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /typelocks_unlock <类型>")
	}

	typeName := strings.ToLower(args[1])
	key := "lock_" + typeName

	if err := s.updateConfig(c, key, false); err != nil {
		return c.Reply("❌ 更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 已解锁 %s 消息类型", typeName))
}

func (s *TypeLocks) handleLockAll(c telebot.Context) error {
	config := s.loadConfig(c)
	for _, lt := range lockableTypes {
		config[lt.Key] = true
	}

	configJSON, err := json.Marshal(config)
	if err != nil {
		return c.Reply("❌ 更新失败")
	}

	botID, chatID := s.getBotAndChatID(c)
	_, err = database.Pool.Exec(context.Background(),
		`UPDATE skill_instances SET config = $1
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'type-locks'`,
		configJSON, botID, chatID)
	if err != nil {
		return c.Reply("❌ 更新失败，请稍后重试。")
	}

	return c.Reply("✅ 已锁定所有消息类型（管理员仍可发送）")
}

func (s *TypeLocks) handleUnlockAll(c telebot.Context) error {
	config := s.loadConfig(c)
	for _, lt := range lockableTypes {
		config[lt.Key] = false
	}

	configJSON, err := json.Marshal(config)
	if err != nil {
		return c.Reply("❌ 更新失败")
	}

	botID, chatID := s.getBotAndChatID(c)
	_, err = database.Pool.Exec(context.Background(),
		`UPDATE skill_instances SET config = $1
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'type-locks'`,
		configJSON, botID, chatID)
	if err != nil {
		return c.Reply("❌ 更新失败，请稍后重试。")
	}

	return c.Reply("✅ 已解锁所有消息类型")
}

// ============ 配置辅助 ============

func (s *TypeLocks) updateConfig(c telebot.Context, key string, value interface{}) error {
	config := s.loadConfig(c)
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
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'type-locks'`,
		configJSON, botID, chatID)
	return err
}

func (s *TypeLocks) loadConfig(c telebot.Context) map[string]interface{} {
	botID, chatID := s.getBotAndChatID(c)

	config := s.defaultConfig()

	if botID == "" {
		return config
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'type-locks'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	return config
}

func (s *TypeLocks) defaultConfig() map[string]interface{} {
	config := map[string]interface{}{
		"admin_exempt": true,
		"warning_text": "⚠️ 该消息类型已被锁定，请勿发送。",
		"delete_delay": 5,
	}
	for _, lt := range lockableTypes {
		config[lt.Key] = false
	}
	return config
}

func (s *TypeLocks) getBotAndChatID(c telebot.Context) (string, int64) {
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
