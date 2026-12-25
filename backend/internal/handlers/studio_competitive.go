package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/ruleengine"
)

var sensitiveEventKey = regexp.MustCompile(`(?i)(token|secret|password|authorization|api[_-]?key|phone|email|first_name|last_name|username)`)
var identityEventKey = regexp.MustCompile(`(?i)^(user_id|chat_id|sender_id)$`)

func sanitizeEventValue(key string, value interface{}) interface{} {
	if sensitiveEventKey.MatchString(key) {
		return "[REDACTED]"
	}
	if identityEventKey.MatchString(key) {
		sum := sha256.Sum256([]byte(strings.TrimSpace(toString(value))))
		return "anon-" + hex.EncodeToString(sum[:6])
	}
	switch typed := value.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(typed))
		for k, v := range typed {
			out[k] = sanitizeEventValue(k, v)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(typed))
		for i, v := range typed {
			out[i] = sanitizeEventValue(key, v)
		}
		return out
	default:
		return value
	}
}

func toString(v interface{}) string { return fmt.Sprint(v) }

func simulationSteps(ctx context.Context, tenantID string, d automationDefinition, event map[string]interface{}) (bool, []gin.H) {
	matched, planned := ruleengine.NewEngine(database.Pool, database.Redis, nil).PlanRule(ctx, ruleengine.Rule{
		TenantID: tenantID, BotID: d.BotID, ChatID: d.ChatID, Enabled: true, Trigger: d.Trigger, Conditions: d.Conditions, Actions: d.Actions,
	}, event)
	steps := make([]gin.H, 0, len(planned))
	for _, step := range planned {
		steps = append(steps, gin.H{
			"position": step.Position, "node_id": step.NodeID, "action_type": step.ActionType,
			"status": step.Status, "input": step.Input, "output": step.Output, "error": step.Error, "duration_ms": 0,
		})
	}
	return matched, steps
}

func (h *AutomationHandler) CreateSubflow(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionPublish) {
		return
	}
	var req struct {
		Name         string                 `json:"name"`
		Description  string                 `json:"description"`
		InputSchema  map[string]interface{} `json:"input_schema"`
		OutputSchema map[string]interface{} `json:"output_schema"`
		Actions      []ruleengine.Action    `json:"actions"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Name) == "" || len(req.Actions) == 0 {
		Error(c, 400, "name and actions are required")
		return
	}
	tenantID := middleware.GetTenantID(c)
	raw, _ := json.Marshal(req.Actions)
	sum := sha256.Sum256(raw)
	checksum := hex.EncodeToString(sum[:])
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, 500, "cannot create subflow")
		return
	}
	defer tx.Rollback(c.Request.Context())
	var version int
	if _, err = tx.Exec(c.Request.Context(), `SELECT pg_advisory_xact_lock(hashtext($1))`, tenantID+":"+strings.TrimSpace(req.Name)); err != nil {
		Error(c, 500, "cannot lock subflow")
		return
	}
	if err = tx.QueryRow(c.Request.Context(), `SELECT COALESCE(MAX(version),0)+1 FROM automation_subflows WHERE tenant_id=$1 AND name=$2`, tenantID, strings.TrimSpace(req.Name)).Scan(&version); err != nil {
		Error(c, 500, "cannot version subflow")
		return
	}
	_, _ = tx.Exec(c.Request.Context(), `UPDATE automation_subflows SET status='superseded' WHERE tenant_id=$1 AND name=$2 AND status='published'`, tenantID, strings.TrimSpace(req.Name))
	var id string
	err = tx.QueryRow(c.Request.Context(), `INSERT INTO automation_subflows(tenant_id,name,description,version,input_schema,output_schema,actions,checksum,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, tenantID, strings.TrimSpace(req.Name), req.Description, version, req.InputSchema, req.OutputSchema, raw, checksum, middleware.GetUserID(c)).Scan(&id)
	if err != nil || tx.Commit(c.Request.Context()) != nil {
		Error(c, 500, "cannot publish subflow")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "name": req.Name, "version": version, "checksum": checksum, "status": "published"})
}

