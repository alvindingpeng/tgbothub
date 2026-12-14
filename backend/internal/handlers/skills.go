package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
	"github.com/telegrambothub/backend/internal/outbox"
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
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, 500, "无法启动技能更新")
		return
	}
	defer tx.Rollback(context.Background())
	err = tx.QueryRow(c.Request.Context(),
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

	if err = commitMenuChange(c, tx, botID, chatID); err != nil {
		Error(c, 500, "技能与菜单同步任务保存失败")
		return
	}
	Audit(c, "skill.toggle", "skill_instance", si.ID, gin.H{"enabled": req.Enabled, "skill_id": skillID, "bot_id": botID, "chat_id": chatID})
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

func commitMenuChange(c *gin.Context, tx pgx.Tx, botID string, chatID int64) error {
	payload := interactionSyncPayload{TenantID: middleware.GetTenantID(c), BotID: botID, ChatID: chatID}
	if err := outbox.Enqueue(c.Request.Context(), tx, payload.TenantID, skillSyncEvent, "skill-sync:"+uuid.NewString(), payload); err != nil {
		return err
	}
	return tx.Commit(c.Request.Context())
}

func (h *SkillHandler) Impact(c *gin.Context) {
	bot, chat, ok := interactionScope(c)
	if !ok {
		return
	}
	id := c.Param("skillId")
	skill, ok := h.registry.Get(id)
	if !ok {
		Error(c, 404, "技能不存在")
		return
	}
	names := map[string]bool{}
	commands := []string{}
	for _, cmd := range skill.Commands() {
		names[cmd.Name] = true
		commands = append(commands, "/"+cmd.Name)
	}
	var tasks int
	err := database.Pool.QueryRow(c, `SELECT count(*) FROM command_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3 AND enabled`, bot, chat, id).Scan(&tasks)
	if err != nil {
		Error(c, 500, "读取关联任务失败")
		return
	}
	rows, err := database.Pool.Query(c, `SELECT 'draft',config FROM interaction_configs WHERE bot_id=$1 AND chat_id=$2
	UNION ALL SELECT 'published',config FROM interaction_versions WHERE bot_id=$1 AND chat_id=$2 AND status='published'`, bot, chat)
	if err != nil {
		Error(c, 500, "读取菜单失败")
		return
	}
	defer rows.Close()
	result := gin.H{"commands": commands, "tasks": tasks}
	for rows.Next() {
		var source string
		var cfg struct {
			Menus []struct {
				Title   string
				Buttons []struct {
					Text     string
					Behavior struct {
						Type    string
						Command struct {
							Name string `json:"command_name"`
						}
					}
				}
			}
		}
		if rows.Scan(&source, &cfg) != nil {
			Error(c, 500, "菜单配置无效")
			return
		}
		buttons := []string{}
		for _, m := range cfg.Menus {
			for _, b := range m.Buttons {
				if b.Behavior.Type == "command" && names[strings.TrimPrefix(b.Behavior.Command.Name, "/")] {
					buttons = append(buttons, m.Title+" / "+b.Text)
				}
			}
		}
		result[source] = buttons
	}
	if rows.Err() != nil {
		Error(c, 500, "读取菜单失败")
		return
	}
	c.JSON(200, result)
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
