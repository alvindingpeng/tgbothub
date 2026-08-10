package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
)

type DashboardHandler struct {
	engine *botengine.Engine
}

func NewDashboardHandler(engine *botengine.Engine) *DashboardHandler {
	return &DashboardHandler{engine: engine}
}

// Stats 获取 Dashboard 统计数据
func (h *DashboardHandler) Stats(c *gin.Context) {
	userID := middleware.GetTenantID(c)

	var stats models.DashboardStats

	// 活跃 bot 数
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM bots WHERE tenant_id = $1 AND status = 'active'`, userID).Scan(&stats.ActiveBots)

	// 总群组数
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(DISTINCT ch.id) FROM chats ch
		 JOIN bots b ON b.id = ch.bot_id WHERE b.tenant_id = $1`, userID).Scan(&stats.TotalChats)

	// 今日消息量
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM message_logs ml
		 JOIN bots b ON b.id = ml.bot_id WHERE b.tenant_id = $1
		 AND ml.created_at > NOW() - INTERVAL '24 hours'`, userID).Scan(&stats.TodayMessages)

	// 今日拦截数
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM message_logs ml
		 JOIN bots b ON b.id = ml.bot_id WHERE b.tenant_id = $1
		 AND ml.created_at > NOW() - INTERVAL '24 hours'
		 AND ml.action IN ('deleted', 'banned', 'muted')`, userID).Scan(&stats.TodayBlocked)

	c.JSON(http.StatusOK, stats)
}

// RecentActivity 获取最近活动
func (h *DashboardHandler) RecentActivity(c *gin.Context) {
	userID := middleware.GetTenantID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT ml.id, ml.action, ml.skill, ml.username, ch.title, ml.text, ml.created_at
		 FROM message_logs ml
		 JOIN bots b ON b.id = ml.bot_id
		 LEFT JOIN chats ch ON ch.id = ml.chat_id AND ch.bot_id = ml.bot_id
		 WHERE b.tenant_id = $1 AND ml.action != 'passed'
		 ORDER BY ml.created_at DESC
		 LIMIT 20`, userID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	var activities []models.RecentActivity
	for rows.Next() {
		var a models.RecentActivity
		var createdAt time.Time
		if err := rows.Scan(&a.ID, &a.Action, &a.Skill, &a.Username, &a.ChatTitle, &a.Text, &createdAt); err != nil {
			continue
		}
		a.TimeAgo = formatTimeAgo(createdAt)
		activities = append(activities, a)
	}

	if activities == nil {
		activities = []models.RecentActivity{}
	}
	c.JSON(http.StatusOK, activities)
}

// MessageTrend 获取消息趋势（14 天）
func (h *DashboardHandler) MessageTrend(c *gin.Context) {
	userID := middleware.GetTenantID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT DATE(ml.created_at) as date,
		        COUNT(*) FILTER (WHERE ml.action = 'passed' OR ml.action = 'replied') as normal,
		        COUNT(*) FILTER (WHERE ml.action IN ('deleted', 'banned', 'muted')) as blocked
		 FROM message_logs ml
		 JOIN bots b ON b.id = ml.bot_id
		 WHERE b.tenant_id = $1
		 AND ml.created_at > NOW() - INTERVAL '14 days'
		 GROUP BY DATE(ml.created_at)
		 ORDER BY date`, userID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	type DayData struct {
		Date    string `json:"date"`
		Normal  int    `json:"normal"`
		Blocked int    `json:"blocked"`
	}

	var trend []DayData
	for rows.Next() {
		var d DayData
		var date time.Time
		if err := rows.Scan(&date, &d.Normal, &d.Blocked); err != nil {
			continue
		}
		d.Date = date.Format("01/02")
		trend = append(trend, d)
	}

	if trend == nil {
		trend = []DayData{}
	}
	c.JSON(http.StatusOK, trend)
}

// BotStatus 获取 bot 状态列表（用于侧边栏）
func (h *DashboardHandler) BotStatus(c *gin.Context) {
	userID := middleware.GetTenantID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT b.id, b.username, b.first_name, b.status,
		        COUNT(DISTINCT ch.id) as chat_count,
		        COUNT(ml.id) FILTER (WHERE ml.created_at > NOW() - INTERVAL '24 hours') as msg_count
		 FROM bots b
		 LEFT JOIN chats ch ON ch.bot_id = b.id
		 LEFT JOIN message_logs ml ON ml.bot_id = b.id
		 WHERE b.tenant_id = $1
		 GROUP BY b.id
		 ORDER BY b.created_at DESC`, userID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	type BotStatus struct {
		ID        string `json:"id"`
		Username  string `json:"username"`
		FirstName string `json:"first_name"`
		Status    string `json:"status"`
		ChatCount int    `json:"chat_count"`
		MsgCount  int    `json:"msg_count"`
		Online    bool   `json:"online"`
	}

	var bots []BotStatus
	for rows.Next() {
		var b BotStatus
		if err := rows.Scan(&b.ID, &b.Username, &b.FirstName, &b.Status, &b.ChatCount, &b.MsgCount); err != nil {
			continue
		}
		b.Online = h.engine.IsOnline(b.ID)
		bots = append(bots, b)
	}

	if bots == nil {
		bots = []BotStatus{}
	}
	c.JSON(http.StatusOK, bots)
}
