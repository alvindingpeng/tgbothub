package handlers

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

var credentialRef = regexp.MustCompile(`\{\{\s*credential\.([A-Za-z0-9_-]+)\s*\}\}`)

func analyzeAutomation(d automationDefinition) []gin.H {
	issues := make([]gin.H, 0)
	if d.Trigger.Type == "" {
		issues = append(issues, gin.H{"severity": "error", "code": "missing_trigger", "node_id": "trigger"})
	}
	if len(d.Actions) == 0 {
		issues = append(issues, gin.H{"severity": "error", "code": "empty_actions"})
	}
	for i, a := range d.Actions {
		id := "action-" + strconv.Itoa(i)
		if v, ok := a.Config["node_id"].(string); ok && v != "" {
			id = v
		}
		if strings.TrimSpace(a.Type) == "" {
			issues = append(issues, gin.H{"severity": "error", "code": "missing_action_type", "node_id": id})
		}
		if a.Type == "call_subflow" {
			version, _ := a.Config["version"].(float64)
			name, _ := a.Config["subflow_name"].(string)
			subflowID, _ := a.Config["subflow_id"].(string)
			if version <= 0 {
				issues = append(issues, gin.H{"severity": "error", "code": "subflow_version_required", "node_id": id})
			}
			if strings.TrimSpace(name) == "" && strings.TrimSpace(subflowID) == "" {
				issues = append(issues, gin.H{"severity": "error", "code": "subflow_reference_required", "node_id": id})
			}
		}
		if a.Type == "if" {
			then, _ := a.Config["then"].([]interface{})
			els, _ := a.Config["else"].([]interface{})
			if len(then) == 0 || len(els) == 0 {
				issues = append(issues, gin.H{"severity": "warning", "code": "empty_branch", "node_id": id})
			}
		}
		raw, _ := json.Marshal(a.Config)
		for _, m := range credentialRef.FindAllStringSubmatch(string(raw), -1) {
			issues = append(issues, gin.H{"severity": "credential", "code": "credential_required", "node_id": id, "credential": m[1]})
		}
	}
	return issues
}

func (h *AutomationHandler) Analyze(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var req struct {
		Definition    automationDefinition `json:"definition"`
		SchemaVersion int                  `json:"schema_version"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid definition")
		return
	}
	issues := analyzeAutomation(req.Definition)
	missing := make(map[string]bool)
	for _, x := range issues {
		if x["code"] == "credential_required" {
			name := x["credential"].(string)
			var exists bool
			_ = database.Pool.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM workspace_credentials WHERE tenant_id=$1 AND name=$2)`, middleware.GetTenantID(c), name).Scan(&exists)
			if !exists {
				missing[name] = true
			}
		}
	}
	c.JSON(200, gin.H{"schema_version": 2, "compatible": req.SchemaVersion <= 2, "issues": issues, "missing_credentials": missing})
}

func (h *AutomationHandler) Simulate(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var req struct {
		Definition automationDefinition   `json:"definition"`
		Event      map[string]interface{} `json:"event"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid simulation")
		return
	}
	runID := uuid.NewString()
	steps := make([]gin.H, 0, len(req.Definition.Actions))
	for i, a := range req.Definition.Actions {
		start := time.Now()
		nodeID := "action-" + strconv.Itoa(i)
		if v, ok := a.Config["node_id"].(string); ok && v != "" {
			nodeID = v
		}
		output := gin.H{"dry_run": true, "would_execute": a.Type}
		steps = append(steps, gin.H{"position": i, "node_id": nodeID, "action_type": a.Type, "status": "succeeded", "input": req.Event, "output": output, "duration_ms": time.Since(start).Milliseconds()})
	}
	c.JSON(http.StatusOK, gin.H{"run_id": runID, "status": "succeeded", "dry_run": true, "steps": steps, "issues": analyzeAutomation(req.Definition)})
}

func (h *AutomationHandler) InstantiateTemplate(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var req struct {
		Parameters map[string]string `json:"parameters"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid parameters")
		return
	}
	var raw []byte
	if database.Pool.QueryRow(c.Request.Context(), `SELECT definition FROM automation_templates WHERE id=$1 AND (tenant_id=$2 OR visibility='public')`, c.Param("id"), middleware.GetTenantID(c)).Scan(&raw) != nil {
		Error(c, 404, "template not found")
		return
	}
	text := string(raw)
	for k, v := range req.Parameters {
		text = strings.ReplaceAll(text, "{{param."+k+"}}", v)
	}
	var out interface{}
	if json.Unmarshal([]byte(text), &out) != nil {
		Error(c, 422, "instantiated template is invalid")
		return
	}
	c.JSON(200, gin.H{"definition": out, "schema_version": 2})
}
