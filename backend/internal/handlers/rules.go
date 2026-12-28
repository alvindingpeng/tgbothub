package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/planutil"
	"github.com/telegrambothub/backend/internal/ruleengine"
)

type RuleHandler struct{}

func NewRuleHandler() *RuleHandler {
	return &RuleHandler{}
}

// ListRules 获取规则列表
func (h *RuleHandler) ListRules(c *gin.Context) {
	userID := middleware.GetTenantID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT r.id, r.tenant_id, r.bot_id, r.chat_id, r.name, r.description,
		        r.trigger, r.conditions, r.actions, r.priority, r.enabled, r.created_at, r.updated_at, r.published_version, r.lifecycle_status,
		        EXISTS(SELECT 1 FROM automation_approvals a WHERE a.tenant_id=r.tenant_id AND a.rule_id=r.id AND a.status='pending')
		 FROM rules r
		 WHERE r.tenant_id = $1
		 ORDER BY r.priority DESC, r.created_at DESC`, userID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	type listedRule struct {
		ruleengine.Rule
		Pending bool `json:"has_pending"`
	}
	rules := make([]listedRule, 0)
	for rows.Next() {
		var r listedRule
		var triggerJSON, conditionsJSON, actionsJSON []byte
		if err := rows.Scan(&r.ID, &r.TenantID, &r.BotID, &r.ChatID,
			&r.Name, &r.Description,
			&triggerJSON, &conditionsJSON, &actionsJSON,
			&r.Priority, &r.Enabled, &r.CreatedAt, &r.UpdatedAt, &r.Version, &r.Lifecycle, &r.Pending); err != nil {
			Error(c, 500, "cannot read rule")
			return
		}
		json.Unmarshal(triggerJSON, &r.Trigger)
		json.Unmarshal(conditionsJSON, &r.Conditions)
		json.Unmarshal(actionsJSON, &r.Actions)
		rules = append(rules, r)
	}

	if rows.Err() != nil {
		Error(c, 500, "cannot list rules")
		return
	}
	c.JSON(http.StatusOK, rules)
}

// CreateRule 创建规则
func (h *RuleHandler) CreateRule(c *gin.Context) {
	ctx, tenant := c.Request.Context(), middleware.GetTenantID(c)
	if c.GetString("api_key_id") == "" && !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var d automationDefinition
	if c.ShouldBindJSON(&d) != nil || strings.TrimSpace(d.Name) == "" {
		Error(c, 400, "invalid rule")
		return
	}
	if d.Conditions == nil {
		d.Conditions = []ruleengine.Condition{}
	}
	if !AuthorizeRuleScope(c, tenant, d.BotID, d.ChatID) || !allowSkillBindings(c, d) {
		return
	}
	plan := planutil.EffectivePlanByTenant(ctx, database.Pool, tenant)
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		Error(c, 500, "draft unavailable")
		return
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT id FROM tenants WHERE id=$1 FOR NO KEY UPDATE", tenant); err != nil {
		Error(c, 500, "quota check failed")
		return
	}
	var limit, count int
	if err = tx.QueryRow(ctx, `SELECT COALESCE((SELECT feature_value::int FROM plan_features WHERE plan=$1 AND feature_key='max_automations'),5), (SELECT count(*) FROM rules WHERE tenant_id=$2)`, plan, tenant).Scan(&limit, &count); err != nil {
		Error(c, 500, "quota check failed")
		return
	}
	if limit >= 0 && count >= limit {
		Error(c, 402, "automation quota exceeded")
		return
	}
	id := uuid.NewString()
	_, err = tx.Exec(ctx, `INSERT INTO rules(id,tenant_id,bot_id,chat_id,name,description,trigger,conditions,actions,priority,enabled,lifecycle_status)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,false,'draft')`, id, tenant, d.BotID, d.ChatID, d.Name, d.Description, d.Trigger, d.Conditions, d.Actions, d.Priority)
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO automation_versions(tenant_id,rule_id,version,status,definition,created_by) VALUES($1,$2,1,'draft',$3,NULLIF($4,'')::uuid)`, tenant, id, d, middleware.GetUserID(c))
	}
	if err != nil || tx.Commit(ctx) != nil {
		Error(c, 500, "create draft failed")
		return
	}
	Audit(c, "automation.draft.create", "rule", id, gin.H{"version": 1})
	c.JSON(201, gin.H{"id": id, "version": 1, "enabled": false, "lifecycle_status": "draft", "definition": d})
}

