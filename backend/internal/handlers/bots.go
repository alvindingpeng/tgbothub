package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
)

type BotHandler struct {
	engine *botengine.Engine
}

func NewBotHandler(engine *botengine.Engine) *BotHandler {
	return &BotHandler{engine: engine}
}

// List 获取当前用户的 bot 列表
func (h *BotHandler) List(c *gin.Context) {
	userID := middleware.GetUserID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT b.id, b.user_id, b.username, b.first_name, b.status, b.created_at, b.updated_at,
		        COUNT(DISTINCT ch.id) as chat_count,
		        COUNT(ml.id) FILTER (WHERE ml.created_at > NOW() - INTERVAL '24 hours') as msg_count
		 FROM bots b
		 LEFT JOIN chats ch ON ch.bot_id = b.id
		 LEFT JOIN message_logs ml ON ml.bot_id = b.id
		 WHERE b.user_id = $1
		 GROUP BY b.id
		 ORDER BY b.created_at DESC`, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败: " + err.Error()})
		return
	}
	defer rows.Close()

	var bots []models.BotWithStats
	for rows.Next() {
		var b models.BotWithStats
		if err := rows.Scan(&b.ID, &b.UserID, &b.Username, &b.FirstName, &b.Status,
			&b.CreatedAt, &b.UpdatedAt, &b.ChatCount, &b.MsgCount); err != nil {
			continue
		}
		b.Online = h.engine.IsOnline(b.ID)
		bots = append(bots, b)
	}

	if bots == nil {
		bots = []models.BotWithStats{}
	}
	c.JSON(http.StatusOK, bots)
}

// telegramBotInfo 存储 Telegram getMe 响应
type telegramBotInfo struct {
	OK     bool `json:"ok"`
	Result *struct {
		ID        int64  `json:"id"`
		IsBot     bool   `json:"is_bot"`
		FirstName string `json:"first_name"`
		Username  string `json:"username"`
	} `json:"result"`
	Description string `json:"description"`
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// validateBotToken 通过 Telegram API getMe 验证 token 并获取 bot 信息
func validateBotToken(ctx context.Context, token string) (username, firstName string, err error) {
	url := fmt.Sprintf("https://api.telegram.org/bot%s/getMe", token)

	// 自定义 Dialer，优先 IPv4 并设置连接/握手超时，避免 DNS/IPv6 fallback 卡住
	dialer := &net.Dialer{
		Timeout:   3 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	// 优先 IPv4，避免 IPv6 解析超时
	dialer.Control = nil
	if dialContext, ok := ctx.Deadline(); ok {
		_ = dialContext
	}

	client := &http.Client{
		Timeout: 8 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				// 强制使用 tcp4，避免 IPv6 问题
				return dialer.DialContext(ctx, "tcp4", addr)
			},
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 5 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			IdleConnTimeout:       30 * time.Second,
		},
	}

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", "", fmt.Errorf("创建请求失败: %v", err)
	}

	log.Printf("🌐 正在验证 Telegram token: %s...", url[:min(len(url), 60)])
	start := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(start)
	log.Printf("🌐 Telegram API 响应时间: %v, err: %v", elapsed, err)
	if err != nil {
		return "", "", fmt.Errorf("无法连接 Telegram API，请稍后重试 (%v)", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", fmt.Errorf("读取响应失败: %v", err)
	}

	var info telegramBotInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return "", "", fmt.Errorf("解析响应失败: %v", err)
	}

	if !info.OK || info.Result == nil {
		return "", "", fmt.Errorf("Bot Token 无效: %s", info.Description)
	}

	return info.Result.Username, info.Result.FirstName, nil
}

// Create 添加新 bot
func (h *BotHandler) Create(c *gin.Context) {
	log.Printf("🤖 开始创建 bot，userID=%s", middleware.GetUserID(c))
	userID := middleware.GetUserID(c)

	var req models.CreateBotRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	// 通过 Telegram API 验证 token（带 HTTP 超时）
	log.Printf("🤖 准备验证 token: %s...", req.Token[:min(len(req.Token), 20)])
	botUsername, botFirstName, err := validateBotToken(c.Request.Context(), req.Token)
	if err != nil {
		log.Printf("🤖 token 验证失败: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	log.Printf("🤖 token 验证成功, username=@%s, first_name=%s", botUsername, botFirstName)

	// 加密 token
	encToken, err := middleware.EncryptToken(req.Token)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Token 加密失败"})
		return
	}

	// 检查 plan 限制
	var plan, maxBotsStr string
	database.Pool.QueryRow(context.Background(), `SELECT plan FROM users WHERE id=$1`, userID).Scan(&plan)
	database.Pool.QueryRow(context.Background(),
		`SELECT value FROM system_settings WHERE key=$1`, "plan_"+plan+"_max_bots").Scan(&maxBotsStr)
	if maxBotsStr != "" && maxBotsStr != "-1" {
		var currentBots int
		database.Pool.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM bots WHERE user_id=$1`, userID).Scan(&currentBots)
		maxBots := 0
		fmt.Sscanf(maxBotsStr, "%d", &maxBots)
		if currentBots >= maxBots {
			c.JSON(http.StatusForbidden, gin.H{"error": fmt.Sprintf("已达到 %s 等级的 Bot 数量上限（%d 个），请升级会员等级", plan, maxBots)})
			return
		}
	}

	// 存入数据库
	log.Printf("🤖 正在保存 bot 到数据库...")
	var bot models.Bot
	err = database.Pool.QueryRow(context.Background(),
		`INSERT INTO bots (user_id, token_enc, username, first_name, status)
		 VALUES ($1, $2, $3, $4, 'active')
		 RETURNING id, user_id, username, first_name, status, created_at, updated_at`,
		userID, encToken, botUsername, botFirstName).
		Scan(&bot.ID, &bot.UserID, &bot.Username, &bot.FirstName, &bot.Status, &bot.CreatedAt, &bot.UpdatedAt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败: " + err.Error()})
		return
	}
	log.Printf("🤖 bot 已保存到数据库, id=%s", bot.ID)

	// 异步启动 bot 实例（不阻塞用户请求）
	go func() {
		log.Printf("🤖 后台启动 bot id=%s", bot.ID)
		if err := h.engine.StartBot(bot.ID, encToken); err != nil {
			log.Printf("🤖 bot 启动失败 id=%s: %v", bot.ID, err)
			database.Pool.Exec(context.Background(),
				`UPDATE bots SET status = 'error' WHERE id = $1`, bot.ID)
		} else {
			log.Printf("🤖 bot 启动成功 id=%s", bot.ID)
		}
	}()

	log.Printf("🤖 创建完成，返回响应")
	c.JSON(http.StatusCreated, bot)
}

