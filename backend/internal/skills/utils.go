package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

// ============ 技能通用工具函数 ============

// isAdmin 检查用户是否为群管理员
func IsAdmin(bot *telebot.Bot, chat *telebot.Chat, user *telebot.User) bool {
	if user == nil || chat == nil {
		return false
	}
	admins, err := bot.AdminsOf(chat)
	if err != nil {
		return false
	}
	for _, admin := range admins {
		if admin.User.ID == user.ID {
			return true
		}
	}
	return false
}

// getUserDisplayName 获取用户显示名称
func GetUserDisplayName(user *telebot.User) string {
	if user.FirstName != "" {
		if user.LastName != "" {
			return user.FirstName + " " + user.LastName
		}
		return user.FirstName
	}
	if user.Username != "" {
		return "@" + user.Username
	}
	return "用户" + strconv.FormatInt(user.ID, 10)
}

// formatTimeAgo 格式化时间差为中文
func FormatTimeAgo(d time.Duration) string {
	if d < time.Minute {
		return "刚刚"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d分钟前", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d小时前", int(d.Hours()))
	}
	return fmt.Sprintf("%d天前", int(d.Hours()/24))
}

// logMessage 记录消息日志到数据库
func LogMessage(botID string, chatID int64, userID int64, username string, text string, action string, skillID string) {
	if len(text) > 500 {
		text = text[:500] + "..."
	}
	database.Pool.Exec(context.Background(),
		`INSERT INTO message_logs (bot_id, chat_id, user_id, username, text, action, skill)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		botID, chatID, userID, username, text, action, skillID)
}

// ============ 群组成员数 ============

// memberCountCache 缓存群组成员数，避免每条消息 / 每次调度都调用 Telegram API。
// 同一 bot-worker 进程内共享；缓存有效期 memberCountTTL，过期后重新拉取。
var (
	memberCountCache   = map[int64]memberCountEntry{}
	memberCountCacheMu sync.Mutex
	memberCountTTL     = 30 * time.Minute
)

type memberCountEntry struct {
	count int
	at    time.Time
}

// FetchChatMemberCount 获取群组真实成员数。
//
// 实现: 通过 telebot 的 Raw 接口调用 Telegram getChatMemberCount 端点。
// 注意 telebot v3.3.8 没有内置该方法，且其 Chat 结构体 JSON 序列化出来的是
// "id" 而非 Telegram 需要的 "chat_id"，因此这里显式构造 {"chat_id": ...} 负载。
//
// 带 TTL 缓存: 同一群组在 memberCountTTL 内只向 Telegram 请求一次，避免
// 高频消息造成 API 限流。private 类型群组无成员数概念，直接返回 0。
func FetchChatMemberCount(bot *telebot.Bot, chatID int64, chatType string) int {
	if bot == nil || chatType == "private" || chatType == "" {
		return 0
	}
	memberCountCacheMu.Lock()
	if e, ok := memberCountCache[chatID]; ok && time.Since(e.at) < memberCountTTL {
		c := e.count
		memberCountCacheMu.Unlock()
		return c
	}
	memberCountCacheMu.Unlock()

	count := getChatMemberCount(bot, chatID)
	if count <= 0 {
		return 0
	}
	memberCountCacheMu.Lock()
	memberCountCache[chatID] = memberCountEntry{count: count, at: time.Now()}
	memberCountCacheMu.Unlock()
	return count
}

func getChatMemberCount(bot *telebot.Bot, chatID int64) int {
	payload := struct {
		ChatID int64 `json:"chat_id"`
	}{ChatID: chatID}
	raw, err := bot.Raw("getChatMemberCount", payload)
	if err != nil {
		return 0
	}
	var resp struct {
		Ok     bool `json:"ok"`
		Result int  `json:"result"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return 0
	}
	if !resp.Ok {
		return 0
	}
	return resp.Result
}

// EnsureChatRegistered 确保群组在数据库中注册
//
// bot 为 *telebot.Bot 实例，用于实时拉取群组成员数（带缓存）。若调用方无
// bot 实例可传 nil，此时 member_count 保持原值（不强行置 0）。
func EnsureChatRegistered(botID string, chat *telebot.Chat, bot *telebot.Bot) {
	title := chat.Title
	if title == "" {
		title = "Private Chat"
	}
	memberCount := FetchChatMemberCount(bot, chat.ID, string(chat.Type))
	database.Pool.Exec(context.Background(),
		`INSERT INTO chats (id, bot_id, title, type, member_count)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (bot_id, id) DO UPDATE SET title = $3, type = $4, member_count = CASE WHEN $5 > 0 THEN $5 ELSE chats.member_count END, updated_at = NOW()`,
		chat.ID, botID, title, string(chat.Type), memberCount)
}