func (h *AutomationHandler) ListSubflows(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT id,name,description,version,input_schema,output_schema,actions,checksum,status,created_at FROM automation_subflows WHERE tenant_id=$1 ORDER BY name,version DESC`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "cannot list subflows")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, name, description, checksum, status string
		var version int
		var input, output, actions []byte
		var created time.Time
		if rows.Scan(&id, &name, &description, &version, &input, &output, &actions, &checksum, &status, &created) == nil {
			var i, o, a interface{}
			_ = json.Unmarshal(input, &i)
			_ = json.Unmarshal(output, &o)
			_ = json.Unmarshal(actions, &a)
			out = append(out, gin.H{"id": id, "name": name, "description": description, "version": version, "input_schema": i, "output_schema": o, "actions": a, "checksum": checksum, "status": status, "created_at": created})
		}
	}
	c.JSON(200, out)
}

func (h *AutomationHandler) CreateEventSample(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var req struct {
		Name      string                 `json:"name"`
		EventType string                 `json:"event_type"`
		RuleID    *string                `json:"rule_id"`
		Payload   map[string]interface{} `json:"payload"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Name) == "" || req.Payload == nil {
		Error(c, 400, "name and payload are required")
		return
	}
	if req.EventType == "" {
		req.EventType = "message"
	}
	clean := sanitizeEventValue("", req.Payload)
	var id string
	err := database.Pool.QueryRow(c.Request.Context(), `INSERT INTO automation_event_samples(tenant_id,rule_id,name,event_type,payload,created_by) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, middleware.GetTenantID(c), req.RuleID, strings.TrimSpace(req.Name), req.EventType, clean, middleware.GetUserID(c)).Scan(&id)
	if err != nil {
		Error(c, 500, "cannot save event sample")
		return
	}
	c.JSON(201, gin.H{"id": id, "name": req.Name, "event_type": req.EventType, "payload": clean})
}

func (h *AutomationHandler) ListEventSamples(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT id,name,event_type,payload,created_at FROM automation_event_samples WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 100`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, 500, "cannot list event samples")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, n, t string
		var raw []byte
		var created time.Time
		if rows.Scan(&id, &n, &t, &raw, &created) == nil {
			var p interface{}
			_ = json.Unmarshal(raw, &p)
			out = append(out, gin.H{"id": id, "name": n, "event_type": t, "payload": p, "created_at": created})
		}
	}
	c.JSON(200, out)
}

type debugSession struct {
	ID          string                 `json:"id"`
	Definition  automationDefinition   `json:"definition"`
	Event       map[string]interface{} `json:"event"`
	Breakpoints []string               `json:"breakpoints"`
	Steps       []gin.H                `json:"steps"`
	Cursor      int                    `json:"cursor"`
	Status      string                 `json:"status"`
}

