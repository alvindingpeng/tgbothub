package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/ruleengine"
)

var variableKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

type AutomationHandler struct{}

func NewAutomationHandler() *AutomationHandler { return &AutomationHandler{} }

type automationDefinition struct {
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	BotID       *string                  `json:"bot_id"`
	ChatID      *int64                   `json:"chat_id"`
	Trigger     ruleengine.TriggerConfig `json:"trigger" binding:"required"`
	Conditions  []ruleengine.Condition   `json:"conditions"`
	Actions     []ruleengine.Action      `json:"actions" binding:"required"`
	Priority    int                      `json:"priority"`
}

func (h *AutomationHandler) CreateDraft(c *gin.Context) {
	tenantID, ruleID := middleware.GetTenantID(c), c.Param("id")
	if !AuthorizeWorkspace(c, PermissionEdit) || !AuthorizeRule(c, tenantID, ruleID) {
		return
	}
	var req struct {
		Definition automationDefinition `json:"definition" binding:"required"`
		ChangeNote string               `json:"change_note"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Definition.Name) == "" || req.Definition.Trigger.Type == "" || len(req.Definition.Actions) == 0 {
		Error(c, http.StatusBadRequest, "invalid TCA definition")
		return
	}
	saveDraft(c, tenantID, ruleID, req.Definition, req.ChangeNote)
}

func saveDraft(c *gin.Context, tenantID, ruleID string, d automationDefinition, note string) {
	if !AuthorizeRuleScope(c, tenantID, d.BotID, d.ChatID) || !allowSkillBindings(c, d) {
		return
	}
	definition, _ := json.Marshal(d)
	tx, err := database.Pool.Begin(context.Background())
	if err != nil {
		Error(c, http.StatusInternalServerError, "create draft failed")
		return
	}
	defer tx.Rollback(context.Background())
	var version int
	_, err = tx.Exec(context.Background(), `SELECT pg_advisory_xact_lock(hashtext($1))`, ruleID)
	if err == nil {
		err = tx.QueryRow(context.Background(), `SELECT COALESCE(MAX(version),0)+1 FROM automation_versions WHERE rule_id=$1`, ruleID).Scan(&version)
	}
	if err == nil {
		_, err = tx.Exec(context.Background(), `INSERT INTO automation_versions(tenant_id,rule_id,version,status,definition,change_note,created_by)
			VALUES($1,$2,$3,'draft',$4,$5,$6)`, tenantID, ruleID, version, definition, note, middleware.GetUserID(c))
	}
	if err != nil || tx.Commit(context.Background()) != nil {
		Error(c, http.StatusInternalServerError, "create draft failed")
		return
	}
	Audit(c, "automation.draft.create", "rule", ruleID, map[string]interface{}{"version": version})
	c.JSON(http.StatusCreated, gin.H{"rule_id": ruleID, "version": version, "status": "draft"})
}

func (h *AutomationHandler) ListVersions(c *gin.Context) {
	tenantID, ruleID := middleware.GetTenantID(c), c.Param("id")
	if !AuthorizeWorkspace(c, PermissionView) || !AuthorizeRule(c, tenantID, ruleID) {
		return
	}
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT v.version,v.status,v.definition,v.change_note,v.created_by,v.created_at,v.published_at,
		COALESCE(a.id::text,''),COALESCE(a.status,''),COALESCE(a.rejection_reason,'')
		FROM automation_versions v LEFT JOIN automation_approvals a USING(tenant_id,rule_id,version)
		WHERE v.tenant_id=$1 AND v.rule_id=$2 ORDER BY v.version DESC`, tenantID, ruleID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "query versions failed")
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var version int
		var status, note string
		var definition json.RawMessage
		var createdBy, createdAt, publishedAt interface{}
		var reviewID, reviewStatus, reason string
		if rows.Scan(&version, &status, &definition, &note, &createdBy, &createdAt, &publishedAt, &reviewID, &reviewStatus, &reason) != nil {
			Error(c, 500, "cannot read version")
			return
		}
		items = append(items, gin.H{"version": version, "status": status, "definition": definition, "change_note": note, "created_by": createdBy, "created_at": createdAt, "published_at": publishedAt,
			"review_id": reviewID, "review_status": reviewStatus, "rejection_reason": reason})
	}
	if rows.Err() != nil {
		Error(c, 500, "cannot list versions")
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h *AutomationHandler) Publish(c *gin.Context)  { h.publishVersion(c, false) }
func (h *AutomationHandler) Rollback(c *gin.Context) { h.publishVersion(c, true) }

