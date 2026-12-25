package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
	"github.com/telegrambothub/backend/internal/planutil"
)

type BotHandler struct {
	engine *botengine.Engine
}

func NewBotHandler(engine *botengine.Engine) *BotHandler {
	return &BotHandler{engine: engine}
}

const botStatsJoins = `LEFT JOIN (SELECT bot_id, COUNT(*) AS chat_count FROM chats GROUP BY bot_id) ch ON ch.bot_id = b.id
	LEFT JOIN (
		SELECT bot_id, COUNT(*) AS msg_count FROM message_logs
		WHERE created_at > NOW() - INTERVAL '24 hours' GROUP BY bot_id
	) ml ON ml.bot_id = b.id`

const workerOnlineSQL = `(b.status='active' AND EXISTS(SELECT 1 FROM bot_runtime_leases l WHERE l.bot_id=b.id AND l.node_id=coalesce(b.node_id,'local') AND l.expires_at>now() AND l.worker_seen_at>now()-interval '35 seconds'))`

const botListStatsQuery = `SELECT b.id, b.user_id, COALESCE(b.username,''), COALESCE(b.first_name,''), b.status, b.created_at, b.updated_at,
	COALESCE(ch.chat_count, 0), COALESCE(ml.msg_count, 0), ` + workerOnlineSQL + `
	FROM bots b ` + botStatsJoins + `
	WHERE b.tenant_id = $1
	ORDER BY b.created_at DESC`

// List 获取当前用户的 bot 列表
func (h *BotHandler) List(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}

	rows, err := database.Pool.Query(context.Background(), botListStatsQuery, tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败: " + err.Error()})
		return
	}
	defer rows.Close()

	var bots []models.BotWithStats
	for rows.Next() {
		var b models.BotWithStats
		if err := rows.Scan(&b.ID, &b.UserID, &b.Username, &b.FirstName, &b.Status,
			&b.CreatedAt, &b.UpdatedAt, &b.ChatCount, &b.MsgCount, &b.Online); err != nil {
			continue
		}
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

	log.Printf("🌐 正在验证 Telegram bot token...")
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
	tenantID := middleware.GetTenantID(c)
	if !AuthorizeWorkspace(c, PermissionOperate) {
		return
	}

	var req models.CreateBotRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	// 通过 Telegram API 验证 token（带 HTTP 超时）
	log.Printf("🤖 准备验证 bot token")
	botUsername, botFirstName, err := validateBotToken(c.Request.Context(), req.Token)
	if err != nil {
		log.Printf("🤖 token 验证失败: %v", err)
		Error(c, http.StatusBadRequest, err.Error())
		return
	}
	log.Printf("🤖 token 验证成功, username=@%s, first_name=%s", botUsername, botFirstName)

	// 加密 token
	encToken, err := middleware.EncryptToken(req.Token)
	if err != nil {
		Error(c, http.StatusInternalServerError, "Token 加密失败")
		return
	}

	// 检查 plan 限制（统一读取 plan_features，含到期惰性降级）
	plan := planutil.EffectivePlanByTenant(context.Background(), database.Pool, tenantID)
	maxBots := planutil.FeatureInt(context.Background(), database.Pool, plan, "max_bots", -1)
	if maxBots >= 0 {
		var currentBots int
		database.Pool.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM bots WHERE tenant_id=$1`, tenantID).Scan(&currentBots)
		if currentBots >= maxBots {
			Errorf(c, http.StatusForbidden, "已达到 %s 等级的 Bot 数量上限（%d 个），请升级会员等级", plan, maxBots)
			return
		}
	}

	// 存入数据库
	log.Printf("🤖 正在保存 bot 到数据库...")
	var bot models.Bot
	ctx := c.Request.Context()
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		Error(c, 500, "storage unavailable")
		return
	}
	defer tx.Rollback(ctx)
	node, _, err := selectNode(ctx, tx, "", "", "", nil)
	if err != nil {
		Error(c, 409, "no node with available capacity")
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO bots(user_id,tenant_id,token_enc,username,first_name,status,node_id) VALUES($1,$2,$3,$4,$5,'active',$6)
 RETURNING id,user_id,username,first_name,status,created_at,updated_at`, userID, tenantID, encToken, botUsername, botFirstName, node).Scan(&bot.ID, &bot.UserID, &bot.Username, &bot.FirstName, &bot.Status, &bot.CreatedAt, &bot.UpdatedAt)
	if err != nil || tx.Commit(ctx) != nil {
		Error(c, 500, "保存失败")
		return
	}
	// Only the assigned node starts the bot on its next reconciliation pass.
	c.JSON(http.StatusCreated, bot)
}

// Delete 删除 bot
func (h *BotHandler) Delete(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	if !AuthorizeBot(c, userID, botID) {
		return
	}

	// 停止 bot
	h.engine.StopBot(botID)

	// 删除
	_, err := database.Pool.Exec(context.Background(),
		`DELETE FROM bots WHERE id = $1`, botID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "删除失败")
		return
	}

	Audit(c, "bot.delete", "bot", botID, nil)
	OKMessage(c, "已删除")
}

