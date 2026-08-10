package handlers

import (
	"context"
	"encoding/json"
	"log"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

func Audit(c *gin.Context, action, targetType, targetID string, detail map[string]interface{}) {
	c.Set("audit_written", true)
	if detail == nil {
		detail = map[string]interface{}{}
	}
	detailJSON, err := json.Marshal(detail)
	if err != nil {
		detailJSON = []byte(`{}`)
	}

	var actorID interface{}
	if id := middleware.GetUserID(c); id != "" {
		actorID = id
	}

	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO audit_logs (tenant_id, actor_id, action, target_type, target_id, detail, ip, user_agent)
		 VALUES (NULLIF($1,'')::uuid, $2, $3, $4, $5, $6, $7, $8)`,
		middleware.GetTenantID(c), actorID, action, targetType, targetID, detailJSON, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		log.Printf("audit log write failed: action=%s target=%s/%s err=%v", action, targetType, targetID, err)
	}
}

// AuditMiddleware guarantees coverage for successful state-changing requests.
// Handlers can still emit richer records with Audit; duplicates are suppressed.
func AuditMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if c.Request.Method == "GET" || c.Request.Method == "HEAD" || c.Request.Method == "OPTIONS" || c.Writer.Status() >= 400 {
			return
		}
		if _, exists := c.Get("audit_written"); exists {
			return
		}
		Audit(c, "http."+strings.ToLower(c.Request.Method), "route", c.FullPath(), map[string]interface{}{"status": c.Writer.Status()})
	}
}
