package handlers

import (
	"context"
	"encoding/json"
	"log"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

func Audit(c *gin.Context, action, targetType, targetID string, detail map[string]interface{}) {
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
		`INSERT INTO audit_logs (actor_id, action, target_type, target_id, detail, ip, user_agent)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		actorID, action, targetType, targetID, detailJSON, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		log.Printf("audit log write failed: action=%s target=%s/%s err=%v", action, targetType, targetID, err)
	}
}
