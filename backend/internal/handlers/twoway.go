package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/twoway"
)

type TwoWayHandler struct{}

func (h *TwoWayHandler) authorized(c *gin.Context, permission string) (string, string, bool) {
	botID := c.Param("id")
	if !AuthorizeBot(c, middleware.GetUserID(c), botID) || (permission != "" && !AuthorizeWorkspace(c, permission)) {
		return "", "", false
	}
	return middleware.GetTenantID(c), botID, true
}

func (h *TwoWayHandler) Get(c *gin.Context) {
	tenantID, botID, ok := h.authorized(c, "")
	if !ok {
		return
	}
	var ownerID int64
	var operatorIDs []int64
	var enabled bool
	var welcome string
	var rate int
	err := database.Pool.QueryRow(c, `SELECT owner_telegram_user_id,
		COALESCE(NULLIF(operator_telegram_user_ids, ARRAY[]::BIGINT[]), ARRAY[owner_telegram_user_id]),
		enabled,welcome_message,rate_limit_per_minute FROM two_way_inboxes WHERE tenant_id=$1 AND bot_id=$2`, tenantID, botID).Scan(&ownerID, &operatorIDs, &enabled, &welcome, &rate)
	if err == pgx.ErrNoRows {
		c.JSON(http.StatusOK, gin.H{"owner_telegram_user_id": 0, "operator_telegram_user_ids": []int64{}, "enabled": false, "welcome_message": "", "rate_limit_per_minute": 10})
		return
	}
	if err != nil {
		Error(c, 500, "加载双向私聊配置失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"owner_telegram_user_id": ownerID, "operator_telegram_user_ids": operatorIDs, "enabled": enabled, "welcome_message": welcome, "rate_limit_per_minute": rate})
}

func (h *TwoWayHandler) Update(c *gin.Context) {
	tenantID, botID, ok := h.authorized(c, PermissionEdit)
	if !ok {
		return
	}
	var req struct {
		OwnerID     int64   `json:"owner_telegram_user_id"`
		OperatorIDs []int64 `json:"operator_telegram_user_ids"`
		Enabled     bool    `json:"enabled"`
		Welcome     string  `json:"welcome_message"`
		Rate        int     `json:"rate_limit_per_minute"`
	}
	if c.ShouldBindJSON(&req) != nil || req.OwnerID <= 0 || req.Rate < 1 || req.Rate > 60 || len(req.Welcome) > 1000 {
		Error(c, 400, "双向私聊配置无效")
		return
	}
	req.OperatorIDs = twoway.NormalizeOperatorIDs(req.OperatorIDs, req.OwnerID)
	tx, err := database.Pool.Begin(c)
	if err != nil {
		Error(c, 500, "保存双向私聊配置失败")
		return
	}
	defer tx.Rollback(c)
	var inboxID string
	err = tx.QueryRow(c, `INSERT INTO two_way_inboxes(tenant_id,bot_id,owner_telegram_user_id,operator_telegram_user_ids,enabled,welcome_message,rate_limit_per_minute)
		VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(tenant_id,bot_id) DO UPDATE SET owner_telegram_user_id=$3,operator_telegram_user_ids=$4,enabled=$5,welcome_message=$6,rate_limit_per_minute=$7,updated_at=NOW() RETURNING id`,
		tenantID, botID, req.OwnerID, req.OperatorIDs, req.Enabled, strings.TrimSpace(req.Welcome), req.Rate).Scan(&inboxID)
	if err == nil {
		_, err = tx.Exec(c, `UPDATE two_way_conversations SET assigned_operator_telegram_user_id=$2 WHERE inbox_id=$1 AND NOT COALESCE(assigned_operator_telegram_user_id=ANY($3),FALSE)`, inboxID, req.OwnerID, req.OperatorIDs)
	}
	if err == nil {
		err = tx.Commit(c)
	}
	if err != nil {
		Error(c, 500, "保存双向私聊配置失败")
		return
	}
	Audit(c, "two_way.update", "bot", botID, map[string]interface{}{"enabled": req.Enabled, "owner_telegram_user_id": req.OwnerID})
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *TwoWayHandler) Conversations(c *gin.Context) {
	tenantID, botID, ok := h.authorized(c, "")
	if !ok {
		return
	}
	rows, err := database.Pool.Query(c, `SELECT c.telegram_user_id,c.username,c.display_name,c.status,c.last_message_at,COALESCE(c.assigned_operator_telegram_user_id,i.owner_telegram_user_id),
		EXISTS(SELECT 1 FROM two_way_blocked_users b WHERE b.inbox_id=c.inbox_id AND b.telegram_user_id=c.telegram_user_id)
		FROM two_way_conversations c JOIN two_way_inboxes i ON i.id=c.inbox_id WHERE c.tenant_id=$1 AND c.bot_id=$2 ORDER BY c.last_message_at DESC LIMIT 100`, tenantID, botID)
	if err != nil {
		Error(c, 500, "加载会话失败")
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var userID, operatorID int64
		var username, name, status string
		var last interface{}
		var blocked bool
			if rows.Scan(&userID, &username, &name, &status, &last, &operatorID, &blocked) == nil {
			items = append(items, gin.H{"telegram_user_id": userID, "username": username, "display_name": name, "status": status, "last_message_at": last, "assigned_operator_telegram_user_id": operatorID, "blocked": blocked})
		}
	}
	c.JSON(200, items)
}

func (h *TwoWayHandler) Block(c *gin.Context) {
	tenantID, botID, ok := h.authorized(c, PermissionOperate)
	if !ok {
		return
	}
	var req struct {
		UserID int64  `json:"telegram_user_id"`
		Reason string `json:"reason"`
	}
	if c.ShouldBindJSON(&req) != nil || req.UserID <= 0 {
		Error(c, 400, "用户 ID 无效")
		return
	}
	tag, err := database.Pool.Exec(c, `INSERT INTO two_way_blocked_users(inbox_id,telegram_user_id,reason)
		SELECT id,$3,$4 FROM two_way_inboxes WHERE tenant_id=$1 AND bot_id=$2 ON CONFLICT(inbox_id,telegram_user_id) DO UPDATE SET reason=$4`, tenantID, botID, req.UserID, strings.TrimSpace(req.Reason))
	if err != nil || tag.RowsAffected() == 0 {
		Error(c, 400, "请先保存双向私聊配置")
		return
	}
	Audit(c, "two_way.block", "telegram_user", strconv.FormatInt(req.UserID, 10), map[string]interface{}{"bot_id": botID})
	c.JSON(200, gin.H{"success": true})
}

func (h *TwoWayHandler) Unblock(c *gin.Context) {
	tenantID, botID, ok := h.authorized(c, PermissionOperate)
	if !ok {
		return
	}
	userID, err := strconv.ParseInt(c.Param("userId"), 10, 64)
	if err != nil || userID <= 0 {
		Error(c, 400, "用户 ID 无效")
		return
	}
	_, err = database.Pool.Exec(c, `DELETE FROM two_way_blocked_users b USING two_way_inboxes i WHERE b.inbox_id=i.id AND i.tenant_id=$1 AND i.bot_id=$2 AND b.telegram_user_id=$3`, tenantID, botID, userID)
	if err != nil {
		Error(c, 500, "解除黑名单失败")
		return
	}
	Audit(c, "two_way.unblock", "telegram_user", strconv.FormatInt(userID, 10), map[string]interface{}{"bot_id": botID})
	c.JSON(200, gin.H{"success": true})
}
