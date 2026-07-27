package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
	"github.com/telegrambothub/backend/internal/skills"
)

type PublicAPIHandler struct {
	registry *skills.SkillRegistry
}

func NewPublicAPIHandler(registry *skills.SkillRegistry) *PublicAPIHandler {
	return &PublicAPIHandler{registry: registry}
}

func (h *PublicAPIHandler) ListBots(c *gin.Context) {
	userID := middleware.GetUserID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, user_id, username, first_name, status, created_at, updated_at
		 FROM bots
		 WHERE user_id = $1
		 ORDER BY created_at DESC`, userID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	var bots []models.Bot
	for rows.Next() {
		var b models.Bot
		if err := rows.Scan(&b.ID, &b.UserID, &b.Username, &b.FirstName, &b.Status, &b.CreatedAt, &b.UpdatedAt); err != nil {
			continue
		}
		bots = append(bots, b)
	}
	if bots == nil {
		bots = []models.Bot{}
	}
	c.JSON(http.StatusOK, bots)
}

func (h *PublicAPIHandler) ListBotChats(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")

	if !AuthorizeBot(c, userID, botID) {
		return
	}

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, bot_id, title, type, member_count, created_at
		 FROM chats WHERE bot_id = $1 ORDER BY created_at DESC`, botID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	var chats []models.Chat
	for rows.Next() {
		var ch models.Chat
		if err := rows.Scan(&ch.ID, &ch.BotID, &ch.Title, &ch.Type, &ch.MemberCount, &ch.CreatedAt); err != nil {
			continue
		}
		chats = append(chats, ch)
	}
	if chats == nil {
		chats = []models.Chat{}
	}
	c.JSON(http.StatusOK, chats)
}

func (h *PublicAPIHandler) ListSkills(c *gin.Context) {
	c.JSON(http.StatusOK, h.registry.Definitions())
}
