package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
	"github.com/telegrambothub/backend/internal/planutil"
	"github.com/telegrambothub/backend/internal/skills"
)

// InstanceHandler 命令多实例 CRUD (Request 4 方案A)
// 首个使用者: scheduled-messages / sched_send
type InstanceHandler struct {
	registry *skills.SkillRegistry
}

func NewInstanceHandler(registry *skills.SkillRegistry) *InstanceHandler {
	return &InstanceHandler{registry: registry}
}

// quotaFeatureKey 命令 → 会员配额 feature_key 映射
var quotaFeatureKey = map[string]string{
	"scheduled-messages/sched_send": "max_scheduled_messages",
}

// findCommandMeta 在注册中心查找命令元数据，要求 MultiInstance=true
func (h *InstanceHandler) findCommandMeta(skillID, command string) *skills.CommandMeta {
	for _, def := range h.registry.Definitions() {
		if def.ID != skillID {
			continue
		}
		for i := range def.Commands {
			if def.Commands[i].Name == command {
				return &def.Commands[i]
			}
		}
	}
	return nil
}

// planLimitFor 查询机器人所属用户的会员计划配额值（有效等级，含到期惰性降级）。找不到时返回 def。
func planLimitFor(botID, featureKey string, def int) int {
	plan := planutil.EffectivePlanByBot(context.Background(), database.Pool, botID)
	return planutil.FeatureInt(context.Background(), database.Pool, plan, featureKey, def)
}

// chatTimezone 读取该群组 scheduled-messages 技能配置中的 timezone（默认空 → Asia/Shanghai）
func chatTimezone(botID string, chatID int64) string {
	var configJSON string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		  WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'scheduled-messages'`,
		botID, chatID).Scan(&configJSON)
	if err != nil {
		return ""
	}
	var cfg map[string]interface{}
	if json.Unmarshal([]byte(configJSON), &cfg) != nil {
		return ""
	}
	if tz, ok := cfg["timezone"].(string); ok {
		return tz
	}
	return ""
}

// computeNextRun 针对定时类命令计算 next_run；非定时类返回 0。
func computeNextRun(skillID, command string, config map[string]interface{}, botID string, chatID int64) (int64, bool) {
	if skillID != "scheduled-messages" || command != "sched_send" {
		return 0, true
	}
	timeType, _ := config["time_type"].(string)
	timeValue, _ := config["time_value"].(string)
	if timeType == "" || timeValue == "" {
		return 0, false
	}
	nextRun := skills.CalcScheduleNextRun(timeType, timeValue, chatTimezone(botID, chatID))
	if nextRun == 0 {
		return 0, false
	}
	return nextRun, true
}

// validateParams 按命令 Params schema 校验必填项
func validateParams(meta *skills.CommandMeta, config map[string]interface{}) string {
	for _, p := range meta.Params {
		if !p.Required {
			continue
		}
		v, ok := config[p.Key]
		if !ok {
			return "缺少必填参数: " + p.Label
		}
		if s, isStr := v.(string); isStr && strings.TrimSpace(s) == "" {
			return "参数不能为空: " + p.Label
		}
	}
	return ""
}

func (h *InstanceHandler) invalidateCache(skillID, botID string, chatID int64) {
	if skillID == "scheduled-messages" {
		skills.InvalidateScheduleCache(database.Redis, botID, chatID)
	}
}

// GetInstances 列出实例
// GET /bots/:id/chats/:chatId/command-instances?skill_id=&command=
func (h *InstanceHandler) GetInstances(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatID, err := strconv.ParseInt(c.Param("chatId"), 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return
	}
	if !AuthorizeChat(c, userID, botID, chatID) {
		return
	}

	query := `SELECT id, bot_id, chat_id, skill_id, command, config, next_run, enabled, created_at, updated_at
	            FROM command_instances WHERE bot_id = $1 AND chat_id = $2`
	args := []interface{}{botID, chatID}
	if skillID := c.Query("skill_id"); skillID != "" {
		args = append(args, skillID)
		query += " AND skill_id = $" + strconv.Itoa(len(args))
	}
	if command := c.Query("command"); command != "" {
		args = append(args, command)
		query += " AND command = $" + strconv.Itoa(len(args))
	}
	query += " ORDER BY created_at"

	rows, err := database.Pool.Query(context.Background(), query, args...)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	instances := []models.CommandInstance{}
	for rows.Next() {
		var inst models.CommandInstance
		var configJSON string
		if err := rows.Scan(&inst.ID, &inst.BotID, &inst.ChatID, &inst.SkillID, &inst.Command,
			&configJSON, &inst.NextRun, &inst.Enabled, &inst.CreatedAt, &inst.UpdatedAt); err != nil {
			continue
		}
		_ = json.Unmarshal([]byte(configJSON), &inst.Config)
		instances = append(instances, inst)
	}
	OK(c, instances)
}

type instanceCreateRequest struct {
	SkillID string                 `json:"skill_id" binding:"required"`
	Command string                 `json:"command" binding:"required"`
	Config  map[string]interface{} `json:"config" binding:"required"`
}

// CreateInstance 新建实例
// POST /bots/:id/chats/:chatId/command-instances
func (h *InstanceHandler) CreateInstance(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatID, err := strconv.ParseInt(c.Param("chatId"), 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return
	}
	if !AuthorizeChat(c, userID, botID, chatID) {
		return
	}

	var req instanceCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "请求参数无效")
		return
	}

	meta := h.findCommandMeta(req.SkillID, req.Command)
	if meta == nil {
		Error(c, http.StatusNotFound, "命令不存在")
		return
	}
	if !meta.MultiInstance {
		Error(c, http.StatusBadRequest, "该命令不支持多实例配置")
		return
	}
	if msg := validateParams(meta, req.Config); msg != "" {
		Error(c, http.StatusBadRequest, msg)
		return
	}

	// 会员配额检查
	if featureKey, ok := quotaFeatureKey[req.SkillID+"/"+req.Command]; ok {
		limit := planLimitFor(botID, featureKey, 0)
		if limit == 0 {
			Error(c, http.StatusForbidden, "当前会员计划不支持此功能，请升级")
			return
		}
		if limit > 0 {
			var count int
			_ = database.Pool.QueryRow(context.Background(),
				`SELECT COUNT(*) FROM command_instances
				  WHERE bot_id = $1 AND chat_id = $2 AND skill_id = $3 AND command = $4`,
				botID, chatID, req.SkillID, req.Command).Scan(&count)
			if count >= limit {
				Errorf(c, http.StatusForbidden, "已达当前计划上限 (%d 条)，请删除旧配置或升级", limit)
				return
			}
		}
	}

	nextRun, ok := computeNextRun(req.SkillID, req.Command, req.Config, botID, chatID)
	if !ok {
		Error(c, http.StatusBadRequest, "时间参数无效 (time_type: once/daily/weekly/hourly/minutely; time_value 格式见字段提示)")
		return
	}

	configJSON, err := json.Marshal(req.Config)
	if err != nil {
		Error(c, http.StatusBadRequest, "配置序列化失败")
		return
	}

	id := "inst_" + uuid.NewString()
	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO command_instances (id, bot_id, chat_id, skill_id, command, config, next_run, enabled)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE)`,
		id, botID, chatID, req.SkillID, req.Command, string(configJSON), nextRun)
	if err != nil {
		Error(c, http.StatusInternalServerError, "创建失败")
		return
	}

	h.invalidateCache(req.SkillID, botID, chatID)
	OK(c, gin.H{"id": id, "next_run": nextRun})
}

