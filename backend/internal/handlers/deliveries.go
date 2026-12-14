package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

func deliveryScope(c *gin.Context) (string, int64, bool) {
	bot := c.Param("id")
	chat, err := strconv.ParseInt(c.Param("chatId"), 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return "", 0, false
	}
	return bot, chat, AuthorizeChat(c, middleware.GetUserID(c), bot, chat) && AuthorizeWorkspace(c, PermissionOperate)
}

func (h *InstanceHandler) Deliveries(c *gin.Context) {
	bot, chat, ok := deliveryScope(c)
	if !ok {
		return
	}
	var result []byte
	err := database.Pool.QueryRow(c, `SELECT COALESCE(json_agg(d),'[]') FROM (
		SELECT id,skill_id,source_id,due_at,attempts,next_attempt,
		CASE WHEN state='sending' AND updated_at<now()-interval '10 minutes' THEN 'unknown' ELSE state END AS state
		FROM skill_deliveries WHERE bot_id=$1 AND chat_id=$2 AND state<>'sent'
		ORDER BY updated_at DESC LIMIT 100) d`, bot, chat).Scan(&result)
	if err != nil {
		Error(c, 500, "查询投递记录失败")
		return
	}
	c.Data(200, "application/json", result)
}

func (h *InstanceHandler) RetryDelivery(c *gin.Context) {
	bot, chat, ok := deliveryScope(c)
	if !ok {
		return
	}
	id := c.Param("deliveryId")
	tag, err := database.Pool.Exec(c, `UPDATE skill_deliveries SET state='retry',attempts=0,
		next_attempt=now(),updated_at=now(),generation=generation+1
		WHERE bot_id=$1 AND chat_id=$2 AND id::text=$3 AND (state='failed' OR
		($4 AND (state='unknown' OR (state='sending' AND updated_at<now()-interval '10 minutes'))))`,
		bot, chat, id, c.Query("confirm_not_received") == "true")
	if err != nil {
		Error(c, 500, "请求补发失败")
		return
	}
	if tag.RowsAffected() != 1 {
		Error(c, 409, "记录不可补发，状态未知时请先确认未收到")
		return
	}
	Audit(c, "skill.delivery.retry", "skill_delivery", id, gin.H{"bot_id": bot, "chat_id": chat})
	OKMessage(c, "已重新排队")
}
