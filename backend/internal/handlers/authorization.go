package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

const (
	PermissionView    = "view"
	PermissionOperate = "operate"
	PermissionAdmin   = "admin"
	PermissionEdit    = "edit"
	PermissionPublish = "publish"
)

func workspaceAllows(role, permission string) bool {
	rank := map[string]int{"viewer": 1, "operator": 2, "admin": 3, "owner": 4}
	required := map[string]int{PermissionView: 1, PermissionOperate: 2, PermissionEdit: 2, PermissionPublish: 3, PermissionAdmin: 3}
	return rank[role] >= required[permission]
}

func AuthorizeWorkspace(c *gin.Context, permission string) bool {
	if permission == PermissionEdit || permission == PermissionPublish {
		column := "can_edit"
		if permission == PermissionPublish {
			column = "can_publish"
		}
		var allowed bool
		q := `SELECT COALESCE(` + column + `,FALSE) FROM workspace_members WHERE tenant_id=$1 AND user_id=$2`
		_ = database.Pool.QueryRow(c.Request.Context(), q, middleware.GetTenantID(c), middleware.GetUserID(c)).Scan(&allowed)
		if middleware.IsAdmin(c) || allowed {
			return true
		}
		Error(c, http.StatusForbidden, "workspace "+permission+" permission denied")
		return false
	}
	if middleware.IsAdmin(c) || workspaceAllows(middleware.GetWorkspaceRole(c), permission) {
		return true
	}
	Error(c, http.StatusForbidden, "workspace permission denied")
	return false
}

func requireWorkspaceOwner(c *gin.Context) bool {
	if middleware.IsAdmin(c) || middleware.GetWorkspaceRole(c) == "owner" {
		return true
	}
	Error(c, http.StatusForbidden, "workspace owner permission required")
	return false
}

func AuthorizeBot(c *gin.Context, userID, botID string) bool {
	return authorizeBot(c, botID, PermissionOperate)
}

func authorizeBot(c *gin.Context, botID, permission string) bool {
	var tenantID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM bots WHERE id = $1`, botID).Scan(&tenantID)
	if err != nil {
		Error(c, http.StatusNotFound, "Bot 不存在")
		return false
	}
	if tenantID != middleware.GetTenantID(c) {
		Error(c, http.StatusForbidden, "无权操作")
		return false
	}
	return AuthorizeWorkspace(c, permission)
}

func AuthorizeChat(c *gin.Context, userID, botID string, chatID int64) bool {
	if !AuthorizeBot(c, userID, botID) {
		return false
	}

	var exists bool
	err := database.Pool.QueryRow(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM chats WHERE id = $1 AND bot_id = $2)`,
		chatID, botID).Scan(&exists)
	if err != nil || !exists {
		Error(c, http.StatusNotFound, "群组不存在")
		return false
	}
	return true
}

func AuthorizeRule(c *gin.Context, userID, ruleID string) bool {
	_ = userID
	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM rules WHERE id = $1`, ruleID).Scan(&ownerID)
	if err != nil {
		Error(c, http.StatusNotFound, "规则不存在")
		return false
	}
	if ownerID != middleware.GetTenantID(c) || !AuthorizeWorkspace(c, PermissionOperate) {
		Error(c, http.StatusForbidden, "无权操作")
		return false
	}
	return true
}

func AuthorizeRuleScope(c *gin.Context, userID string, botID *string, chatID *int64) bool {
	if botID == nil {
		if chatID != nil {
			Error(c, http.StatusForbidden, "无权操作指定的 Bot 或群组")
			return false
		}
		return AuthorizeWorkspace(c, PermissionOperate)
	}
	if chatID == nil {
		return AuthorizeBot(c, userID, *botID)
	}
	return AuthorizeChat(c, userID, *botID, *chatID)
}
