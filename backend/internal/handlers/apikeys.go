package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

type APIKeyHandler struct{}

type APIKeyClaims struct {
	ID          string
	TenantID    string
	Permissions []string
	RateLimit   int
}

func NewAPIKeyHandler() *APIKeyHandler {
	return &APIKeyHandler{}
}

// ListPermissions 返回可用权限清单（供前端创建 Key 时勾选）
func (h *APIKeyHandler) ListPermissions(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"permissions": APIPermissionCatalog})
}

// ListKeys 列出所有 API Keys
func (h *APIKeyHandler) ListKeys(c *gin.Context) {
	userID := middleware.GetTenantID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, tenant_id, name, key_prefix, permissions, rate_limit, last_used_at, expires_at, enabled, created_at
		 FROM api_keys WHERE tenant_id = $1
		 ORDER BY created_at DESC`, userID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	type KeyInfo struct {
		ID          string     `json:"id"`
		TenantID    string     `json:"tenant_id"`
		Name        string     `json:"name"`
		KeyPrefix   string     `json:"key_prefix"`
		Permissions []string   `json:"permissions"`
		RateLimit   int        `json:"rate_limit"`
		LastUsedAt  *time.Time `json:"last_used_at"`
		ExpiresAt   *time.Time `json:"expires_at"`
		Enabled     bool       `json:"enabled"`
		CreatedAt   time.Time  `json:"created_at"`
	}

	var keys []KeyInfo
	for rows.Next() {
		var k KeyInfo
		if err := rows.Scan(&k.ID, &k.TenantID, &k.Name, &k.KeyPrefix,
			&k.Permissions, &k.RateLimit, &k.LastUsedAt, &k.ExpiresAt,
			&k.Enabled, &k.CreatedAt); err != nil {
			continue
		}
		keys = append(keys, k)
	}

	if keys == nil {
		keys = []KeyInfo{}
	}
	c.JSON(http.StatusOK, keys)
}

// CreateKey 创建新的 API Key
func (h *APIKeyHandler) CreateKey(c *gin.Context) {
	userID := middleware.GetTenantID(c)

	var req struct {
		Name        string   `json:"name" binding:"required"`
		Permissions []string `json:"permissions"`
		RateLimit   int      `json:"rate_limit"`
		ExpiresDays int      `json:"expires_days"` // 0 = 永不过期
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	if req.RateLimit <= 0 {
		req.RateLimit = 60
	}
	if req.RateLimit > 600 {
		req.RateLimit = 600
	}
	if req.Permissions == nil {
		req.Permissions = []string{"read:bots", "read:skills"}
	}
	if !validAPIPermissions(req.Permissions) {
		Error(c, http.StatusBadRequest, "API Key 权限无效")
		return
	}

	// 生成 API Key: tbh_sk_<random>
	rawKey := make([]byte, 32)
	rand.Read(rawKey)
	keyString := "tbh_sk_" + hex.EncodeToString(rawKey)

	// 存储 SHA-256 hash
	hash := sha256.Sum256([]byte(keyString))
	keyHash := hex.EncodeToString(hash[:])
	keyPrefix := keyString[:16] // tbh_sk_ + 前8位 hex

	var expiresAt *time.Time
	if req.ExpiresDays > 0 {
		t := time.Now().Add(time.Duration(req.ExpiresDays) * 24 * time.Hour)
		expiresAt = &t
	}

	_, err := database.Pool.Exec(context.Background(),
		`INSERT INTO api_keys (tenant_id, name, key_hash, key_prefix, permissions, rate_limit, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		userID, req.Name, keyHash, keyPrefix, req.Permissions, req.RateLimit, expiresAt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败: " + err.Error()})
		return
	}

	// ⚠️ 仅此一次返回完整 key
	c.JSON(http.StatusCreated, gin.H{
		"api_key":     keyString,
		"key_prefix":  keyPrefix,
		"name":        req.Name,
		"permissions": req.Permissions,
		"rate_limit":  req.RateLimit,
		"expires_at":  expiresAt,
		"warning":     "请立即保存此密钥，之后将无法再次查看完整密钥。",
	})
}

// DeleteKey 删除 API Key
func (h *APIKeyHandler) DeleteKey(c *gin.Context) {
	userID := middleware.GetTenantID(c)
	keyID := c.Param("id")

	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM api_keys WHERE id = $1`, keyID).Scan(&ownerID)
	if err != nil || ownerID != userID {
		Error(c, http.StatusForbidden, "无权操作")
		return
	}

	_, err = database.Pool.Exec(context.Background(),
		`DELETE FROM api_keys WHERE id = $1`, keyID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "删除失败")
		return
	}

	OKMessage(c, "已删除")
}

// ToggleKey 开关 API Key
func (h *APIKeyHandler) ToggleKey(c *gin.Context) {
	userID := middleware.GetTenantID(c)
	keyID := c.Param("id")

	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM api_keys WHERE id = $1`, keyID).Scan(&ownerID)
	if err != nil || ownerID != userID {
		Error(c, http.StatusForbidden, "无权操作")
		return
	}

	_, err = database.Pool.Exec(context.Background(),
		`UPDATE api_keys SET enabled = $2 WHERE id = $1`, keyID, req.Enabled)
	if err != nil {
		Error(c, http.StatusInternalServerError, "操作失败")
		return
	}

	OKMessage(c, "ok")
}

