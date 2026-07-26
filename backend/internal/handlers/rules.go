package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/ruleengine"
)

type RuleHandler struct{}

func NewRuleHandler() *RuleHandler {
	return &RuleHandler{}
}

// ListRules 获取规则列表
func (h *RuleHandler) ListRules(c *gin.Context) {
	userID := middleware.GetUserID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT r.id, r.tenant_id, r.bot_id, r.chat_id, r.name, r.description,
		        r.trigger, r.conditions, r.actions, r.priority, r.enabled, r.created_at, r.updated_at
		 FROM rules r
		 WHERE r.tenant_id = $1
		 ORDER BY r.priority DESC, r.created_at DESC`, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}
	defer rows.Close()

	var rules []ruleengine.Rule
	for rows.Next() {
		var r ruleengine.Rule
		var triggerJSON, conditionsJSON, actionsJSON []byte
		if err := rows.Scan(&r.ID, &r.TenantID, &r.BotID, &r.ChatID,
			&r.Name, &r.Description,
			&triggerJSON, &conditionsJSON, &actionsJSON,
			&r.Priority, &r.Enabled, &r.CreatedAt, &r.UpdatedAt); err != nil {
			continue
		}
		json.Unmarshal(triggerJSON, &r.Trigger)
		json.Unmarshal(conditionsJSON, &r.Conditions)
		json.Unmarshal(actionsJSON, &r.Actions)
		rules = append(rules, r)
	}

	if rules == nil {
		rules = []ruleengine.Rule{}
	}
	c.JSON(http.StatusOK, rules)
}

// CreateRule 创建规则
func (h *RuleHandler) CreateRule(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		Name        string                 `json:"name" binding:"required"`
		Description string                 `json:"description"`
		BotID       *string                `json:"bot_id"`
		ChatID      *int64                 `json:"chat_id"`
		Trigger     ruleengine.TriggerConfig `json:"trigger" binding:"required"`
		Conditions  []ruleengine.Condition   `json:"conditions"`
		Actions     []ruleengine.Action      `json:"actions" binding:"required"`
		Priority    int                    `json:"priority"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效: " + err.Error()})
		return
	}

	if req.Conditions == nil {
		req.Conditions = []ruleengine.Condition{}
	}
	if req.Actions == nil {
		req.Actions = []ruleengine.Action{}
	}

	triggerJSON, _ := json.Marshal(req.Trigger)
	conditionsJSON, _ := json.Marshal(req.Conditions)
	actionsJSON, _ := json.Marshal(req.Actions)

	id := uuid.New().String()
	now := time.Now()

	_, err := database.Pool.Exec(context.Background(),
		`INSERT INTO rules (id, tenant_id, bot_id, chat_id, name, description, trigger, conditions, actions, priority, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)`,
		id, userID, req.BotID, req.ChatID, req.Name, req.Description,
		triggerJSON, conditionsJSON, actionsJSON, req.Priority, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, ruleengine.Rule{
		ID:          id,
		TenantID:    userID,
		BotID:       req.BotID,
		ChatID:      req.ChatID,
		Name:        req.Name,
		Description: req.Description,
		Trigger:     req.Trigger,
		Conditions:  req.Conditions,
		Actions:     req.Actions,
		Priority:    req.Priority,
		Enabled:     true,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
}

// UpdateRule 更新规则
func (h *RuleHandler) UpdateRule(c *gin.Context) {
	userID := middleware.GetUserID(c)
	ruleID := c.Param("id")

	var req struct {
		Name        *string                 `json:"name"`
		Description *string                 `json:"description"`
		Trigger     *ruleengine.TriggerConfig `json:"trigger"`
		Conditions  *[]ruleengine.Condition   `json:"conditions"`
		Actions     *[]ruleengine.Action      `json:"actions"`
		Priority    *int                    `json:"priority"`
		Enabled     *bool                   `json:"enabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	// 验证所有权
	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM rules WHERE id = $1`, ruleID).Scan(&ownerID)
	if err != nil || ownerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	// 构建动态 UPDATE 语句
	setClauses := []string{}
	args := []interface{}{ruleID}
	argIdx := 2

	if req.Name != nil {
		setClauses = append(setClauses, fmt.Sprintf("name = $%d", argIdx))
		args = append(args, *req.Name)
		argIdx++
	}
	if req.Description != nil {
		setClauses = append(setClauses, fmt.Sprintf("description = $%d", argIdx))
		args = append(args, *req.Description)
		argIdx++
	}
	if req.Trigger != nil {
		triggerJSON, err := json.Marshal(req.Trigger)
		if err == nil {
			setClauses = append(setClauses, fmt.Sprintf("trigger = $%d::jsonb", argIdx))
			args = append(args, triggerJSON)
			argIdx++
		}
	}
	if req.Conditions != nil {
		conditionsJSON, err := json.Marshal(req.Conditions)
		if err == nil {
			setClauses = append(setClauses, fmt.Sprintf("conditions = $%d::jsonb", argIdx))
			args = append(args, conditionsJSON)
			argIdx++
		}
	}
	if req.Actions != nil {
		actionsJSON, err := json.Marshal(req.Actions)
		if err == nil {
			setClauses = append(setClauses, fmt.Sprintf("actions = $%d::jsonb", argIdx))
			args = append(args, actionsJSON)
			argIdx++
		}
	}
	if req.Priority != nil {
		setClauses = append(setClauses, fmt.Sprintf("priority = $%d", argIdx))
		args = append(args, *req.Priority)
		argIdx++
	}
	if req.Enabled != nil {
		setClauses = append(setClauses, fmt.Sprintf("enabled = $%d", argIdx))
		args = append(args, *req.Enabled)
		argIdx++
	}

	if len(setClauses) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "没有提供要更新的字段"})
		return
	}

	query := fmt.Sprintf("UPDATE rules SET %s, updated_at = NOW() WHERE id = $1", strings.Join(setClauses, ", "))
	_, err = database.Pool.Exec(context.Background(), query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "规则已更新"})
}

// DeleteRule 删除规则
func (h *RuleHandler) DeleteRule(c *gin.Context) {
	userID := middleware.GetUserID(c)
	ruleID := c.Param("id")

	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM rules WHERE id = $1`, ruleID).Scan(&ownerID)
	if err != nil || ownerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	_, err = database.Pool.Exec(context.Background(),
		`DELETE FROM rules WHERE id = $1`, ruleID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "规则已删除"})
}

// ToggleRule 开���规则
func (h *RuleHandler) ToggleRule(c *gin.Context) {
	userID := middleware.GetUserID(c)
	ruleID := c.Param("id")

	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM rules WHERE id = $1`, ruleID).Scan(&ownerID)
	if err != nil || ownerID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	_, err = database.Pool.Exec(context.Background(),
		`UPDATE rules SET enabled = $2, updated_at = NOW() WHERE id = $1`,
		ruleID, req.Enabled)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}

// GetRuleLogs 获取规则执行日志
func (h *RuleHandler) GetRuleLogs(c *gin.Context) {
	ruleID := c.Param("id")

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, rule_id, bot_id, chat_id, user_id, username, trigger_type, matched, action_taken, detail, created_at
		 FROM rule_logs WHERE rule_id = $1
		 ORDER BY created_at DESC LIMIT 100`, ruleID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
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