func (h *AutomationHandler) CreateDebugSession(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var req struct {
		Definition  automationDefinition   `json:"definition"`
		Event       map[string]interface{} `json:"event"`
		Breakpoints []string               `json:"breakpoints"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid debug session")
		return
	}
	id := uuid.NewString()
	_, err := database.Pool.Exec(c.Request.Context(), `INSERT INTO automation_debug_sessions(id,tenant_id,definition,event,breakpoints,created_by) VALUES($1,$2,$3,$4,$5,$6)`, id, middleware.GetTenantID(c), req.Definition, req.Event, req.Breakpoints, middleware.GetUserID(c))
	if err != nil {
		Error(c, 500, "cannot create debug session")
		return
	}
	c.JSON(201, gin.H{"id": id, "cursor": 0, "status": "paused", "steps": []interface{}{}})
}

func loadDebugSession(c *gin.Context) (debugSession, error) {
	var s debugSession
	var d, e, b, steps []byte
	err := database.Pool.QueryRow(c.Request.Context(), `SELECT id,definition,event,breakpoints,steps,cursor,status FROM automation_debug_sessions WHERE id=$1 AND tenant_id=$2 AND expires_at>NOW()`, c.Param("id"), middleware.GetTenantID(c)).Scan(&s.ID, &d, &e, &b, &steps, &s.Cursor, &s.Status)
	if err == nil {
		_ = json.Unmarshal(d, &s.Definition)
		_ = json.Unmarshal(e, &s.Event)
		_ = json.Unmarshal(b, &s.Breakpoints)
		_ = json.Unmarshal(steps, &s.Steps)
	}
	return s, err
}

func persistDebug(c *gin.Context, s debugSession) error {
	_, err := database.Pool.Exec(c.Request.Context(), `UPDATE automation_debug_sessions SET cursor=$1,status=$2,steps=$3 WHERE id=$4 AND tenant_id=$5`, s.Cursor, s.Status, s.Steps, s.ID, middleware.GetTenantID(c))
	return err
}

func advanceDebug(ctx context.Context, tenantID string, s *debugSession, stopAtBreakpoint bool) {
	_, all := simulationSteps(ctx, tenantID, s.Definition, s.Event)
	bp := map[string]bool{}
	for _, v := range s.Breakpoints {
		bp[v] = true
	}
	for s.Cursor < len(all) {
		step := all[s.Cursor]
		if stopAtBreakpoint && bp[toString(step["node_id"])] && len(s.Steps) > 0 {
			return
		}
		s.Steps = append(s.Steps, step)
		s.Cursor++
		if s.Cursor >= len(all) {
			s.Status = "completed"
			return
		}
		if !stopAtBreakpoint {
			return
		}
	}
	s.Status = "completed"
}

func (h *AutomationHandler) StepDebugSession(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	s, err := loadDebugSession(c)
	if err != nil {
		Error(c, 404, "debug session not found")
		return
	}
	advanceDebug(c.Request.Context(), middleware.GetTenantID(c), &s, false)
	if persistDebug(c, s) != nil {
		Error(c, 500, "cannot update debug session")
		return
	}
	c.JSON(200, s)
}
func (h *AutomationHandler) ContinueDebugSession(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	s, err := loadDebugSession(c)
	if err != nil {
		Error(c, 404, "debug session not found")
		return
	}
	advanceDebug(c.Request.Context(), middleware.GetTenantID(c), &s, true)
	if persistDebug(c, s) != nil {
		Error(c, 500, "cannot update debug session")
		return
	}
	c.JSON(200, s)
}

func (h *AutomationHandler) Regression(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var req struct {
		Baseline  automationDefinition `json:"baseline"`
		Candidate automationDefinition `json:"candidate"`
		SampleIDs []string             `json:"sample_ids"`
	}
	if c.ShouldBindJSON(&req) != nil || len(req.SampleIDs) == 0 {
		Error(c, 400, "baseline, candidate and sample_ids are required")
		return
	}
	results := make([]gin.H, 0, len(req.SampleIDs))
	changed, failed := 0, 0
	for _, id := range req.SampleIDs {
		var raw []byte
		var eventType string
		if database.Pool.QueryRow(c.Request.Context(), `SELECT payload,event_type FROM automation_event_samples WHERE id=$1 AND tenant_id=$2`, id, middleware.GetTenantID(c)).Scan(&raw, &eventType) != nil {
			Error(c, 422, "event sample unavailable")
			return
		}
		var event map[string]interface{}
		if json.Unmarshal(raw, &event) != nil || event == nil {
			Error(c, 422, "invalid event sample")
			return
		}
		event["event_type"] = eventType
		_, a := simulationSteps(c.Request.Context(), middleware.GetTenantID(c), req.Baseline, event)
		_, b := simulationSteps(c.Request.Context(), middleware.GetTenantID(c), req.Candidate, event)
		for _, step := range b {
			if step["status"] == "failed" {
				failed++
				break
			}
		}
		aj, _ := json.Marshal(a)
		bj, _ := json.Marshal(b)
		same := string(aj) == string(bj)
		if !same {
			changed++
		}
		results = append(results, gin.H{"sample_id": id, "same": same, "baseline_steps": a, "candidate_steps": b})
	}
	result := gin.H{"total": len(results), "changed": changed, "failed": failed, "passed": changed == 0 && failed == 0, "samples": results}
	var id string
	if err := database.Pool.QueryRow(c.Request.Context(), `INSERT INTO automation_regression_runs(tenant_id,baseline,candidate,sample_ids,result,created_by) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, middleware.GetTenantID(c), req.Baseline, req.Candidate, req.SampleIDs, result, middleware.GetUserID(c)).Scan(&id); err != nil {
		Error(c, 500, "cannot save regression")
		return
	}
	result["id"] = id
	c.JSON(200, result)
}

func (h *AutomationHandler) StudioAssist(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var req struct {
		Mode       string               `json:"mode"`
		Prompt     string               `json:"prompt"`
		Definition automationDefinition `json:"definition"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid assistant request")
		return
	}
	mode := strings.ToLower(req.Mode)
	out := gin.H{"provider": "local-safe-assistant", "requires_review": true, "publish_allowed": false}
	switch mode {
	case "diagnose":
		out["issues"] = append(analyzeAutomation(req.Definition), skillIssues(c, req.Definition)...)
		out["suggestions"] = []string{"Resolve errors before publishing", "Run saved event samples as regression tests"}
	case "tests":
		out["samples"] = []gin.H{{"name": "typical-message", "event_type": "message", "payload": gin.H{"text": "preview", "user_id": 1, "chat_id": 1}}, {"name": "empty-message", "event_type": "message", "payload": gin.H{"text": "", "user_id": 2, "chat_id": 1}}}
	default:
		text := strings.TrimSpace(req.Prompt)
		action := "reply"
		config := map[string]interface{}{"text": "Automated response"}
		if strings.Contains(strings.ToLower(text), "webhook") {
			action = "webhook"
			config = map[string]interface{}{"url": "https://example.invalid/webhook", "method": "POST"}
		}
		out["draft"] = gin.H{"name": "Assistant draft", "description": text, "trigger": gin.H{"type": "message", "config": gin.H{}}, "conditions": []interface{}{}, "actions": []gin.H{{"type": action, "config": config}}, "priority": 0}
		out["warnings"] = []string{"Draft only: review credentials, permissions and sample regressions before publishing"}
	}
	c.JSON(200, out)
}
