package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/opsalerts"
)

type CollaborationHandler struct{}

func NewCollaborationHandler() *CollaborationHandler { return &CollaborationHandler{} }

func (h *CollaborationHandler) ListInvites(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT id,email,role,expires_at,accepted_at,created_at FROM workspace_invites WHERE tenant_id=$1 ORDER BY created_at DESC`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "query invites failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, email, role string
		var expires, created time.Time
		var accepted *time.Time
		if rows.Scan(&id, &email, &role, &expires, &accepted, &created) == nil {
			out = append(out, gin.H{"id": id, "email": email, "role": role, "expires_at": expires, "accepted_at": accepted, "created_at": created})
		}
	}
	c.JSON(200, out)
}

func (h *CollaborationHandler) RevokeInvite(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	tag, err := database.Pool.Exec(c.Request.Context(), `DELETE FROM workspace_invites WHERE id=$1 AND tenant_id=$2 AND accepted_at IS NULL`, c.Param("id"), middleware.GetTenantID(c))
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 404, "invite not found")
		return
	}
	Audit(c, "workspace.invite.revoke", "workspace_invite", c.Param("id"), nil)
	OKMessage(c, "invite revoked")
}

func randomToken() (string, string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	raw := hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	return raw, hex.EncodeToString(sum[:])
}

func (h *CollaborationHandler) CreateInvite(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	var req struct {
		Email string `json:"email" binding:"required,email"`
		Role  string `json:"role" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil || (req.Role != "admin" && req.Role != "operator" && req.Role != "viewer") {
		Error(c, 400, "invalid invite")
		return
	}
	raw, hash := randomToken()
	id := uuid.NewString()
	_, err := database.Pool.Exec(context.Background(), `INSERT INTO workspace_invites(id,tenant_id,email,role,token_hash,invited_by,expires_at) VALUES($1,$2,LOWER($3),$4,$5,$6,NOW()+INTERVAL '7 days')`, id, middleware.GetTenantID(c), req.Email, req.Role, hash, middleware.GetUserID(c))
	if err != nil {
		Error(c, 500, "create invite failed")
		return
	}
	Audit(c, "workspace.invite.create", "workspace_invite", id, map[string]interface{}{"email": req.Email, "role": req.Role})
	c.JSON(201, gin.H{"id": id, "token": raw, "expires_in": 604800})
}

func (h *CollaborationHandler) AcceptInvite(c *gin.Context) {
	var req struct {
		Token string `json:"token" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid token")
		return
	}
	sum := sha256.Sum256([]byte(req.Token))
	hash := hex.EncodeToString(sum[:])
	userID := middleware.GetUserID(c)
	tx, err := database.Pool.Begin(context.Background())
	if err != nil {
		Error(c, 500, "accept invite failed")
		return
	}
	defer tx.Rollback(context.Background())
	var id, tenantID, email, role string
	err = tx.QueryRow(context.Background(), `SELECT id,tenant_id,email,role FROM workspace_invites WHERE token_hash=$1 AND accepted_at IS NULL AND expires_at>NOW() FOR UPDATE`, hash).Scan(&id, &tenantID, &email, &role)
	if err != nil {
		Error(c, 404, "invite not found or expired")
		return
	}
	var actual string
	if tx.QueryRow(context.Background(), `SELECT LOWER(email) FROM users WHERE id=$1`, userID).Scan(&actual) != nil || actual != strings.ToLower(email) {
		Error(c, 403, "invite email mismatch")
		return
	}
	_, err = tx.Exec(context.Background(), `INSERT INTO workspace_members(tenant_id,user_id,role) VALUES($1,$2,$3) ON CONFLICT(tenant_id,user_id) DO UPDATE SET role=EXCLUDED.role`, tenantID, userID, role)
	if err == nil {
		_, err = tx.Exec(context.Background(), `UPDATE workspace_invites SET accepted_at=NOW() WHERE id=$1`, id)
	}
	if err != nil || tx.Commit(context.Background()) != nil {
		Error(c, 500, "accept invite failed")
		return
	}
	c.JSON(200, gin.H{"tenant_id": tenantID, "role": role})
}

func (h *CollaborationHandler) ListComments(c *gin.Context) {
	tenantID, ruleID := middleware.GetTenantID(c), c.Param("id")
	if !AuthorizeWorkspace(c, PermissionView) || !AuthorizeRule(c, tenantID, ruleID) {
		return
	}
	rows, err := database.Pool.Query(context.Background(), `SELECT c.id,c.version,c.node_id,c.body,c.resolved,c.author_id,u.name,c.created_at FROM automation_comments c LEFT JOIN users u ON u.id=c.author_id WHERE c.tenant_id=$1 AND c.rule_id=$2 ORDER BY c.created_at`, tenantID, ruleID)
	if err != nil {
		Error(c, 500, "query comments failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, body string
		var nodeID *string
		var version *int
		var resolved bool
		var author, name, created interface{}
		if rows.Scan(&id, &version, &nodeID, &body, &resolved, &author, &name, &created) == nil {
			out = append(out, gin.H{"id": id, "version": version, "node_id": nodeID, "body": body, "resolved": resolved, "author_id": author, "author_name": name, "created_at": created})
		}
	}
	c.JSON(200, out)
}

func (h *CollaborationHandler) CreateComment(c *gin.Context) {
	tenantID, ruleID := middleware.GetTenantID(c), c.Param("id")
	if !AuthorizeWorkspace(c, PermissionView) || !AuthorizeRule(c, tenantID, ruleID) {
		return
	}
	var req struct {
		Body    string `json:"body" binding:"required,max=4000"`
		Version *int   `json:"version"`
		NodeID  string `json:"node_id"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid comment")
		return
	}
	id := uuid.NewString()
	_, err := database.Pool.Exec(context.Background(), `INSERT INTO automation_comments(id,tenant_id,rule_id,version,node_id,author_id,body) VALUES($1,$2,$3,$4,NULLIF($5,''),$6,$7)`, id, tenantID, ruleID, req.Version, req.NodeID, middleware.GetUserID(c), req.Body)
	if err != nil {
		Error(c, 500, "create comment failed")
		return
	}
	Audit(c, "automation.comment.create", "rule", ruleID, map[string]interface{}{"comment_id": id})
	c.JSON(201, gin.H{"id": id})
}