// Delete 删除 bot
func (h *BotHandler) Delete(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")

	// 验证所有权
	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT user_id FROM bots WHERE id = $1`, botID).Scan(&ownerID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Bot 不存在"})
		return
	}
	if ownerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	// 停止 bot
	h.engine.StopBot(botID)

	// 删除
	_, err = database.Pool.Exec(context.Background(),
		`DELETE FROM bots WHERE id = $1`, botID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

// GetProcessStatus 返回 Bot 子进程状态
func (h *BotHandler) GetProcessStatus(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")

	// 验证所有权
	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT user_id FROM bots WHERE id = $1`, botID).Scan(&ownerID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Bot 不存在"})
		return
	}
	if ownerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	status := h.engine.GetProcessStatus(botID)
	c.JSON(http.StatusOK, status)
}

// RestartBot 重启 Bot 子进程
func (h *BotHandler) RestartBot(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")

	// 验证所有权
	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT user_id FROM bots WHERE id = $1`, botID).Scan(&ownerID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Bot 不存在"})
		return
	}
	if ownerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	if err := h.engine.RestartBot(botID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重启失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "重启成功"})
}

// GetChats 获取 bot 所在的群组列表
func (h *BotHandler) GetChats(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")

	// 验证所有权
	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT user_id FROM bots WHERE id = $1`, botID).Scan(&ownerID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Bot 不存在"})
		return
	}
	if ownerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, bot_id, title, type, member_count, created_at
		 FROM chats WHERE bot_id = $1 ORDER BY created_at DESC`, botID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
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

// AddChat 手动添加群组（通过 Telegram getChat API 验证）
func (h *BotHandler) AddChat(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")

	// 验证所有权
	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT user_id FROM bots WHERE id = $1`, botID).Scan(&ownerID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Bot 不存在"})
		return
	}
	if ownerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	var req struct {
		ChatID int64 `json:"chat_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效: 需要 chat_id"})
		return
	}

	// 通过 IPC 调用 worker 解析群组
	chatInfo, err := h.engine.IPCChatByID(botID, req.ChatID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无法获取群组信息，请确认 Bot 已运行且 Chat ID 正确"})
		return
	}

	title := chatInfo.Title
	if title == "" {
		title = "Telegram Chat"
	}

	// 存入数据库
	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO chats (id, bot_id, title, type, member_count)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (id) DO UPDATE SET title=$3, type=$4, updated_at=NOW()`,
		chatInfo.ID, botID, title, chatInfo.Type, 0)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存群组失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":           chatInfo.ID,
		"bot_id":       botID,
		"title":        title,
		"type":         chatInfo.Type,
		"member_count": 0,
	})
}

// ToggleStatus 启停 bot
func (h *BotHandler) ToggleStatus(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")

	var ownerID string
	var currentStatus string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT user_id, status FROM bots WHERE id = $1`, botID).Scan(&ownerID, &currentStatus)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Bot 不存在"})
		return
	}
	if ownerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	var req struct {
		Action string `json:"action"` // start / stop
	}
	// Try to parse body, but don't fail if empty
	_ = c.ShouldBindJSON(&req)

	// If no action specified, toggle based on current status
	if req.Action == "" {
		if currentStatus == "active" {
			req.Action = "stop"
		} else {
			req.Action = "start"
		}
	}

	var encToken string
	err = database.Pool.QueryRow(context.Background(),
		`SELECT token_enc FROM bots WHERE id = $1`, botID).Scan(&encToken)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}

	switch req.Action {
	case "stop":
		h.engine.StopBot(botID)
		database.Pool.Exec(context.Background(),
			`UPDATE bots SET status = 'paused' WHERE id = $1`, botID)
		c.JSON(http.StatusOK, gin.H{"status": "paused"})

	case "start":
		if err := h.engine.StartBot(botID, encToken); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "启动失败: " + err.Error()})
			return
		}
		database.Pool.Exec(context.Background(),
			`UPDATE bots SET status = 'active' WHERE id = $1`, botID)
		c.JSON(http.StatusOK, gin.H{"status": "active"})

	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效操作"})
	}
}

// Webhook 处理 Telegram Webhook 回调
func (h *BotHandler) Webhook(c *gin.Context) {
	// 验证 Webhook Secret Token（如果配置了）
	secret := os.Getenv("WEBHOOK_SECRET")
	if secret != "" {
		token := c.GetHeader("X-Telegram-Bot-Api-Secret-Token")
		if token != secret {
			c.JSON(http.StatusForbidden, gin.H{"error": "无效的 webhook secret"})
			return
		}
	}

	botID := c.Param("botId")
	// Webhook 模式由 telebot 内部处理，这里仅做路由
	c.JSON(http.StatusOK, gin.H{"ok": true, "bot_id": botID})
}
