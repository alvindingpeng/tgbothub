package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
)

type AdminHandler struct{}

func NewAdminHandler() *AdminHandler { return &AdminHandler{} }

// GetUsers 获取所有用户列表
func (h *AdminHandler) GetUsers(c *gin.Context) {
	search := c.Query("search")

	query := `SELECT u.id, u.email, u.name, u.role, u.plan, u.plan_expires_at, u.created_at,
	          COUNT(b.id) as bot_count
	          FROM users u LEFT JOIN bots b ON b.user_id = u.id`
	args := []interface{}{}
	if search != "" {
		query += ` WHERE u.email ILIKE $1 OR u.name ILIKE $1`
		args = append(args, "%"+search+"%")
	}
	query += ` GROUP BY u.id ORDER BY u.created_at DESC`

	rows, err := database.Pool.Query(context.Background(), query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}
	defer rows.Close()

	var users []models.AdminUserItem
	for rows.Next() {
		var u models.AdminUserItem
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Plan, &u.PlanExpiresAt, &u.CreatedAt, &u.BotCount); err != nil {
			continue
		}
		users = append(users, u)
	}
	if users == nil {
		users = []models.AdminUserItem{}
	}
	c.JSON(http.StatusOK, users)
}

// UpdateUserRole 修改用户角色
func (h *AdminHandler) UpdateUserRole(c *gin.Context) {
	userID := c.Param("id")
	currentUserID := middleware.GetUserID(c)

	if userID == currentUserID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不能修改自己的角色"})
		return
	}

	var req struct {
		Role string `json:"role" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}
	if req.Role != "admin" && req.Role != "user" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "角色无效"})
		return
	}

	_, err := database.Pool.Exec(context.Background(),
		`UPDATE users SET role=$2, updated_at=NOW() WHERE id=$1`, userID, req.Role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "角色已更新"})
}

// UpdateUserPlan 修改用户会员等级
func (h *AdminHandler) UpdateUserPlan(c *gin.Context) {
	userID := c.Param("id")

	var req struct {
		Plan      string  `json:"plan" binding:"required"`
		ExpiresAt *string `json:"expires_at"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}
	if req.Plan != "trial" && req.Plan != "silver" && req.Plan != "gold" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "等级无效"})
		return
	}

	var expiresStr interface{}
	if req.ExpiresAt != nil && *req.ExpiresAt != "" {
		expiresStr = *req.ExpiresAt
	}

	_, err := database.Pool.Exec(context.Background(),
		`UPDATE users SET plan=$2, plan_expires_at=$3, updated_at=NOW() WHERE id=$1`,
		userID, req.Plan, expiresStr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "等级已更新"})
}

// GetAllBots 获取所有用户的 Bot 列表
func (h *AdminHandler) GetAllBots(c *gin.Context) {
	rows, err := database.Pool.Query(context.Background(),
		`SELECT b.id, b.username, b.first_name, b.status, b.created_at, u.email, u.name
		 FROM bots b JOIN users u ON b.user_id = u.id
		 ORDER BY b.created_at DESC`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}
	defer rows.Close()

	type AdminBotItem struct {
		ID        string `json:"id"`
		Username  string `json:"username"`
		FirstName string `json:"first_name"`
		Status    string `json:"status"`
		CreatedAt string `json:"created_at"`
		OwnerEmail string `json:"owner_email"`
		OwnerName  string `json:"owner_name"`
	}
	var bots []AdminBotItem
	for rows.Next() {
		var b AdminBotItem
		if err := rows.Scan(&b.ID, &b.Username, &b.FirstName, &b.Status, &b.CreatedAt, &b.OwnerEmail, &b.OwnerName); err != nil {
			continue
		}
		bots = append(bots, b)
	}
	if bots == nil {
		bots = []AdminBotItem{}
	}
	c.JSON(http.StatusOK, bots)
}

// GetStats 系统统计报表
func (h *AdminHandler) GetStats(c *gin.Context) {
	var stats models.AdminStats

	// 用户统计
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*), COUNT(*) FILTER (WHERE role='admin') FROM users`).Scan(&stats.TotalUsers, &stats.AdminUsers)

	// 会员分布
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FILTER (WHERE plan='trial'), COUNT(*) FILTER (WHERE plan='silver'), COUNT(*) FILTER (WHERE plan='gold') FROM users`).Scan(&stats.TrialUsers, &stats.SilverUsers, &stats.GoldUsers)

	// Bot 统计
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*), COUNT(*) FILTER (WHERE status='active') FROM bots`).Scan(&stats.TotalBots, &stats.ActiveBots)

	// 群组统计
	database.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM chats`).Scan(&stats.TotalChats)

	// 消息统计
	database.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM message_logs`).Scan(&stats.TotalMessages)

	// 24h 活跃用户（有消息日志的用户）
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(DISTINCT b.user_id) FROM bots b JOIN message_logs ml ON ml.bot_id = b.id WHERE ml.created_at > NOW() - INTERVAL '24 hours'`).Scan(&stats.ActiveUsers)

	c.JSON(http.StatusOK, stats)
}

// GetSettings 获取系统设置
func (h *AdminHandler) GetSettings(c *gin.Context) {
	rows, err := database.Pool.Query(context.Background(),
		`SELECT key, value FROM system_settings ORDER BY key`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}
	defer rows.Close()

	settings := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			continue
		}
		settings[key] = value
	}
	c.JSON(http.StatusOK, settings)
}

// UpdateSettings 更新系统设置
func (h *AdminHandler) UpdateSettings(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		Settings []models.SystemSetting `json:"settings"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	for _, s := range req.Settings {
		database.Pool.Exec(context.Background(),
			`INSERT INTO system_settings (key, value, updated_by, updated_at)
			 VALUES ($1, $2, $3, NOW())
			 ON CONFLICT (key) DO UPDATE SET value=$2, updated_by=$3, updated_at=NOW()`,
			s.Key, s.Value, userID)
	}
	c.JSON(http.StatusOK, gin.H{"message": "设置已更新"})
}

// DeleteUser 删除用户
func (h *AdminHandler) DeleteUser(c *gin.Context) {
	userID := c.Param("id")
	currentUserID := middleware.GetUserID(c)

	if userID == currentUserID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不能删除自己"})
		return
	}

	_, err := database.Pool.Exec(context.Background(),
		`DELETE FROM users WHERE id = $1`, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "用户已删除"})
}
