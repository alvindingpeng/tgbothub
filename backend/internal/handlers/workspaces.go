package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

type WorkspaceHandler struct{}

func NewWorkspaceHandler() *WorkspaceHandler { return &WorkspaceHandler{} }

func (h *WorkspaceHandler) List(c *gin.Context) {
	rows, err := database.Pool.Query(context.Background(), `
		SELECT t.id, t.name, t.plan, wm.role, t.created_at
		FROM workspace_members wm JOIN tenants t ON t.id=wm.tenant_id
		WHERE wm.user_id=$1 ORDER BY t.created_at`, middleware.GetUserID(c))
	if err != nil {
		Error(c, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var id, name, plan, role string
		var created time.Time
		if rows.Scan(&id, &name, &plan, &role, &created) == nil {
			items = append(items, gin.H{"id": id, "name": name, "plan": plan, "role": role, "created_at": created})
		}
	}
	c.JSON(http.StatusOK, items)
}

func (h *WorkspaceHandler) Create(c *gin.Context) {
	var req struct {
		Name string `json:"name" binding:"required,min=2,max=80"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, http.StatusBadRequest, "invalid name")
		return
	}
	tx, err := database.Pool.Begin(context.Background())
	if err != nil {
		Error(c, 500, "create failed")
		return
	}
	defer tx.Rollback(context.Background())
	var id string
	if err = tx.QueryRow(context.Background(), `INSERT INTO tenants(name,plan) VALUES($1,'free') RETURNING id`, req.Name).Scan(&id); err != nil {
		Error(c, 500, "create failed")
		return
	}
	if _, err = tx.Exec(context.Background(), `INSERT INTO workspace_members(tenant_id,user_id,role,can_edit,can_publish) VALUES($1,$2,'owner',true,true)`, id, middleware.GetUserID(c)); err != nil {
		Error(c, 500, "create failed")
		return
	}
	if err = tx.Commit(context.Background()); err != nil {
		Error(c, 500, "create failed")
		return
	}
	Audit(c, "workspace.create", "workspace", id, gin.H{"name": req.Name})
	c.JSON(http.StatusCreated, gin.H{"id": id, "name": req.Name, "role": "owner"})
}

func (h *WorkspaceHandler) Members(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	rows, err := database.Pool.Query(context.Background(), `SELECT u.id,u.email,u.name,wm.role,COALESCE(wm.can_edit,FALSE),COALESCE(wm.can_publish,FALSE),wm.created_at FROM workspace_members wm JOIN users u ON u.id=wm.user_id WHERE wm.tenant_id=$1 ORDER BY wm.created_at`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "query failed")
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var id, email, name, role string
		var canEdit, canPublish bool
		var created time.Time
		if rows.Scan(&id, &email, &name, &role, &canEdit, &canPublish, &created) == nil {
			items = append(items, gin.H{"id": id, "email": email, "name": name, "role": role, "can_edit": canEdit, "can_publish": canPublish, "created_at": created})
		}
	}
	c.JSON(200, items)
}

func (h *WorkspaceHandler) AddMember(c *gin.Context) {
	if !requireWorkspaceOwner(c) {
		return
	}
	var req struct {
		Email      string `json:"email" binding:"required,email"`
		Role       string `json:"role" binding:"required"`
		CanEdit    *bool  `json:"can_edit"`
		CanPublish *bool  `json:"can_publish"`
	}
	if c.ShouldBindJSON(&req) != nil || !workspaceAllows(req.Role, PermissionView) || req.Role == "owner" {
		Error(c, 400, "invalid member")
		return
	}
	var userID string
	var currentMemberRole string
	if database.Pool.QueryRow(context.Background(), `SELECT id FROM users WHERE lower(email)=lower($1)`, req.Email).Scan(&userID) != nil {
		Error(c, 404, "user not found")
		return
	}
	_ = database.Pool.QueryRow(context.Background(), `SELECT role FROM workspace_members WHERE tenant_id=$1 AND user_id=$2`, middleware.GetTenantID(c), middleware.GetUserID(c)).Scan(&currentMemberRole)
	if !middleware.IsAdmin(c) && currentMemberRole != "owner" {
		Error(c, 403, "workspace owner permission required")
		return
	}
	if req.Role == "owner" {
		Error(c, 400, "use ownership transfer to assign owner")
		return
	}
	canEdit, canPublish := req.Role == "admin" || req.Role == "operator", req.Role == "admin"
	if req.CanEdit != nil {
		canEdit = *req.CanEdit
	}
	if req.CanPublish != nil {
		canPublish = *req.CanPublish
	}
	_, err := database.Pool.Exec(context.Background(), `INSERT INTO workspace_members(tenant_id,user_id,role,invited_by,can_edit,can_publish) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(tenant_id,user_id) DO UPDATE SET role=EXCLUDED.role,can_edit=EXCLUDED.can_edit,can_publish=EXCLUDED.can_publish`, middleware.GetTenantID(c), userID, req.Role, middleware.GetUserID(c), canEdit, canPublish)
	if err != nil {
		Error(c, 500, "save failed")
		return
	}
	Audit(c, "workspace.member.upsert", "user", userID, gin.H{"role": req.Role})
	OKMessage(c, "member saved")
}

func (h *WorkspaceHandler) RemoveMember(c *gin.Context) {
	if !requireWorkspaceOwner(c) {
		return
	}
	userID := c.Param("userId")
	var role string
	if database.Pool.QueryRow(context.Background(), `SELECT role FROM workspace_members WHERE tenant_id=$1 AND user_id=$2`, middleware.GetTenantID(c), userID).Scan(&role) != nil {
		Error(c, 404, "member not found")
		return
	}
	if role == "owner" {
		Error(c, 400, "owner cannot be removed")
		return
	}
	database.Pool.Exec(context.Background(), `DELETE FROM workspace_members WHERE tenant_id=$1 AND user_id=$2`, middleware.GetTenantID(c), userID)
	Audit(c, "workspace.member.remove", "user", userID, nil)
	OKMessage(c, "member removed")
}