func (h *CollaborationHandler) RequestApproval(c *gin.Context) {
	tenantID, ruleID := middleware.GetTenantID(c), c.Param("id")
	if !AuthorizeWorkspace(c, PermissionOperate) || !AuthorizeRule(c, tenantID, ruleID) {
		return
	}
	var req struct {
		Version int    `json:"version" binding:"required"`
		Note    string `json:"note"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid approval")
		return
	}
	id := uuid.NewString()
	_, err := database.Pool.Exec(context.Background(), `INSERT INTO automation_approvals(id,tenant_id,rule_id,version,requested_by,note) SELECT $1,$2,$3,$4,$5,$6 WHERE EXISTS(SELECT 1 FROM automation_versions WHERE rule_id=$3 AND version=$4 AND status='draft') ON CONFLICT(rule_id,version) DO UPDATE SET status='pending',requested_by=EXCLUDED.requested_by,note=EXCLUDED.note,rejection_reason='',submission_count=automation_approvals.submission_count+1,reviewed_by=NULL,reviewed_at=NULL`, id, tenantID, ruleID, req.Version, middleware.GetUserID(c), req.Note)
	if err != nil {
		Error(c, 500, "request approval failed")
		return
	}
	Audit(c, "automation.approval.request", "rule", ruleID, map[string]interface{}{"version": req.Version})
	c.JSON(201, gin.H{"id": id, "status": "pending"})
}

func (h *CollaborationHandler) ReviewApproval(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	var req struct {
		Status string `json:"status" binding:"required"`
		Note   string `json:"note"`
		Reason string `json:"reason"`
	}
	if c.ShouldBindJSON(&req) != nil || (req.Status != "approved" && req.Status != "rejected") {
		Error(c, 400, "invalid review")
		return
	}
	if req.Status == "rejected" && strings.TrimSpace(req.Reason) == "" {
		Error(c, 400, "rejection reason required")
		return
	}
	tag, err := database.Pool.Exec(context.Background(), `UPDATE automation_approvals SET status=$3,note=CASE WHEN $4='' THEN note ELSE $4 END,rejection_reason=$5,reviewed_by=$2,reviewed_at=NOW() WHERE id=$1 AND tenant_id=$6 AND status='pending'`, c.Param("approvalId"), middleware.GetUserID(c), req.Status, req.Note, req.Reason, middleware.GetTenantID(c))
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 404, "approval not found")
		return
	}
	Audit(c, "automation.approval.review", "approval", c.Param("approvalId"), map[string]interface{}{"status": req.Status})
	OKMessage(c, "ok")
}

func (h *CollaborationHandler) UpdateAlert(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionOperate) {
		return
	}
	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil || (req.Status != "acknowledged" && req.Status != "resolved") {
		Error(c, 400, "invalid status")
		return
	}
	resolved := "NULL"
	if req.Status == "resolved" {
		resolved = "NOW()"
	}
	q := `UPDATE ops_alerts SET status=$3,acknowledged_by=$2,resolved_at=` + resolved + ` WHERE id=$1 AND tenant_id=$4`
	tag, err := database.Pool.Exec(context.Background(), q, c.Param("id"), middleware.GetUserID(c), req.Status, middleware.GetTenantID(c))
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 404, "alert not found")
		return
	}
	Audit(c, "ops.alert."+req.Status, "ops_alert", c.Param("id"), nil)
	OKMessage(c, "ok")
}

func (h *CollaborationHandler) MuteAlert(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionOperate) {
		return
	}
	var req struct {
		Minutes int `json:"minutes" binding:"required,min=1,max=10080"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, http.StatusBadRequest, "invalid mute duration")
		return
	}
	tag, err := database.Pool.Exec(c.Request.Context(), `UPDATE ops_alerts SET muted_until=NOW()+($3::text||' minutes')::interval WHERE id=$1 AND tenant_id=$2`, c.Param("id"), middleware.GetTenantID(c), req.Minutes)
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, http.StatusNotFound, "alert not found")
		return
	}
	Audit(c, "ops.alert.mute", "ops_alert", c.Param("id"), map[string]interface{}{"minutes": req.Minutes})
	OKMessage(c, "ok")
}

