package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
)

func AuthorizeBot(c *gin.Context, userID, botID string) bool {
	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT user_id FROM bots WHERE id = $1`, botID).Scan(&ownerID)
	if err != nil {
		Error(c, http.StatusNotFound, "Bot 不存在")
		return false
	}
	if ownerID != userID {
		Error(c, http.StatusForbidden, "无权操作")
		return false
	}
	return true
}

func AuthorizeChat(c *gin.Context, userID, botID string, chatID int64) bool {
	if !AuthorizeBot(c, userID, botID) {
		return false
	}

	var exists bool
	err := database.Pool.QueryRow(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM chats WHERE id = $1 AND bot_id = $2)`,
		chatID, botID).Scan(&exists)
	if err != nil || !exists {
		Error(c, http.StatusNotFound, "群组不存在")
		return false
	}
	return true
}

func AuthorizeRule(c *gin.Context, userID, ruleID string) bool {
	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM rules WHERE id = $1`, ruleID).Scan(&ownerID)
	if err != nil {
		Error(c, http.StatusNotFound, "规则不存在")
		return false
	}
	if ownerID != userID {
		Error(c, http.StatusForbidden, "无权操作")
		return false
	}
	return true
}

func AuthorizeRuleScope(c *gin.Context, userID string, botID *string, chatID *int64) bool {
	if botID == nil {
		if chatID != nil {
			Error(c, http.StatusForbidden, "无权操作指定的 Bot 或群组")
			return false
		}
		return true
	}
	if chatID == nil {
		return AuthorizeBot(c, userID, *botID)
	}
	return AuthorizeChat(c, userID, *botID, *chatID)
}