// ValidateKey 验证 API Key（内部使用）
func ValidateKey(ctx context.Context, keyString string) (*APIKeyClaims, error) {
	hash := sha256.Sum256([]byte(keyString))
	keyHash := hex.EncodeToString(hash[:])

	var keyID string
	var tenantID string
	var permissions []string
	var rateLimit int
	var enabled bool
	var expiresAt *time.Time

	err := database.Pool.QueryRow(ctx,
		`SELECT id, tenant_id, permissions, rate_limit, enabled, expires_at
		 FROM api_keys WHERE key_hash = $1`, keyHash,
	).Scan(&keyID, &tenantID, &permissions, &rateLimit, &enabled, &expiresAt)

	if err != nil {
		return nil, fmt.Errorf("invalid api key")
	}

	if !enabled {
		return nil, fmt.Errorf("api key disabled")
	}

	if expiresAt != nil && time.Now().After(*expiresAt) {
		return nil, fmt.Errorf("api key expired")
	}

	// 更新最后使用时间
	database.Pool.Exec(ctx,
		`UPDATE api_keys SET last_used_at = NOW() WHERE key_hash = $1`, keyHash)

	return &APIKeyClaims{
		ID:          keyID,
		TenantID:    tenantID,
		Permissions: permissions,
		RateLimit:   rateLimit,
	}, nil
}

func APIKeyAuthMiddleware(requiredPermission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		keyString := c.GetHeader("X-API-Key")
		if keyString == "" {
			authHeader := c.GetHeader("Authorization")
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				keyString = parts[1]
			}
		}
		if keyString == "" {
			Error(c, http.StatusUnauthorized, "未提供 API Key")
			c.Abort()
			return
		}

		claims, err := ValidateKey(c.Request.Context(), keyString)
		if err != nil {
			Error(c, http.StatusUnauthorized, err.Error())
			c.Abort()
			return
		}
		if !claims.hasPermission(requiredPermission) {
			Error(c, http.StatusForbidden, "API Key 权限不足")
			c.Abort()
			return
		}
		if !claims.allowRequest(c.Request.Context()) {
			Error(c, http.StatusTooManyRequests, "API Key 请求过于频繁")
			c.Abort()
			return
		}
		claims.recordUsage(c.Request.Context(), "api_calls", 1)

		c.Set("api_key_id", claims.ID)
		c.Set("api_permissions", claims.Permissions)
		c.Set("tenant_id", claims.TenantID)
		role := "viewer"
		if requiredPermission == "write:rules" || requiredPermission == "write:messages" || requiredPermission == "write:subscriptions" {
			role = "operator"
		}
		c.Set("workspace_role", role)
		c.Next()
	}
}

func (claims *APIKeyClaims) hasPermission(required string) bool {
	if required == "" {
		return true
	}
	for _, permission := range claims.Permissions {
		if permission == "*" || permission == required {
			return true
		}
	}
	return false
}

func (claims *APIKeyClaims) allowRequest(ctx context.Context) bool {
	if claims.RateLimit <= 0 || database.Redis == nil {
		return true
	}

	window := time.Now().UTC().Format("200601021504")
	key := fmt.Sprintf("api_key_rate:%s:%s", claims.ID, window)
	count, err := database.Redis.Incr(ctx, key).Result()
	if err != nil {
		return false
	}
	if count == 1 {
		database.Redis.Expire(ctx, key, 2*time.Minute)
	}
	return count <= int64(claims.RateLimit)
}

func (claims *APIKeyClaims) recordUsage(ctx context.Context, metric string, value int64) {
	_, _ = database.Pool.Exec(ctx,
		`INSERT INTO usage_records (tenant_id, metric, value, period)
		 VALUES ($1, $2, $3, CURRENT_DATE)
		 ON CONFLICT (tenant_id, metric, period)
		 DO UPDATE SET value = usage_records.value + EXCLUDED.value`,
		claims.TenantID, metric, value)
}

// APIPermissionCatalog R7 开放 API 权限清单（前端下拉/勾选与校验共用）。
var APIPermissionCatalog = []string{
	"read:bots",
	"read:groups",
	"read:skills",
	"read:rules",
	"write:rules",
	"write:messages",
	"read:subscriptions",
	"write:subscriptions",
}

func validAPIPermissions(permissions []string) bool {
	allowed := map[string]bool{"*": true}
	for _, p := range APIPermissionCatalog {
		allowed[p] = true
	}
	for _, permission := range permissions {
		if !allowed[permission] {
			return false
		}
	}
	return true
}
