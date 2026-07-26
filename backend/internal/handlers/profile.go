package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
	"golang.org/x/crypto/bcrypt"
)

type ProfileHandler struct{}

func NewProfileHandler() *ProfileHandler { return &ProfileHandler{} }

// ChangePassword 修改密码
func (h *ProfileHandler) ChangePassword(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		OldPassword string `json:"old_password" binding:"required"`
		NewPassword string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	// 验证旧密码
	var passwordHash string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&passwordHash)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.OldPassword)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "旧密码错误"})
		return
	}

	// 加密新密码
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码加密失败"})
		return
	}

	_, err = database.Pool.Exec(context.Background(),
		`UPDATE users SET password_hash=$2, updated_at=NOW() WHERE id=$1`,
		userID, string(newHash))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "密码已修改"})
}

// UpdateProfile 更新个人资料
func (h *ProfileHandler) UpdateProfile(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		Name  *string `json:"name"`
		Email *string `json:"email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	// 如果要改邮箱，检查唯一性
	if req.Email != nil {
		var exists bool
		database.Pool.QueryRow(context.Background(),
			`SELECT EXISTS(SELECT 1 FROM users WHERE email=$1 AND id != $2)`, *req.Email, userID).Scan(&exists)
		if exists {
			c.JSON(http.StatusConflict, gin.H{"error": "该邮箱已被使用"})
			return
		}
	}

	// 更新
	if req.Name != nil && req.Email != nil {
		database.Pool.Exec(context.Background(),
			`UPDATE users SET name=$2, email=$3, updated_at=NOW() WHERE id=$1`,
			userID, *req.Name, *req.Email)
	} else if req.Name != nil {
		database.Pool.Exec(context.Background(),
			`UPDATE users SET name=$2, updated_at=NOW() WHERE id=$1`, userID, *req.Name)
	} else if req.Email != nil {
		database.Pool.Exec(context.Background(),
			`UPDATE users SET email=$2, updated_at=NOW() WHERE id=$1`, userID, *req.Email)
	}

	// 返回更新后的用户
	var user models.User
	database.Pool.QueryRow(context.Background(),
		`SELECT id, email, name, role, plan, plan_expires_at, created_at, updated_at FROM users WHERE id=$1`, userID).
		Scan(&user.ID, &user.Email, &user.Name, &user.Role, &user.Plan, &user.PlanExpiresAt, &user.CreatedAt, &user.UpdatedAt)

	c.JSON(http.StatusOK, user)
}

// GetUsage 获取个人用量
func (h *ProfileHandler) GetUsage(c *gin.Context) {
	userID := middleware.GetUserID(c)

	// 获取用户当前 plan
	var plan string
	database.Pool.QueryRow(context.Background(), `SELECT plan FROM users WHERE id=$1`, userID).Scan(&plan)

	// 获取 plan 限制
	maxBots := "-1"
	maxChats := "-1"
	database.Pool.QueryRow(context.Background(),
		`SELECT value FROM system_settings WHERE key=$1`, "plan_"+plan+"_max_bots").Scan(&maxBots)
	database.Pool.QueryRow(context.Background(),
		`SELECT value FROM system_settings WHERE key=$1`, "plan_"+plan+"_max_chats").Scan(&maxChats)

	// 当前用量
	var currentBots, currentChats, totalMessages int
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM bots WHERE user_id=$1`, userID).Scan(&currentBots)
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM chats ch JOIN bots b ON ch.bot_id=b.id WHERE b.user_id=$1`, userID).Scan(&currentChats)
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM message_logs ml JOIN bots b ON ml.bot_id=b.id WHERE b.user_id=$1`, userID).Scan(&totalMessages)

	c.JSON(http.StatusOK, gin.H{
		"plan":            plan,
		"max_bots":        maxBots,
		"max_chats":       maxChats,
		"current_bots":    currentBots,
		"current_chats":   currentChats,
		"total_messages":  totalMessages,
	})
}