// GetProcessStatus 返回 Bot 子进程状态
func (h *BotHandler) GetProcessStatus(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")

	if !AuthorizeBot(c, userID, botID) {
		return
	}

	status := h.engine.GetProcessStatus(botID)
	c.JSON(http.StatusOK, status)
}

// RestartBot 重启 Bot 子进程
func (h *BotHandler) RestartBot(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")

	if !AuthorizeBot(c, userID, botID) {
		return
	}

	if err := h.engine.RestartBot(botID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重启失败: " + err.Error()})
		return
	}

	OKMessage(c, "重启成功")
}

// GetChats 获取 bot 所在的群组列表
func (h *BotHandler) GetChats(c *gin.Context) {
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

// AddChat 手动添加群组（通过 Telegram getChat API 验证）
func (h *BotHandler) AddChat(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")

	if !AuthorizeBot(c, userID, botID) {
		return
	}

	var req struct {
		ChatID int64 `json:"chat_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效: 需要 chat_id")
		return
	}

	if !h.canAddChat(middleware.GetTenantID(c)) {
		Error(c, http.StatusForbidden, "已达到当前会员等级的群组数量上限，请升级会员等级")
		return
	}

	// 通过 IPC 调用 worker 解析群组
	chatInfo, err := h.engine.IPCChatByID(botID, req.ChatID)
	if err != nil {
		Error(c, http.StatusBadRequest, "无法获取群组信息，请确认 Bot 已运行且 Chat ID 正确")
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
		 ON CONFLICT (bot_id, id) DO UPDATE SET title=$3, type=$4, updated_at=NOW()`,
		chatInfo.ID, botID, title, chatInfo.Type, 0)
	if err != nil {
		Error(c, http.StatusInternalServerError, "保存群组失败")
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

func (h *BotHandler) canAddChat(tenantID string) bool {
	plan := planutil.EffectivePlanByTenant(context.Background(), database.Pool, tenantID)
	maxChats := planutil.FeatureInt(context.Background(), database.Pool, plan, "max_chats", -1)
	if maxChats < 0 {
		return true
	}
	if maxChats == 0 {
		return false
	}

	var currentChats int
	if err := database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(DISTINCT ch.id)
		 FROM chats ch
		 JOIN bots b ON b.id = ch.bot_id
		 WHERE b.tenant_id = $1`, tenantID).Scan(&currentChats); err != nil {
		return false
	}
	return currentChats < maxChats
}

// ToggleStatus 启停 bot
func (h *BotHandler) ToggleStatus(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	if !AuthorizeBot(c, userID, botID) {
		return
	}

	var currentStatus string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT status FROM bots WHERE id = $1`, botID).Scan(&currentStatus)
	if err != nil {
		Error(c, http.StatusNotFound, "Bot 不存在")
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

	switch req.Action {
	case "start", "stop":
		status := "active"
		if req.Action == "stop" {
			status = "paused"
		}
		ctx := c.Request.Context()
		if status == "active" && currentStatus != "active" {
			tx, err := database.Pool.Begin(ctx)
			if err != nil {
				Error(c, 500, "storage unavailable")
				return
			}
			defer tx.Rollback(ctx)
			var current string
			if tx.QueryRow(ctx, `SELECT coalesce(node_id,'local') FROM bots WHERE id=$1 AND status<>'active' FOR UPDATE`, botID).Scan(&current) != nil {
				Error(c, 409, "bot state changed")
				return
			}
			target, _, err := selectNode(ctx, tx, "", current, "", nil)
			if err != nil {
				target, _, err = selectNode(ctx, tx, "", "", "", nil)
			}
			if err != nil {
				Error(c, 409, "no node with available capacity")
				return
			}
			if _, err = tx.Exec(ctx, `UPDATE bots SET status='active',node_id=$2 WHERE id=$1`, botID, target); err != nil || tx.Commit(ctx) != nil {
				Error(c, 500, "update bot failed")
				return
			}
		}
		if status == "paused" {
			if _, err = database.Pool.Exec(ctx, `UPDATE bots SET status='paused' WHERE id=$1`, botID); err != nil {
				Error(c, 500, "update bot failed")
				return
			}
			h.engine.StopBot(botID)
		}
		Audit(c, "bot."+req.Action, "bot", botID, nil)
		c.JSON(200, gin.H{"status": status})
	default:
		Error(c, http.StatusBadRequest, "无效操作")
	}
}

// Webhook 处理 Telegram Webhook 回调
// 收到 Telegram 推送的更新后，转发给对应 bot worker 的 IPC 端点由其处理
func (h *BotHandler) Webhook(c *gin.Context) {
	// 验证 Webhook Secret Token（如果配置了）
	secret := database.GetSetting(context.Background(), "bot_webhook_secret", "")
	if secret != "" {
		token := c.GetHeader("X-Telegram-Bot-Api-Secret-Token")
		if token != secret {
			Error(c, http.StatusForbidden, "无效的 webhook secret")
			return
		}
	}

	botID := c.Param("botId")
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		Error(c, http.StatusBadRequest, "读取请求体失败")
		return
	}

	if err := h.engine.ForwardWebhook(botID, body); err != nil {
		log.Printf("⚠️ Webhook 转发失败 bot=%s: %v", botID, err)
		c.JSON(http.StatusBadGateway, gin.H{"ok": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true, "bot_id": botID})
}
