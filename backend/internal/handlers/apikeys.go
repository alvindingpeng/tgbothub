package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

type APIKeyHandler struct{}

func NewAPIKeyHandler() *APIKeyHandler {
	return &APIKeyHandler{}
}

// ListKeys 列出所有 API Keys
func (h *APIKeyHandler) ListKeys(c *gin.Context) {
	userID := middleware.GetUserID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, tenant_id, name, key_prefix, permissions, rate_limit, last_used_at, expires_at, enabled, created_at
		 FROM api_keys WHERE tenant_id = $1
		 ORDER BY created_at DESC`, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}
	defer rows.Close()

	type KeyInfo struct {
		ID         string     `json:"id"`
		TenantID   string     `json:"tenant_id"`
		Name       string     `json:"name"`
		KeyPrefix  string     `json:"key_prefix"`
		Permissions []string  `json:"permissions"`
		RateLimit  int        `json:"rate_limit"`
		LastUsedAt *time.Time `json:"last_used_at"`
		ExpiresAt  *time.Time `json:"expires_at"`
		Enabled    bool       `json:"enabled"`
		CreatedAt  time.Time  `json:"created_at"`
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
	userID := middleware.GetUserID(c)

	var req struct {
		Name        string   `json:"name" binding:"required"`
		Permissions []string `json:"permissions"`
		RateLimit   int      `json:"rate_limit"`
		ExpiresDays int      `json:"expires_days"` // 0 = 永不过期
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	if req.RateLimit <= 0 {
		req.RateLimit = 60
	}
	if req.Permissions == nil {
		req.Permissions = []string{"read:bots", "read:skills"}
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
	userID := middleware.GetUserID(c)
	keyID := c.Param("id")

	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM api_keys WHERE id = $1`, keyID).Scan(&ownerID)
	if err != nil || ownerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	_, err = database.Pool.Exec(context.Background(),
		`DELETE FROM api_keys WHERE id = $1`, keyID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

// ToggleKey 开关 API Key
func (h *APIKeyHandler) ToggleKey(c *gin.Context) {
	userID := middleware.GetUserID(c)
	keyID := c.Param("id")

	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM api_keys WHERE id = $1`, keyID).Scan(&ownerID)
	if err != nil || ownerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	_, err = database.Pool.Exec(context.Background(),
		`UPDATE api_keys SET enabled = $2 WHERE id = $1`, keyID, req.Enabled)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}

// ValidateKey 验证 API Key（内部使用）
func ValidateKey(ctx context.Context, keyString string) (string, []string, error) {
	hash := sha256.Sum256([]byte(keyString))
	keyHash := hex.EncodeToString(hash[:])

	var tenantID string
	var permissions []string
	var enabled bool
	var expiresAt *time.Time

	err := database.Pool.QueryRow(ctx,
		`SELECT tenant_id, permissions, enabled, expires_at
		 FROM api_keys WHERE key_hash = $1`, keyHash,
	).Scan(&tenantID, &permissions, &enabled, &expiresAt)

	if err != nil {
		return "", nil, fmt.Errorf("invalid api key")
	}

	if !enabled {
		return "", nil, fmt.Errorf("api key disabled")
	}

	if expiresAt != nil && time.Now().After(*expiresAt) {
		return "", nil, fmt.Errorf("api key expired")
	}

	// 更新最后使用时间
	database.Pool.Exec(ctx,
		`UPDATE api_keys SET last_used_at = NOW() WHERE key_hash = $1`, keyHash)

	return tenantID, permissions, nil
}
