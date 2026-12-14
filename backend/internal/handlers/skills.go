package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
	"github.com/telegrambothub/backend/internal/planutil"
	"github.com/telegrambothub/backend/internal/skills"
)

type SkillHandler struct {
	registry *skills.SkillRegistry
}

func NewSkillHandler(registry *skills.SkillRegistry) *SkillHandler {
	return &SkillHandler{registry: registry}
}

// ListDefinitions 获取技能商店中所有可用技能定义
func (h *SkillHandler) ListDefinitions(c *gin.Context) {
	defs := skills.ApplyCommandOverrides(context.Background(), database.Pool, h.registry.Definitions())
	type item struct {
		skills.SkillManifest
		Enabled bool `json:"enabled"`
	}
	result := make([]item, 0, len(defs))
	for _, d := range defs {
		enabled := database.GetBoolSetting(context.Background(), "skill_enabled."+d.ID, true)
		d.Enabled = enabled
		d.MinPlan = database.GetSetting(context.Background(), "skill_min_plan."+d.ID, defaultSkillMinPlan(d.Tier))
		// 依据管理员设置的可用等级（free/pro/enterprise）推导展示用的 tier 标签
		d.Tier = tierFromPlan(d.MinPlan)
		if middleware.IsAdmin(c) || enabled {
			result = append(result, item{SkillManifest: d, Enabled: enabled})
		}
	}
	c.JSON(http.StatusOK, result)
}

// GetInstances 获取某个群组的技能实例列表
func (h *SkillHandler) GetInstances(c *gin.Context) {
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

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, bot_id, chat_id, skill_id, config, enabled, created_at
		 FROM skill_instances WHERE bot_id = $1 AND chat_id = $2`, botID, chatID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	var instances []models.SkillInstance
	for rows.Next() {
		var si models.SkillInstance
		var configJSON []byte
		if err := rows.Scan(&si.ID, &si.BotID, &si.ChatID, &si.SkillID, &configJSON, &si.Enabled, &si.CreatedAt); err != nil {
			continue
		}
		if configJSON != nil {
			_ = json.Unmarshal(configJSON, &si.Config)
		}
		if skills.HasAPIKey(si.SkillID) {
			delete(si.Config, "api_key")
		}
		instances = append(instances, si)
	}

	if instances == nil {
		instances = []models.SkillInstance{}
	}
	c.JSON(http.StatusOK, instances)
}

// ToggleSkill 开关技能
func (h *SkillHandler) ToggleSkill(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatID, err := strconv.ParseInt(c.Param("chatId"), 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return
	}
	skillID := c.Param("skillId")

	if !AuthorizeChat(c, userID, botID, chatID) {
		return
	}

	// 验证技能存在
	skill, ok := h.registry.Get(skillID)
	if !ok {
		Error(c, http.StatusNotFound, "技能不存在")
		return
	}
	if !database.GetBoolSetting(context.Background(), "skill_enabled."+skillID, true) {
		Error(c, http.StatusForbidden, "该技能已被管理员停用")
		return
	}

	var req models.ToggleSkillRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	if req.Enabled {
		manifest := skill.Manifest()
		minPlan := database.GetSetting(context.Background(), "skill_min_plan."+skillID, defaultSkillMinPlan(manifest.Tier))
		userPlan := userPlanForBot(botID)
		if !planAllows(userPlan, minPlan) {
			Error(c, http.StatusForbidden, "当前会员等级不能启用该技能")
			return
		}
	}

	if skills.HasAPIKey(skillID) {
		if err := skills.EncryptAPIKeyConfig(req.Config); err != nil {
			Error(c, http.StatusBadRequest, "无法保存技能凭据")
			return
		}
	}
	configJSON, _ := json.Marshal(req.Config)

	var si models.SkillInstance
	err = database.Pool.QueryRow(context.Background(),
		`INSERT INTO skill_instances (bot_id, chat_id, skill_id, config, enabled)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (bot_id, chat_id, skill_id)
		 DO UPDATE SET enabled = $5, updated_at = NOW()
		 RETURNING id, bot_id, chat_id, skill_id, config, enabled, created_at`,
		botID, chatID, skillID, configJSON, req.Enabled).
		Scan(&si.ID, &si.BotID, &si.ChatID, &si.SkillID, &configJSON, &si.Enabled, &si.CreatedAt)
	if err != nil {
		Error(c, http.StatusInternalServerError, "操作失败")
		return
	}

	if configJSON != nil {
		_ = json.Unmarshal(configJSON, &si.Config)
	}

	if skills.HasAPIKey(si.SkillID) {
		delete(si.Config, "api_key")
	}
	c.JSON(http.StatusOK, si)
}

// UpdateConfig 更新技能配置
func (h *SkillHandler) UpdateConfig(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatID, err := strconv.ParseInt(c.Param("chatId"), 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return
	}
	skillID := c.Param("skillId")

	if !AuthorizeChat(c, userID, botID, chatID) {
		return
	}

	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	if req == nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	if skills.HasAPIKey(skillID) {
		if err := skills.EncryptAPIKeyConfig(req); err != nil {
			Error(c, http.StatusBadRequest, "无法保存技能凭据")
			return
		}
	}
	configJSON, _ := json.Marshal(req)

	tag, err := database.Pool.Exec(context.Background(),
		`UPDATE skill_instances SET config = CASE
		    WHEN $3 IN ('ai-assistant', 'voice-transcribe') AND config ? 'api_key' AND NOT ($4::jsonb ? 'api_key')
		    THEN $4::jsonb || jsonb_build_object('api_key', config->'api_key')
		    ELSE $4::jsonb END, updated_at = NOW()
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = $3`,
		botID, chatID, skillID, configJSON)
	if err != nil {
		Error(c, http.StatusInternalServerError, "更新失败")
		return
	}

	if tag.RowsAffected() == 0 {
		Error(c, http.StatusNotFound, "技能实例不存在")
		return
	}
	Audit(c, "skill.config.update", "skill_instance", skillID, map[string]interface{}{"bot_id": botID, "chat_id": chatID})
	OKMessage(c, "配置已更新")
}

func userPlanForBot(botID string) string {
	// 有效等级（含到期惰性降级）
	return planutil.EffectivePlanByBot(context.Background(), database.Pool, botID)
}

func planAllows(userPlan, minPlan string) bool {
	return planutil.Allows(userPlan, minPlan)
}

// tierFromPlan 把会员等级（free/pro/enterprise）映射为前端展示用的 tier 标签
func tierFromPlan(plan string) string {
	switch plan {
	case "enterprise":
		return "enterprise"
	case "pro":
		return "pro"
	default:
		return "free"
	}
}
