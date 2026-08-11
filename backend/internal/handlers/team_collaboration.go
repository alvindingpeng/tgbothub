package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

func (h *CollaborationHandler) ListApprovals(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT a.id,a.rule_id,a.version,a.status,a.note,a.rejection_reason,a.submission_count,a.requested_by,ru.name,a.reviewed_by,rv.name,a.created_at,a.reviewed_at FROM automation_approvals a LEFT JOIN users ru ON ru.id=a.requested_by LEFT JOIN users rv ON rv.id=a.reviewed_by WHERE a.tenant_id=$1 ORDER BY a.created_at DESC LIMIT 200`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "query approvals failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, ruleID, status, note, reason string
		var version, count int
		var requester, requesterName, reviewer, reviewerName, reviewed interface{}
		var created time.Time
		if rows.Scan(&id, &ruleID, &version, &status, &note, &reason, &count, &requester, &requesterName, &reviewer, &reviewerName, &created, &reviewed) == nil {
			out = append(out, gin.H{"id": id, "rule_id": ruleID, "version": version, "status": status, "note": note, "rejection_reason": reason, "submission_count": count, "requested_by": requester, "requester_name": requesterName, "reviewed_by": reviewer, "reviewer_name": reviewerName, "created_at": created, "reviewed_at": reviewed})
		}
	}
	c.JSON(200, out)
}

func (h *CollaborationHandler) AcquireDraftLock(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var req struct {
		Version      int    `json:"version" binding:"required"`
		BaseChecksum string `json:"base_checksum"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid lock")
		return
	}
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	tenantID, userID, ruleID := middleware.GetTenantID(c), middleware.GetUserID(c), c.Param("id")
	var owner string
	err := database.Pool.QueryRow(c.Request.Context(), `INSERT INTO automation_draft_locks(rule_id,tenant_id,user_id,version,lock_token,base_checksum,expires_at) VALUES($1,$2,$3,$4,$5,$6,NOW()+INTERVAL '90 seconds') ON CONFLICT(rule_id) DO UPDATE SET user_id=EXCLUDED.user_id,version=EXCLUDED.version,lock_token=EXCLUDED.lock_token,base_checksum=EXCLUDED.base_checksum,expires_at=EXCLUDED.expires_at,updated_at=NOW() WHERE automation_draft_locks.expires_at<NOW() OR automation_draft_locks.user_id=EXCLUDED.user_id RETURNING user_id`, ruleID, tenantID, userID, req.Version, token, req.BaseChecksum).Scan(&owner)
	if err != nil {
		Error(c, http.StatusConflict, "draft is being edited by another member")
		return
	}
	c.JSON(200, gin.H{"lock_token": token, "expires_in": 90, "user_id": owner})
}

func (h *CollaborationHandler) ReleaseDraftLock(c *gin.Context) {
	var req struct {
		Token string `json:"lock_token" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid lock token")
		return
	}
	database.Pool.Exec(c.Request.Context(), `DELETE FROM automation_draft_locks WHERE rule_id=$1 AND user_id=$2 AND lock_token=$3`, c.Param("id"), middleware.GetUserID(c), req.Token)
	OKMessage(c, "lock released")
}

func (h *CollaborationHandler) OnlineEditors(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT l.user_id,u.name,l.version,l.expires_at FROM automation_draft_locks l JOIN users u ON u.id=l.user_id WHERE l.rule_id=$1 AND l.tenant_id=$2 AND l.expires_at>NOW()`, c.Param("id"), middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "query editors failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, name string
		var version int
		var expires time.Time
		if rows.Scan(&id, &name, &version, &expires) == nil {
			out = append(out, gin.H{"user_id": id, "name": name, "version": version, "expires_at": expires})
		}
	}
	c.JSON(200, out)
}

func (h *CollaborationHandler) Notifications(c *gin.Context) {
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT id,kind,title,body,resource_type,resource_id,read_at,created_at FROM workspace_notifications WHERE tenant_id=$1 AND (user_id IS NULL OR user_id=$2) ORDER BY created_at DESC LIMIT 100`, middleware.GetTenantID(c), middleware.GetUserID(c))
	if err != nil {
		Error(c, 500, "query notifications failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, kind, title, body string
		var rt, rid, read interface{}
		var created time.Time
		if rows.Scan(&id, &kind, &title, &body, &rt, &rid, &read, &created) == nil {
			out = append(out, gin.H{"id": id, "kind": kind, "title": title, "body": body, "resource_type": rt, "resource_id": rid, "read_at": read, "created_at": created})
		}
	}
	c.JSON(200, out)
}

func (h *CollaborationHandler) ReadNotification(c *gin.Context) {
	tag, err := database.Pool.Exec(c.Request.Context(), `UPDATE workspace_notifications SET read_at=NOW() WHERE id=$1 AND tenant_id=$2 AND (user_id IS NULL OR user_id=$3)`, c.Param("id"), middleware.GetTenantID(c), middleware.GetUserID(c))
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 404, "notification not found")
		return
	}
	OKMessage(c, "ok")
}

func (h *CollaborationHandler) Activity(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT a.id,a.action,a.target_type,a.target_id,a.detail,a.created_at,u.name FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_id WHERE a.tenant_id=$1 ORDER BY a.created_at DESC LIMIT 200`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "query activity failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, action, targetType, targetID string
		var detail, actor interface{}
		var created time.Time
		if rows.Scan(&id, &action, &targetType, &targetID, &detail, &created, &actor) == nil {
			out = append(out, gin.H{"id": id, "action": action, "target_type": targetType, "target_id": targetID, "detail": detail, "created_at": created, "actor_name": actor})
		}
	}
	c.JSON(200, out)
}
