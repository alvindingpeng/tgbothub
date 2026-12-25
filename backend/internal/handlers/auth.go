package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
	"github.com/telegrambothub/backend/internal/planutil"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct{}

func NewAuthHandler() *AuthHandler { return &AuthHandler{} }

// Register 用户注册
func (h *AuthHandler) Register(c *gin.Context) {
	var req models.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效: " + err.Error()})
		return
	}

	if !database.GetBoolSetting(context.Background(), "registration_enabled", false) {
		Error(c, http.StatusForbidden, "注册暂未开放")
		return
	}
	if inviteCode := database.GetSetting(context.Background(), "registration_invite_code", ""); inviteCode != "" && req.InviteCode != inviteCode {
		Error(c, http.StatusForbidden, "邀请码无效")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Name = strings.TrimSpace(req.Name)

	// 检查邮箱是否已存在
	var exists bool
	err := database.Pool.QueryRow(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)`, req.Email).Scan(&exists)
	if err != nil {
		Error(c, http.StatusInternalServerError, "服务器错误")
		return
	}
	if exists {
		Error(c, http.StatusConflict, "该邮箱已注册")
		return
	}

	// 加密密码
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		Error(c, http.StatusInternalServerError, "密码加密失败")
		return
	}

	// 用户、个人工作区和 owner 成员关系必须原子创建，避免注册失败后留下可登录的孤儿账号。
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, http.StatusInternalServerError, "创建用户失败")
		return
	}
	defer tx.Rollback(c.Request.Context())

	// 创建用户（默认 role=user, plan=free）
	var user models.User
	err = tx.QueryRow(c.Request.Context(),
		`INSERT INTO users (email, password_hash, name) VALUES ($1, $2, $3)
		 RETURNING id, email, name, role, plan, plan_expires_at, created_at, updated_at`,
		req.Email, string(hash), req.Name).
		Scan(&user.ID, &user.Email, &user.Name, &user.Role, &user.Plan, &user.PlanExpiresAt, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			Error(c, http.StatusConflict, "该邮箱已注册")
			return
		}
		Error(c, http.StatusInternalServerError, "创建用户失败")
		return
	}
	if _, err = tx.Exec(c.Request.Context(),
		`INSERT INTO tenants (id, name, plan) VALUES ($1, $2, $3)`,
		user.ID, user.Name, user.Plan); err != nil {
		Error(c, http.StatusInternalServerError, "创建个人工作区失败")
		return
	}
	if _, err = tx.Exec(c.Request.Context(),
		`INSERT INTO workspace_members (tenant_id, user_id, role, can_edit, can_publish) VALUES ($1, $1, 'owner',true,true)`,
		user.ID); err != nil {
		Error(c, http.StatusInternalServerError, "创建个人工作区失败")
		return
	}
	if err = tx.Commit(c.Request.Context()); err != nil {
		Error(c, http.StatusInternalServerError, "创建用户失败")
		return
	}

	// 生成 JWT（含 role）
	token, err := middleware.GenerateSessionToken(user.ID, user.Email, user.Role, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		Error(c, http.StatusInternalServerError, "生成 token 失败")
		return
	}

	middleware.SetAuthCookie(c, token)
	c.JSON(http.StatusCreated, models.AuthResponse{Token: token, User: user})
}

// Login 用户登录
func (h *AuthHandler) Login(c *gin.Context) {
	var req models.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	if !allowLoginAttempt(c, req.Email) {
		Error(c, http.StatusTooManyRequests, "登录尝试过于频繁，请稍后再试")
		return
	}

	var user models.User
	var passwordHash string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT id, email, password_hash, name, role, plan, plan_expires_at, created_at, updated_at
		 FROM users WHERE email = $1`,
		req.Email).Scan(&user.ID, &user.Email, &passwordHash, &user.Name, &user.Role, &user.Plan, &user.PlanExpiresAt, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		Error(c, http.StatusUnauthorized, "邮箱或密码错误")
		return
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		Error(c, http.StatusUnauthorized, "邮箱或密码错误")
		return
	}

	// 生成 JWT（含 role）
	token, err := middleware.GenerateSessionToken(user.ID, user.Email, user.Role, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		Error(c, http.StatusInternalServerError, "生成 token 失败")
		return
	}

	middleware.SetAuthCookie(c, token)
	c.JSON(http.StatusOK, models.AuthResponse{Token: token, User: user})
}

func allowLoginAttempt(c *gin.Context, email string) bool {
	if database.Redis == nil {
		return true
	}
	ctx := context.Background()
	ipLimit := database.GetIntSetting(ctx, "login_rate_limit_ip_per_minute", 5)
	emailLimit := database.GetIntSetting(ctx, "login_rate_limit_email_per_15m", 10)
	ipKey := "login:ip:" + c.ClientIP()
	emailKey := "login:email:" + strings.ToLower(strings.TrimSpace(email))

	ipCount, err := database.Redis.Incr(ctx, ipKey).Result()
	if err == nil && ipCount == 1 {
		_ = database.Redis.Expire(ctx, ipKey, time.Minute).Err()
	}
	emailCount, err := database.Redis.Incr(ctx, emailKey).Result()
	if err == nil && emailCount == 1 {
		_ = database.Redis.Expire(ctx, emailKey, 15*time.Minute).Err()
	}
	return ipCount <= int64(ipLimit) && emailCount <= int64(emailLimit)
}

// Logout revokes the server-side session before clearing the browser cookie.
func (h *AuthHandler) Logout(c *gin.Context) {
	if sessionID, err := middleware.RevokeCurrentSession(c); err != nil {
		Error(c, http.StatusInternalServerError, "failed to revoke session")
		return
	} else if sessionID != "" {
		Audit(c, "auth.session.revoke", "session", sessionID, nil)
	}
	middleware.ClearAuthCookie(c)
	OKMessage(c, "已退出")
}

// Me 获取当前用户信息
func (h *AuthHandler) Me(c *gin.Context) {
	userID := middleware.GetUserID(c)

	// 惰性降级：会员已过期则先降为 free 再返回
	_ = planutil.EffectivePlanByUser(context.Background(), database.Pool, userID)

	var user models.User
	err := database.Pool.QueryRow(context.Background(),
		`SELECT id, email, name, role, plan, plan_expires_at, created_at, updated_at
		 FROM users WHERE id = $1`, userID).
		Scan(&user.ID, &user.Email, &user.Name, &user.Role, &user.Plan, &user.PlanExpiresAt, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		Error(c, http.StatusNotFound, "用户不存在")
		return
	}

	c.JSON(http.StatusOK, user)
}

// formatTimeAgo 格式化时间差
func formatTimeAgo(t time.Time) string {
	duration := time.Since(t)
	if duration < time.Minute {
		return "刚刚"
	}
	if duration < time.Hour {
		return time.Duration(int(duration.Minutes())).String() + "前"
	}
	if duration < 24*time.Hour {
		return time.Duration(int(duration.Hours())).String() + "前"
	}
	return time.Duration(int(duration.Hours()/24)).String() + "天前"
}
