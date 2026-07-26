package skills

import (
	"context"
	"fmt"
	"strconv"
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

// ensureChatRegistered 确保群组在数据库中注册
func EnsureChatRegistered(botID string, chat *telebot.Chat) {
	title := chat.Title
	if title == "" {
		title = "Private Chat"
	}
	database.Pool.Exec(context.Background(),
		`INSERT INTO chats (id, bot_id, title, type, member_count)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (id) DO UPDATE SET title = $3, type = $4, member_count = $5, updated_at = NOW()`,
		chat.ID, botID, title, string(chat.Type), 0)
}
