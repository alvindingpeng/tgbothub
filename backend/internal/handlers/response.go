package handlers

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/middleware"
)

// 统一响应封装（P2-8 错误标准化）
//
// 历史背景: 各 handler 原先直接写 c.JSON(status, gin.H{"error": msg})，
// 虽已"一致"但存在大量重复样板。这里集中为 Error/Errorf/OK/OKMessage，
// 统一错误信封格式 {"error": msg}，便于后续统一拦截/日志/国际化。

// Error 返回统一错误响应 {"error": msg}。调用方仍需自行 return。
func Error(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": msg, "request_id": middleware.RequestID(c)})
}

// Errorf 格式化并返回统一错误响应。
func Errorf(c *gin.Context, status int, format string, args ...interface{}) {
	c.JSON(status, gin.H{"error": fmt.Sprintf(format, args...), "request_id": middleware.RequestID(c)})
}

// OK 返回 200 + 任意数据体（data 通常已是 gin.H / struct）。
func OK(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, data)
}

// OKMessage 返回 200 + {"message": msg}。
func OKMessage(c *gin.Context, msg string) {
	c.JSON(http.StatusOK, gin.H{"message": msg})
}
