package middleware

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/telegrambothub/backend/internal/database"
)

var jwtSecret []byte

const AuthCookieName = "auth_token"

// InitJWT 初始化 JWT 密钥
func InitJWT(secret string) {
	jwtSecret = []byte(secret)
}

// GenerateToken 生成 JWT（含 role）
func GenerateToken(userID, email, role string) (string, error) {
	return GenerateSessionToken(userID, email, role, "", "")
}

// GenerateSessionToken binds the JWT to a revocable server-side session.
func GenerateSessionToken(userID, email, role, clientIP, userAgent string) (string, error) {
	sessionID, jti, tokenVersion, err := issueSession(userID, clientIP, userAgent)
	if err != nil {
		return "", err
	}
	claims := jwt.MapClaims{
		"user_id": userID,
		"email":   email,
		"role":    role,
		"sid":     sessionID,
		"jti":     jti,
		"tv":      tokenVersion,
		"exp":     time.Now().Add(72 * time.Hour).Unix(),
		"iat":     time.Now().Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret)
}

func issueSession(userID, clientIP, userAgent string) (string, string, int64, error) {
	jtiBytes := make([]byte, 24)
	if _, err := rand.Read(jtiBytes); err != nil {
		return "", "", 0, err
	}
	jti := base64.RawURLEncoding.EncodeToString(jtiBytes)
	var sessionID string
	var tokenVersion int64
	err := database.Pool.QueryRow(context.Background(), `WITH u AS (
		SELECT id, token_version FROM users WHERE id=$1
	), s AS (
		INSERT INTO auth_sessions(user_id,token_hash,user_agent,client_ip,expires_at)
		SELECT id,$2,$3,$4,NOW()+INTERVAL '72 hours' FROM u RETURNING id
	) SELECT s.id,u.token_version FROM s JOIN u ON TRUE`, userID, tokenHash(jti), truncateHeader(userAgent, 300), truncateHeader(clientIP, 64)).Scan(&sessionID, &tokenVersion)
	return sessionID, jti, tokenVersion, err
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func truncateHeader(v string, max int) string {
	if len(v) > max {
		return v[:max]
	}
	return v
}

func validateSession(claims jwt.MapClaims) bool {
	sessionID, sidOK := claims["sid"].(string)
	jti, jtiOK := claims["jti"].(string)
	userID, userOK := claims["user_id"].(string)
	rawVersion, versionOK := claims["tv"].(float64)
	if !sidOK || !jtiOK || !userOK || !versionOK || sessionID == "" || jti == "" {
		return false
	}
	var valid bool
	err := database.Pool.QueryRow(context.Background(), `SELECT EXISTS(
		SELECT 1 FROM auth_sessions s JOIN users u ON u.id=s.user_id
		WHERE s.id=$1 AND s.user_id=$2 AND s.token_hash=$3
		AND s.revoked_at IS NULL AND s.expires_at>NOW()
		AND s.created_at <= NOW()
		AND u.token_version=$4
	)`, sessionID, userID, tokenHash(jti), int64(rawVersion)).Scan(&valid)
	return err == nil && valid
}

// RevokeCurrentSession invalidates the session backing a presented JWT and
// returns the session id so the caller can audit it.
func RevokeCurrentSession(c *gin.Context) (string, error) {
	tokenString := requestToken(c)
	if tokenString == "" {
		return "", nil
	}
	claims, err := ParseToken(tokenString)
	if err != nil {
		return "", err
	}
	sessionID, _ := claims["sid"].(string)
	if sessionID == "" {
		return "", nil
	}
	tag, err := database.Pool.Exec(c.Request.Context(), `UPDATE auth_sessions SET revoked_at=NOW()
		WHERE id=$1 AND user_id=$2 AND revoked_at IS NULL`, sessionID, GetUserID(c))
	if err != nil {
		return sessionID, err
	}
	if tag.RowsAffected() != 1 {
		return sessionID, nil
	}
	return sessionID, nil
}

func requestToken(c *gin.Context) string {
	if cookie, err := c.Cookie(AuthCookieName); err == nil && cookie != "" {
		return cookie
	}
	parts := strings.SplitN(c.GetHeader("Authorization"), " ", 2)
	if len(parts) == 2 && parts[0] == "Bearer" {
		return parts[1]
	}
	return ""
}

func SetAuthCookie(c *gin.Context, token string) {
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     AuthCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int((72 * time.Hour).Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func ClearAuthCookie(c *gin.Context) {
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     AuthCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ParseToken 解析 JWT
func ParseToken(tokenString string) (jwt.MapClaims, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrTokenSignatureInvalid
		}
		return jwtSecret, nil
	})
	if err != nil {
		return nil, err
	}
	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		return claims, nil
	}
	return nil, jwt.ErrTokenSignatureInvalid
}