func (h *AutomationHandler) publishVersion(c *gin.Context, rollback bool) {
	tenantID, ruleID := middleware.GetTenantID(c), c.Param("id")
	if !AuthorizeWorkspace(c, PermissionPublish) || !AuthorizeRule(c, tenantID, ruleID) {
		return
	}
	version, err := strconv.Atoi(c.Param("version"))
	if err != nil || version < 1 {
		Error(c, http.StatusBadRequest, "invalid version")
		return
	}
	tx, err := database.Pool.Begin(context.Background())
	if err != nil {
		Error(c, http.StatusInternalServerError, "publish failed")
		return
	}
	defer tx.Rollback(context.Background())
	var raw []byte
	var state string
	if _, err = tx.Exec(c.Request.Context(), "SELECT pg_advisory_xact_lock(hashtext($1))", ruleID); err != nil {
		Error(c, 500, "lock failed")
		return
	}
	if err = tx.QueryRow(c.Request.Context(), `SELECT definition,status FROM automation_versions WHERE tenant_id=$1 AND rule_id=$2 AND version=$3 FOR UPDATE`, tenantID, ruleID, version).Scan(&raw, &state); err != nil {
		Error(c, 404, "version not found")
		return
	}
	if rollback && state != "superseded" || !rollback && state != "draft" {
		Error(c, 409, "invalid version state")
		return
	}
	if !rollback {
		var approved bool
		_ = tx.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM automation_approvals WHERE tenant_id=$1 AND rule_id=$2 AND version=$3 AND status='approved')`, tenantID, ruleID, version).Scan(&approved)
		if !approved {
			Error(c, http.StatusConflict, "version requires approval")
			return
		}
	}
	var d automationDefinition
	if json.Unmarshal(raw, &d) != nil || d.Trigger.Type == "" || len(d.Actions) == 0 {
		Error(c, http.StatusUnprocessableEntity, "invalid stored TCA definition")
		return
	}
	if !AuthorizeRuleScope(c, tenantID, d.BotID, d.ChatID) || !allowSkillBindings(c, d) {
		return
	}
	publishVersion := version
	if rollback {
		err = tx.QueryRow(context.Background(), `SELECT COALESCE(MAX(version),0)+1 FROM automation_versions WHERE rule_id=$1`, ruleID).Scan(&publishVersion)
		if err == nil {
			_, err = tx.Exec(context.Background(), `INSERT INTO automation_versions(tenant_id,rule_id,version,status,definition,change_note,created_by,published_at)
				VALUES($1,$2,$3,'published',$4,$5,$6,NOW())`, tenantID, ruleID, publishVersion, raw, "rollback to version "+strconv.Itoa(version), middleware.GetUserID(c))
		}
	} else {
		_, err = tx.Exec(context.Background(), `UPDATE automation_versions SET status='published',published_at=NOW() WHERE rule_id=$1 AND version=$2 AND status='draft'`, ruleID, version)
	}
	if err == nil {
		_, err = tx.Exec(context.Background(), `UPDATE automation_versions SET status='superseded' WHERE rule_id=$1 AND version<>$2 AND status='published'`, ruleID, publishVersion)
	}
	if err == nil {
		trigger, _ := json.Marshal(d.Trigger)
		conditions, _ := json.Marshal(d.Conditions)
		actions, _ := json.Marshal(d.Actions)
		_, err = tx.Exec(context.Background(), `UPDATE rules SET name=$3,description=$4,bot_id=$5,chat_id=$6,trigger=$7,conditions=$8,actions=$9,
			priority=$10,enabled=TRUE,lifecycle_status='published',published_version=$11,updated_at=NOW() WHERE id=$1 AND tenant_id=$2`,
			ruleID, tenantID, d.Name, d.Description, d.BotID, d.ChatID, trigger, conditions, actions, d.Priority, publishVersion)
	}
	if err == nil {
		_, err = tx.Exec(c.Request.Context(), `UPDATE automation_runs SET status='failed',error='version_changed',finished_at=now(),touched_at=now() WHERE tenant_id=$1 AND rule_id=$2 AND status='queued' AND version IS DISTINCT FROM $3`, tenantID, ruleID, publishVersion)
	}
	if err != nil || tx.Commit(context.Background()) != nil {
		Error(c, http.StatusInternalServerError, "publish failed")
		return
	}
	action := "automation.publish"
	if rollback {
		action = "automation.rollback"
	}
	Audit(c, action, "rule", ruleID, map[string]interface{}{"source_version": version, "published_version": publishVersion})
	c.JSON(http.StatusOK, gin.H{"rule_id": ruleID, "published_version": publishVersion})
}

func (h *AutomationHandler) ListVariables(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	rows, err := database.Pool.Query(context.Background(), `SELECT key,value,updated_at FROM workspace_variables WHERE tenant_id=$1 ORDER BY key`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "query variables failed")
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var key, value string
		var updated interface{}
		if rows.Scan(&key, &value, &updated) == nil {
			items = append(items, gin.H{"key": key, "value": value, "updated_at": updated})
		}
	}
	c.JSON(200, items)
}

func (h *AutomationHandler) PutVariable(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionOperate) {
		return
	}
	key := c.Param("key")
	var req struct {
		Value string `json:"value" binding:"required"`
	}
	if !variableKey.MatchString(key) || c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid variable")
		return
	}
	_, err := database.Pool.Exec(context.Background(), `INSERT INTO workspace_variables(tenant_id,key,value,updated_by) VALUES($1,$2,$3,$4)
		ON CONFLICT(tenant_id,key) DO UPDATE SET value=EXCLUDED.value,updated_by=EXCLUDED.updated_by,updated_at=NOW()`, middleware.GetTenantID(c), key, req.Value, middleware.GetUserID(c))
	if err != nil {
		Error(c, 500, "save variable failed")
		return
	}
	Audit(c, "variable.put", "variable", key, nil)
	OKMessage(c, "ok")
}

func (h *AutomationHandler) PutCredential(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	name := c.Param("name")
	var req struct {
		Value string `json:"value" binding:"required"`
		Kind  string `json:"kind"`
	}
	if name == "" || c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid credential")
		return
	}
	enc, err := middleware.EncryptToken(req.Value)
	if err != nil {
		Error(c, 500, "encrypt credential failed")
		return
	}
	if req.Kind == "" {
		req.Kind = "secret"
	}
	_, err = database.Pool.Exec(context.Background(), `INSERT INTO workspace_credentials(tenant_id,name,kind,value_enc,created_by) VALUES($1,$2,$3,$4,$5)
		ON CONFLICT(tenant_id,name) DO UPDATE SET kind=EXCLUDED.kind,value_enc=EXCLUDED.value_enc,updated_at=NOW()`, middleware.GetTenantID(c), name, req.Kind, enc, middleware.GetUserID(c))
	if err != nil {
		Error(c, 500, "save credential failed")
		return
	}
	Audit(c, "credential.put", "credential", name, nil)
	c.JSON(200, gin.H{"name": name, "kind": req.Kind, "stored": true})
}

func (h *AutomationHandler) CreateCredential(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	var req struct {
		Name  string `json:"name" binding:"required"`
		Value string `json:"value" binding:"required"`
		Kind  string `json:"kind"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid credential")
		return
	}
	c.Params = append(c.Params, gin.Param{Key: "name", Value: req.Name})
	body := gin.H{"value": req.Value, "kind": req.Kind}
	raw, _ := json.Marshal(body)
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	h.PutCredential(c)
}

