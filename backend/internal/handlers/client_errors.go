package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/middleware"
)

func ClientError(c *gin.Context) {
	var input struct {
		Message string `json:"message"`
		Stack   string `json:"stack"`
		Digest  string `json:"digest"`
		URL     string `json:"url"`
	}
	if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Message) == "" {
		Error(c, http.StatusBadRequest, "invalid client error")
		return
	}
	input.Message = truncate(input.Message, 1000)
	input.Stack = truncate(input.Stack, 8000)
	input.URL = truncate(input.URL, 2000)
	record := map[string]interface{}{"level": "error", "message": "frontend_error", "request_id": middleware.RequestID(c), "user_id": middleware.GetUserID(c), "client_message": input.Message, "stack": input.Stack, "digest": input.Digest, "url": input.URL}
	raw, _ := json.Marshal(record)
	log.Print(string(raw))
	c.Status(http.StatusAccepted)
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