type instanceUpdateRequest struct {
	Config  map[string]interface{} `json:"config"`
	Enabled *bool                  `json:"enabled"`
}

// UpdateInstance 更新实例配置/启用状态
// PUT /bots/:id/chats/:chatId/command-instances/:instanceId
func (h *InstanceHandler) UpdateInstance(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatID, err := strconv.ParseInt(c.Param("chatId"), 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return
	}
	if !AuthorizeChat(c, userID, botID, chatID) {
		return
	}
	instanceID := c.Param("instanceId")

	var skillID, command string
	err = database.Pool.QueryRow(context.Background(),
		`SELECT skill_id, command FROM command_instances
		  WHERE id = $1 AND bot_id = $2 AND chat_id = $3`,
		instanceID, botID, chatID).Scan(&skillID, &command)
	if err != nil {
		Error(c, http.StatusNotFound, "实例不存在")
		return
	}

	var req instanceUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "请求参数无效")
		return
	}

	if req.Config != nil {
		meta := h.findCommandMeta(skillID, command)
		if meta != nil {
			if msg := validateParams(meta, req.Config); msg != "" {
				Error(c, http.StatusBadRequest, msg)
				return
			}
		}
		nextRun, ok := computeNextRun(skillID, command, req.Config, botID, chatID)
		if !ok {
			Error(c, http.StatusBadRequest, "时间参数无效")
			return
		}
		configJSON, err := json.Marshal(req.Config)
		if err != nil {
			Error(c, http.StatusBadRequest, "配置序列化失败")
			return
		}
		if _, err := database.Pool.Exec(context.Background(),
			`UPDATE command_instances SET config = $1, next_run = $2, updated_at = NOW()
			  WHERE id = $3`, string(configJSON), nextRun, instanceID); err != nil {
			Error(c, http.StatusInternalServerError, "更新失败")
			return
		}
	}

	if req.Enabled != nil {
		if _, err := database.Pool.Exec(context.Background(),
			`UPDATE command_instances SET enabled = $1, updated_at = NOW() WHERE id = $2`,
			*req.Enabled, instanceID); err != nil {
			Error(c, http.StatusInternalServerError, "更新失败")
			return
		}
	}

	h.invalidateCache(skillID, botID, chatID)
	OKMessage(c, "已更新")
}

// DeleteInstance 删除实例
// DELETE /bots/:id/chats/:chatId/command-instances/:instanceId
func (h *InstanceHandler) DeleteInstance(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatID, err := strconv.ParseInt(c.Param("chatId"), 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return
	}
	if !AuthorizeChat(c, userID, botID, chatID) {
		return
	}
	instanceID := c.Param("instanceId")

	var skillID string
	err = database.Pool.QueryRow(context.Background(),
		`SELECT skill_id FROM command_instances
		  WHERE id = $1 AND bot_id = $2 AND chat_id = $3`,
		instanceID, botID, chatID).Scan(&skillID)
	if err != nil {
		Error(c, http.StatusNotFound, "实例不存在")
		return
	}

	if _, err := database.Pool.Exec(context.Background(),
		`DELETE FROM command_instances WHERE id = $1`, instanceID); err != nil {
		Error(c, http.StatusInternalServerError, "删除失败")
		return
	}

	h.invalidateCache(skillID, botID, chatID)
	OKMessage(c, "已删除")
}