// AuthMiddleware JWT 鉴权中间件
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString := ""
		if cookie, err := c.Cookie(AuthCookieName); err == nil {
			tokenString = cookie
		}

		authHeader := c.GetHeader("Authorization")
		if tokenString == "" && authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || parts[0] != "Bearer" {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "认证格式错误"})
				c.Abort()
				return
			}
			tokenString = parts[1]
		}

		if tokenString == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "未提供认证信息"})
			c.Abort()
			return
		}

		claims, err := ParseToken(tokenString)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "认证无效或已过期"})
			c.Abort()
			return
		}

		userID, ok := claims["user_id"].(string)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "认证信息无效"})
			c.Abort()
			return
		}
		writeRequest := c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && c.Request.Method != http.MethodOptions
		bucket, max, window := "read", 600, time.Minute
		if writeRequest {
			bucket, max = "write", 120
		}
		if decision := AllowAPILimit(c.Request.Context(), database.Redis, "user:"+userID, bucket, max, window); !decision.Allowed {
			c.Header("Retry-After", formatRetryAfter(decision.RetryAfter))
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "request rate limit exceeded", "request_id": RequestID(c)})
			c.Abort()
			return
		}
		if decision := AllowAPILimit(c.Request.Context(), database.Redis, "ip:"+c.ClientIP(), bucket, max*2, window); !decision.Allowed {
			c.Header("Retry-After", formatRetryAfter(decision.RetryAfter))
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "request rate limit exceeded", "request_id": RequestID(c)})
			c.Abort()
			return
		}
		if !validateSession(claims) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "session revoked or expired"})
			c.Abort()
			return
		}
		email, ok := claims["email"].(string)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "认证信息无效"})
			c.Abort()
			return
		}
		// Roles are read from the database so demotions take effect immediately.
		role := "user"
		if err := database.Pool.QueryRow(context.Background(),
			`SELECT role FROM users WHERE id=$1`, userID).Scan(&role); err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user no longer exists"})
			c.Abort()
			return
		}

		tenantID := strings.TrimSpace(c.GetHeader("X-Workspace-ID"))
		workspaceRole := ""
		if tenantID == "" {
			err = database.Pool.QueryRow(context.Background(),
				`SELECT tenant_id, role FROM workspace_members WHERE user_id=$1
				 ORDER BY CASE role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 WHEN 'operator' THEN 2 ELSE 3 END, created_at
				 LIMIT 1`, userID).Scan(&tenantID, &workspaceRole)
		} else {
			err = database.Pool.QueryRow(context.Background(),
				`SELECT role FROM workspace_members WHERE tenant_id=$1 AND user_id=$2`,
				tenantID, userID).Scan(&workspaceRole)
		}
		if err != nil {
			c.JSON(http.StatusForbidden, gin.H{"error": "workspace access denied"})
			c.Abort()
			return
		}
		c.Set("user_id", userID)
		c.Set("email", email)
		c.Set("role", role)
		c.Set("tenant_id", tenantID)
		c.Set("workspace_role", workspaceRole)
		c.Next()
	}
}

func formatRetryAfter(d time.Duration) string {
	seconds := int(d.Seconds() + 0.999)
	if seconds < 1 {
		seconds = 1
	}
	return strconv.Itoa(seconds)
}

func GetTenantID(c *gin.Context) string {
	if v, exists := c.Get("tenant_id"); exists {
		if id, ok := v.(string); ok {
			return id
		}
	}
	// API-key authenticated requests predate workspace context and store the
	// tenant in user_id. Keep that path backwards compatible.
	return GetUserID(c)
}

func GetWorkspaceRole(c *gin.Context) string {
	if v, exists := c.Get("workspace_role"); exists {
		if role, ok := v.(string); ok {
			return role
		}
	}
	return ""
}

// AdminMiddleware 管理员权限中间件（需在 AuthMiddleware 之后使用）
func AdminMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, exists := c.Get("role")
		if !exists || role != "admin" {
			c.JSON(http.StatusForbidden, gin.H{"error": "需要管理员权限"})
			c.Abort()
			return
		}
		c.Next()
	}
}

// GetUserID 从 gin.Context 获取 user_id
func GetUserID(c *gin.Context) string {
	if v, exists := c.Get("user_id"); exists {
		if id, ok := v.(string); ok {
			return id
		}
	}
	return ""
}

// GetRole 从 gin.Context 获取 role
func GetRole(c *gin.Context) string {
	if v, exists := c.Get("role"); exists {
		if role, ok := v.(string); ok {
			return role
		}
	}
	return "user"
}

// IsAdmin 检查当前用户是否是管理员
func IsAdmin(c *gin.Context) bool {
	return GetRole(c) == "admin"
}
