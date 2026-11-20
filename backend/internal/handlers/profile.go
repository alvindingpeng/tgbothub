package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
	"github.com/telegrambothub/backend/internal/planutil"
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
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	// 验证旧密码
	var passwordHash string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&passwordHash)
	if err != nil {
		Error(c, http.StatusNotFound, "用户不存在")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.OldPassword)); err != nil {
		Error(c, http.StatusUnauthorized, "旧密码错误")
		return
	}

	// 加密新密码
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		Error(c, http.StatusInternalServerError, "密码加密失败")
		return
	}

	tx, err := database.Pool.Begin(context.Background())
	if err != nil {
		Error(c, http.StatusInternalServerError, "更新失败")
		return
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(context.Background(),
		`UPDATE users SET password_hash=$2, token_version=COALESCE(token_version,0)+1, updated_at=NOW() WHERE id=$1`,
		userID, string(newHash)); err != nil {
		Error(c, http.StatusInternalServerError, "更新失败")
		return
	}
	if _, err = tx.Exec(context.Background(),
		`UPDATE auth_sessions SET revoked_at=NOW() WHERE user_id=$1 AND revoked_at IS NULL`, userID); err != nil {
		Error(c, http.StatusInternalServerError, "撤销会话失败")
		return
	}
	if err = tx.Commit(context.Background()); err != nil {
		Error(c, http.StatusInternalServerError, "更新失败")
		return
	}
	middleware.ClearAuthCookie(c)
	OKMessage(c, "密码已修改")
}

// UpdateProfile 更新个人资料
func (h *ProfileHandler) UpdateProfile(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		Name  *string `json:"name"`
		Email *string `json:"email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	// 如果要改邮箱，检查唯一性
	if req.Email != nil {
		var exists bool
		database.Pool.QueryRow(context.Background(),
			`SELECT EXISTS(SELECT 1 FROM users WHERE email=$1 AND id != $2)`, *req.Email, userID).Scan(&exists)
		if exists {
			Error(c, http.StatusConflict, "该邮箱已被使用")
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
	tenantID := middleware.GetTenantID(c)

	// 有效等级（含到期惰性降级）+ 到期时间
	plan := planutil.EffectivePlanByTenant(context.Background(), database.Pool, tenantID)
	var planExpiresAt *time.Time
	database.Pool.QueryRow(context.Background(),
		`SELECT plan_expires_at FROM users WHERE id=$1`, userID).Scan(&planExpiresAt)

	// 获取 plan 限制，统一读取会员方案配置表
	maxBots := planFeature(plan, "max_bots", "-1")
	maxChats := planFeature(plan, "max_chats", "-1")
	priceMonthly := planFeature(plan, "price_monthly", "0")
	priceYearly := planFeature(plan, "price_yearly", "0")
	maxScheduled := planFeature(plan, "max_scheduled_messages", "0")
	maxDailySends := planFeature(plan, "max_daily_scheduled_sends", "0")
	aiAssistant := planFeature(plan, "ai_assistant", "none")

	// 当前用量
	var currentBots, currentChats, totalMessages, todayAPICalls, monthAPICalls int
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM bots WHERE tenant_id=$1`, tenantID).Scan(&currentBots)
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM chats ch JOIN bots b ON ch.bot_id=b.id WHERE b.tenant_id=$1`, tenantID).Scan(&currentChats)
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM message_logs ml JOIN bots b ON ml.bot_id=b.id WHERE b.tenant_id=$1`, tenantID).Scan(&totalMessages)
	database.Pool.QueryRow(context.Background(),
		`SELECT COALESCE(SUM(value), 0) FROM usage_records
		 WHERE tenant_id=$1 AND metric='api_calls' AND period=CURRENT_DATE`, tenantID).Scan(&todayAPICalls)
	database.Pool.QueryRow(context.Background(),
		`SELECT COALESCE(SUM(value), 0) FROM usage_records
		 WHERE tenant_id=$1 AND metric='api_calls'
		   AND period >= date_trunc('month', CURRENT_DATE)::date`, tenantID).Scan(&monthAPICalls)

	// 定时消息用量：当前生效实例数 + 今日各 bot 已发送次数（Redis）
	var currentScheduled int
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM command_instances ci
		 JOIN bots b ON b.id = ci.bot_id
		 WHERE b.tenant_id=$1 AND ci.skill_id='scheduled-messages' AND ci.enabled=true`,
		tenantID).Scan(&currentScheduled)

	todayScheduledSends := 0
	if database.Redis != nil {
		rows, err := database.Pool.Query(context.Background(),
			`SELECT id FROM bots WHERE tenant_id=$1`, tenantID)
		if err == nil {
			defer rows.Close()
			today := time.Now().Format("2006-01-02")
			for rows.Next() {
				var botID string
				if rows.Scan(&botID) != nil {
					continue
				}
				if v, err := database.Redis.Get(context.Background(),
					"sched:daily:"+botID+":"+today).Int(); err == nil {
					todayScheduledSends += v
				}
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"plan":                      plan,
		"plan_expires_at":           planExpiresAt,
		"max_bots":                  maxBots,
		"max_chats":                 maxChats,
		"price_monthly":             priceMonthly,
		"price_yearly":              priceYearly,
		"ai_assistant":              aiAssistant,
		"max_scheduled_messages":    maxScheduled,
		"max_daily_scheduled_sends": maxDailySends,
		"current_scheduled":         currentScheduled,
		"today_scheduled_sends":     todayScheduledSends,
		"current_bots":              currentBots,
		"current_chats":             currentChats,
		"total_messages":            totalMessages,
		"today_api_calls":           todayAPICalls,
		"month_api_calls":           monthAPICalls,
	})
}

func planFeature(plan, key, fallback string) string {
	var value string
	if err := database.Pool.QueryRow(context.Background(),
		`SELECT feature_value FROM plan_features WHERE plan=$1 AND feature_key=$2`,
		plan, key).Scan(&value); err != nil || value == "" {
		return fallback
	}
	return value
}
