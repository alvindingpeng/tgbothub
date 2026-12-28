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
	"github.com/telegrambothub/backend/internal/ruleengine"
)

var credentialRef = regexp.MustCompile(`\{\{\s*credential\.([A-Za-z0-9_-]+)\s*\}\}`)

func analyzeAutomation(d automationDefinition) []gin.H {
	issues := make([]gin.H, 0)
	if d.Trigger.Type == ruleengine.TriggerScheduled {
		if d.BotID == nil || *d.BotID == "" || d.ChatID == nil || *d.ChatID == 0 {
			issues = append(issues, gin.H{"severity": "error", "code": "schedule_scope", "node_id": "trigger", "message": "Select a bot and target group"})
		}
		cfg := d.Trigger.Config
		mode, modeOK := cfg["mode"].(string)
		valid := len(d.Conditions) == 0 && (cfg["mode"] == nil || modeOK)
		switch mode {
		case "daily":
			at, _ := cfg["at"].(string)
			tz, zoneOK := cfg["tz"].(string)
			_, clockErr := time.Parse("15:04", at)
			_, zoneErr := time.LoadLocation(tz)
			valid = valid && len(at) == 5 && clockErr == nil && zoneErr == nil && (cfg["tz"] == nil || zoneOK)
		case "interval", "":
			s, _ := cfg["interval"].(string)
			duration, err := time.ParseDuration(s)
			valid = valid && err == nil && duration > 0
		default:
			valid = false
		}
		if !valid {
			issues = append(issues, gin.H{"severity": "error", "code": "invalid_schedule", "node_id": "trigger", "message": "Check the schedule, time zone and conditions"})
		}
	}
	if d.Trigger.Type == "" {
		issues = append(issues, gin.H{"severity": "error", "code": "missing_trigger", "node_id": "trigger"})
	} else if d.Trigger.Type != ruleengine.TriggerMessage && d.Trigger.Type != ruleengine.TriggerMemberJoin && d.Trigger.Type != ruleengine.TriggerMemberLeave && d.Trigger.Type != ruleengine.TriggerScheduled && ruleengine.SkillFor(d.Trigger.Type, ruleengine.SkillEvents) == "" {
		issues = append(issues, gin.H{"severity": "error", "code": "unknown_trigger", "node_id": "trigger"})
	}
	if len(d.Actions) == 0 && !strings.HasPrefix(d.Trigger.Type, "skill.") {
		issues = append(issues, gin.H{"severity": "error", "code": "empty_actions"})
	}
	for i, cond := range d.Conditions {
		if err := ruleengine.ValidateCondition(cond); err != nil {
			issues = append(issues, gin.H{"severity": "error", "code": "invalid_condition", "node_id": "condition-" + strconv.Itoa(i), "message": err.Error()})
		}
	}
	for _, issue := range ruleengine.ValidateActions(d.Actions) {
		issues = append(issues, gin.H{"severity": issue.Severity, "code": issue.Code, "node_id": issue.NodeID, "message": issue.Message})
	}
	for _, issue := range ruleengine.ValidateActionTemplates(d.Actions, d.Trigger.Type) {
		issues = append(issues, gin.H{"severity": issue.Severity, "code": issue.Code, "node_id": issue.NodeID, "message": issue.Message})
	}
	var scanCredentials func([]ruleengine.Action)
	scanCredentials = func(actions []ruleengine.Action) {
		for i, a := range actions {
			id := "action-" + strconv.Itoa(i)
			if v, ok := a.Config["node_id"].(string); ok && v != "" {
				id = v
			}
			raw, _ := json.Marshal(a.Config)
			for _, m := range credentialRef.FindAllStringSubmatch(string(raw), -1) {
				issues = append(issues, gin.H{"severity": "credential", "code": "credential_required", "node_id": id, "credential": m[1]})
			}
			if a.Branch != nil {
				scanCredentials(a.Branch.Then)
				scanCredentials(a.Branch.Else)
			} else if a.Type == "if" {
				then, _ := a.Config["then"].([]interface{})
				elseActions, _ := a.Config["else"].([]interface{})
				for _, list := range [][]interface{}{then, elseActions} {
					var nested []ruleengine.Action
					for _, item := range list {
						encoded, _ := json.Marshal(item)
						var action ruleengine.Action
						if json.Unmarshal(encoded, &action) == nil {
							nested = append(nested, action)
						}
					}
					scanCredentials(nested)
				}
			}
		}
	}
	scanCredentials(d.Actions)
	return issues
}

func skillIssues(c *gin.Context, d automationDefinition) []gin.H {
	engine := ruleengine.NewEngine(database.Pool, nil, nil)
	issues := []gin.H{}
	for _, issue := range engine.SkillIssues(c.Request.Context(), ruleengine.Rule{TenantID: middleware.GetTenantID(c), BotID: d.BotID, ChatID: d.ChatID, Trigger: d.Trigger, Actions: d.Actions}) {
		issues = append(issues, gin.H{"severity": issue.Severity, "code": issue.Code, "node_id": issue.NodeID, "message": issue.Message})
	}
	return issues
}

func allowSkillBindings(c *gin.Context, d automationDefinition) bool {
	issues := append(analyzeAutomation(d), skillIssues(c, d)...)
	for _, issue := range issues {
		if issue["severity"] == "error" {
			msg := issue["message"]
			if msg == nil || msg == "" {
				msg = issue["code"]
			}
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg, "issues": issues})
			return false
		}
	}
	return true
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
	issues := append(analyzeAutomation(req.Definition), skillIssues(c, req.Definition)...)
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
	matched, steps := simulationSteps(c.Request.Context(), middleware.GetTenantID(c), req.Definition, req.Event)
	status := "planned"
	if !matched {
		status = "not_matched"
	}
	for _, step := range steps {
		if step["status"] == "failed" {
			status = "failed"
			break
		}
	}
	issues := append(analyzeAutomation(req.Definition), skillIssues(c, req.Definition)...)
	for _, issue := range issues {
		if issue["severity"] == "error" {
			status = "failed"
			break
		}
	}
	c.JSON(http.StatusOK, gin.H{"run_id": runID, "status": status, "matched": matched, "dry_run": true, "steps": steps, "issues": issues})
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