func (h *CollaborationHandler) CreateAlertChannel(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	var req struct {
		Name   string `json:"name" binding:"required"`
		Kind   string `json:"kind" binding:"required"`
		Config string `json:"config" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil || (req.Kind != "telegram" && req.Kind != "webhook") {
		Error(c, 400, "invalid channel")
		return
	}
	enc, err := middleware.EncryptToken(req.Config)
	if err != nil {
		Error(c, 500, "encrypt channel failed")
		return
	}
	id := uuid.NewString()
	_, err = database.Pool.Exec(context.Background(), `INSERT INTO alert_channels(id,tenant_id,name,kind,config_enc,created_by) VALUES($1,$2,$3,$4,$5,$6)`, id, middleware.GetTenantID(c), req.Name, req.Kind, enc, middleware.GetUserID(c))
	if err != nil {
		Error(c, 500, "create channel failed")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h *CollaborationHandler) CreateAlert(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionOperate) {
		return
	}
	var req struct {
		Severity string                 `json:"severity" binding:"required"`
		Source   string                 `json:"source" binding:"required"`
		Title    string                 `json:"title" binding:"required"`
		Detail   map[string]interface{} `json:"detail"`
	}
	if c.ShouldBindJSON(&req) != nil || (req.Severity != "info" && req.Severity != "warning" && req.Severity != "critical") {
		Error(c, 400, "invalid alert")
		return
	}
	id := uuid.NewString()
	raw, _ := json.Marshal(req.Detail)
	dedupeKey := fmt.Sprintf("%x", sha256.Sum256([]byte(req.Source+"\x00"+req.Title)))
	err := database.Pool.QueryRow(context.Background(), `INSERT INTO ops_alerts(id,tenant_id,severity,source,title,detail,dedupe_key)
		VALUES($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT(tenant_id,dedupe_key) WHERE dedupe_key<>'' AND status IN ('open','acknowledged')
		DO UPDATE SET severity=EXCLUDED.severity,detail=EXCLUDED.detail,occurrence_count=ops_alerts.occurrence_count+1,last_seen_at=NOW()
		RETURNING id`, id, middleware.GetTenantID(c), req.Severity, req.Source, req.Title, raw, dedupeKey).Scan(&id)
	if err != nil {
		Error(c, 500, "create alert failed")
		return
	}
	opsalerts.Notify(database.Pool, id, middleware.GetTenantID(c), req.Severity, req.Title, req.Source, req.Detail)
	c.JSON(http.StatusCreated, gin.H{"id": id})
}