// UpdateRule 更新规则
func (h *RuleHandler) UpdateRule(c *gin.Context) {
	tenant, id := middleware.GetTenantID(c), c.Param("id")
	if !AuthorizeWorkspace(c, PermissionEdit) || !AuthorizeRule(c, tenant, id) {
		return
	}
	var d automationDefinition
	if !loadRuleDefinition(c, &d, false) {
		return
	}
	// Legacy partial updates must create a reviewable version, not change the live projection.
	var fields map[string]json.RawMessage
	if c.ShouldBindJSON(&fields) != nil || len(fields) == 0 || fields["enabled"] != nil {
		Error(c, 400, "use the toggle endpoint for activation")
		return
	}
	// A supplied top-level field replaces its entire value, including nested maps.
	if fields["trigger"] != nil {
		d.Trigger = ruleengine.TriggerConfig{}
	}
	if fields["actions"] != nil {
		d.Actions = nil
	}
	if fields["conditions"] != nil {
		d.Conditions = nil
	}
	raw, _ := json.Marshal(fields)
	if json.Unmarshal(raw, &d) != nil || strings.TrimSpace(d.Name) == "" {
		Error(c, 400, "invalid definition")
		return
	}
	saveDraft(c, tenant, id, d, "Edited via rules API")
}

func loadRuleDefinition(c *gin.Context, d *automationDefinition, published bool) bool {
	var state string
	if err := database.Pool.QueryRow(c.Request.Context(), `SELECT name,coalesce(description,''),bot_id,chat_id,trigger,conditions,actions,priority,lifecycle_status FROM rules WHERE id=$1 AND tenant_id=$2`, c.Param("id"), middleware.GetTenantID(c)).Scan(&d.Name, &d.Description, &d.BotID, &d.ChatID, &d.Trigger, &d.Conditions, &d.Actions, &d.Priority, &state); err != nil {
		Error(c, 500, "cannot load rule")
		return false
	}
	if published && state != "published" {
		Error(c, 409, "publish draft before enabling")
		return false
	}
	return true
}

// DeleteRule 删除规则
func (h *RuleHandler) DeleteRule(c *gin.Context) {
	userID := middleware.GetTenantID(c)
	ruleID := c.Param("id")

	if !AuthorizeRule(c, userID, ruleID) {
		return
	}

	_, err := database.Pool.Exec(context.Background(),
		`DELETE FROM rules WHERE id = $1`, ruleID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "删除失败")
		return
	}

	OKMessage(c, "规则已删除")
}

// ToggleRule 启停已发布的规则
func (h *RuleHandler) ToggleRule(c *gin.Context) {
	userID := middleware.GetTenantID(c)
	ruleID := c.Param("id")

	var req struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	if !AuthorizeRule(c, userID, ruleID) {
		return
	}

	var d automationDefinition
	if *req.Enabled && (!loadRuleDefinition(c, &d, true) || !AuthorizeRuleScope(c, userID, d.BotID, d.ChatID) || !allowSkillBindings(c, d)) {
		return
	}
	_, err := database.Pool.Exec(context.Background(),
		`UPDATE rules SET enabled = $2, updated_at = NOW() WHERE id = $1 AND tenant_id=$3`,
		ruleID, *req.Enabled, userID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "操作失败")
		return
	}

	OKMessage(c, "ok")
}

// GetRuleLogs 获取规则执行日志
func (h *RuleHandler) GetRuleLogs(c *gin.Context) {
	userID := middleware.GetTenantID(c)
	ruleID := c.Param("id")

	if !AuthorizeRule(c, userID, ruleID) {
		return
	}

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, rule_id, bot_id, chat_id, user_id, username, trigger_type, matched, action_taken, detail, created_at
		 FROM rule_logs WHERE rule_id = $1
		 ORDER BY created_at DESC LIMIT 100`, ruleID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	type LogEntry struct {
		ID          int64     `json:"id"`
		RuleID      string    `json:"rule_id"`
		BotID       string    `json:"bot_id"`
		ChatID      int64     `json:"chat_id"`
		UserID      int64     `json:"user_id"`
		Username    string    `json:"username"`
		TriggerType string    `json:"trigger_type"`
		Matched     bool      `json:"matched"`
		ActionTaken string    `json:"action_taken"`
		Detail      string    `json:"detail"`
		CreatedAt   time.Time `json:"created_at"`
	}

	var logs []LogEntry
	for rows.Next() {
		var l LogEntry
		if err := rows.Scan(&l.ID, &l.RuleID, &l.BotID, &l.ChatID, &l.UserID, &l.Username,
			&l.TriggerType, &l.Matched, &l.ActionTaken, &l.Detail, &l.CreatedAt); err != nil {
			continue
		}
		logs = append(logs, l)
	}

	if logs == nil {
		logs = []LogEntry{}
	}
	c.JSON(http.StatusOK, logs)
}