func (h *AutomationHandler) DeleteCredential(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	tag, err := database.Pool.Exec(context.Background(), `DELETE FROM workspace_credentials WHERE tenant_id=$1 AND id=$2`, middleware.GetTenantID(c), c.Param("id"))
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 404, "credential not found")
		return
	}
	Audit(c, "credential.delete", "credential", c.Param("id"), nil)
	OKMessage(c, "ok")
}

func (h *AutomationHandler) ListTemplates(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	rows, err := database.Pool.Query(context.Background(), `SELECT id,name,description,definition,visibility,created_at FROM automation_templates
		WHERE tenant_id=$1 OR (tenant_id IS NULL AND visibility='public') ORDER BY created_at DESC`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "query templates failed")
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var id, name, description, visibility string
		var definition json.RawMessage
		var created interface{}
		if rows.Scan(&id, &name, &description, &definition, &visibility, &created) == nil {
			items = append(items, gin.H{"id": id, "name": name, "description": description, "definition": definition, "visibility": visibility, "created_at": created})
		}
	}
	c.JSON(200, items)
}

func (h *AutomationHandler) CreateTemplate(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionOperate) {
		return
	}
	var req struct {
		Name        string               `json:"name" binding:"required"`
		Description string               `json:"description"`
		Definition  automationDefinition `json:"definition" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Definition.Trigger.Type == "" || len(req.Definition.Actions) == 0 {
		Error(c, 400, "invalid template")
		return
	}
	raw, _ := json.Marshal(req.Definition)
	id := uuid.NewString()
	_, err := database.Pool.Exec(context.Background(), `INSERT INTO automation_templates(id,tenant_id,name,description,definition,created_by) VALUES($1,$2,$3,$4,$5,$6)`, id, middleware.GetTenantID(c), req.Name, req.Description, raw, middleware.GetUserID(c))
	if err != nil {
		Error(c, 500, "create template failed")
		return
	}
	Audit(c, "template.create", "automation_template", id, nil)
	c.JSON(201, gin.H{"id": id})
}

func (h *AutomationHandler) ListCredentials(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	rows, err := database.Pool.Query(context.Background(), `SELECT id,name,kind,created_at,updated_at FROM workspace_credentials WHERE tenant_id=$1 ORDER BY name`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "query credentials failed")
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var id, name, kind string
		var created, updated interface{}
		if rows.Scan(&id, &name, &kind, &created, &updated) == nil {
			items = append(items, gin.H{"id": id, "name": name, "kind": kind, "created_at": created, "updated_at": updated})
		}
	}
	c.JSON(200, items)
}

func (h *AutomationHandler) ListAlerts(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	rows, err := database.Pool.Query(context.Background(), `SELECT id,severity,source,title,detail,status,created_at,resolved_at FROM ops_alerts WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 200`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "query alerts failed")
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var id, severity, source, title, status string
		var detail json.RawMessage
		var created, resolved interface{}
		if rows.Scan(&id, &severity, &source, &title, &detail, &status, &created, &resolved) == nil {
			items = append(items, gin.H{"id": id, "severity": severity, "source": source, "title": title, "detail": detail, "status": status, "created_at": created, "resolved_at": resolved})
		}
	}
	c.JSON(200, items)
}

func (h *AutomationHandler) UsageSummary(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	rows, err := database.Pool.Query(context.Background(), `SELECT metric,COALESCE(SUM(quantity),0) FROM usage_events WHERE tenant_id=$1 AND occurred_at>=date_trunc('month',NOW()) GROUP BY metric ORDER BY metric`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "query usage failed")
		return
	}
	defer rows.Close()
	usage := gin.H{}
	for rows.Next() {
		var metric string
		var quantity int64
		if rows.Scan(&metric, &quantity) == nil {
			usage[metric] = quantity
		}
	}
	c.JSON(200, gin.H{"period": "current_month", "usage": usage})
}
