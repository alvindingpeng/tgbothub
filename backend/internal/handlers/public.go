package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"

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
	tenantID := middleware.GetTenantID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, user_id, COALESCE(username,''), COALESCE(first_name,''), status, created_at, updated_at
		 FROM bots
		 WHERE tenant_id = $1
		 ORDER BY created_at DESC`, tenantID)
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
	botID := c.Param("id")

	if !authorizeBot(c, botID, PermissionView) {
		return
	}

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, bot_id, COALESCE(title,''), COALESCE(type,''), COALESCE(member_count,0), created_at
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

// ListGroups R7 开放 API：列出租户全部群组（跨 bot，scope: read:groups）。
func (h *PublicAPIHandler) ListGroups(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT c.id, c.bot_id, COALESCE(c.title,''), COALESCE(c.type,''), COALESCE(c.member_count,0), c.created_at
		 FROM chats c JOIN bots b ON b.id = c.bot_id
		 WHERE b.tenant_id = $1
		 ORDER BY c.created_at DESC`, tenantID)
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

// SendMessage R7 开放 API：通过指定 bot 向群组发送文本消息（scope: write:messages）。
// server 进程不持有 bot 长轮询实例，因此解密 token 后直调 Telegram Bot API。
func (h *PublicAPIHandler) SendMessage(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)

	var req struct {
		BotID     string `json:"bot_id" binding:"required"`
		ChatID    int64  `json:"chat_id" binding:"required"`
		Text      string `json:"text" binding:"required"`
		ParseMode string `json:"parse_mode"` // 可选: HTML / MarkdownV2
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效: bot_id/chat_id/text 必填")
		return
	}
	if len(req.Text) > 4000 {
		Error(c, http.StatusBadRequest, "text 过长（上限 4000 字符）")
		return
	}
	if req.ParseMode != "" && req.ParseMode != "HTML" && req.ParseMode != "MarkdownV2" {
		Error(c, http.StatusBadRequest, "parse_mode 仅支持 HTML / MarkdownV2")
		return
	}

	// 归属校验：bot 必须属于该 API Key 的租户
	if !AuthorizeBot(c, tenantID, req.BotID) {
		return
	}
	// 群归属校验：chat 必须属于该 bot
	var one int
	if err := database.Pool.QueryRow(context.Background(),
		`SELECT 1 FROM chats WHERE id = $1 AND bot_id = $2`, req.ChatID, req.BotID).Scan(&one); err != nil {
		Error(c, http.StatusNotFound, "群组不存在或不属于该 Bot")
		return
	}

	var encToken string
	if err := database.Pool.QueryRow(context.Background(),
		`SELECT token_enc FROM bots WHERE id = $1`, req.BotID).Scan(&encToken); err != nil {
		Error(c, http.StatusInternalServerError, "查询 Bot 失败")
		return
	}
	token, err := middleware.DecryptToken(encToken)
	if err != nil {
		Error(c, http.StatusInternalServerError, "Bot Token 解密失败")
		return
	}

	// 直调 Telegram Bot API sendMessage
	payload := map[string]interface{}{
		"chat_id": req.ChatID,
		"text":    req.Text,
	}
	if req.ParseMode != "" {
		payload["parse_mode"] = req.ParseMode
	}
	body, _ := json.Marshal(payload)
	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Post(
		"https://api.telegram.org/bot"+token+"/sendMessage",
		"application/json", bytes.NewReader(body))
	if err != nil {
		Error(c, http.StatusBadGateway, "调用 Telegram API 失败: "+err.Error())
		return
	}
	defer resp.Body.Close()

	var tgResp struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      struct {
			MessageID int `json:"message_id"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tgResp); err != nil || !tgResp.OK {
		desc := tgResp.Description
		if desc == "" {
			desc = "未知错误"
		}
		Error(c, http.StatusBadGateway, "Telegram 拒绝发送: "+desc)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"ok":         true,
		"message_id": tgResp.Result.MessageID,
		"chat_id":    req.ChatID,
	})
}
