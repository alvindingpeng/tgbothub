package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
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
	"github.com/telegrambothub/backend/internal/ruleengine"
	"github.com/telegrambothub/backend/internal/skills"
)

type SkillHandler struct {
	registry *skills.SkillRegistry
	rights   func(context.Context, string, int64) (telegramRights, bool)
}

func NewSkillHandler(registry *skills.SkillRegistry) *SkillHandler {
	return &SkillHandler{registry: registry, rights: botRights}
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
		skill, ok := h.registry.Get(si.SkillID)
		if !ok {
			continue
		}
		skills.NormalizeConfig(si.SkillID, si.Config)
		si.HasSecret = skill.Manifest().RedactSecrets(si.Config)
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
	manifest := skill.Manifest()

	var req models.ToggleSkillRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	if req.Enabled {
		if !database.GetBoolSetting(c, "skill_enabled."+skillID, true) {
			Error(c, 403, "该技能已被管理员停用")
			return
		}
		minPlan := database.GetSetting(context.Background(), "skill_min_plan."+skillID, defaultSkillMinPlan(manifest.Tier))
		userPlan := userPlanForBot(botID)
		if !planAllows(userPlan, minPlan) {
			Error(c, http.StatusForbidden, "当前会员等级不能启用该技能")
			return
		}
	}

	if !req.Enabled || req.Config == nil {
		req.Config = map[string]any{}
	}
	if err := skills.ValidateConfig(manifest, req.Config); err != nil {
		Error(c, 400, err.Error())
		return
	}
	if err := manifest.EncryptSecrets(req.Config); err != nil {
		Error(c, 400, "无法保存技能凭据")
		return
	}
	var checked map[string]any
	if req.Enabled {
		checked, _, err = effectiveSkillConfig(c.Request.Context(), botID, chatID, skillID, req.Config)
		if err != nil {
			Error(c, 500, "读取技能配置失败")
			return
		}
		skills.NormalizeConfig(skillID, checked)
		if !h.checkActivation(c, botID, chatID, manifest, checked) {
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

	if err = json.Unmarshal(configJSON, &si.Config); err != nil {
		Error(c, 500, "读取技能配置失败")
		return
	}
	skills.NormalizeConfig(skillID, si.Config)
	if req.Enabled {
		if !reflect.DeepEqual(checked, si.Config) {
			Error(c, 409, "技能配置已变化，请重新预览")
			return
		}
		if err := skills.ValidateConfig(manifest, si.Config); err != nil {
			Error(c, 400, err.Error())
			return
		}
	}
	if err = commitMenuChange(c, tx, botID, chatID); err != nil {
		Error(c, 500, "技能与菜单同步任务保存失败")
		return
	}
	Audit(c, "skill.toggle", "skill_instance", si.ID, gin.H{"enabled": req.Enabled, "skill_id": skillID, "bot_id": botID, "chat_id": chatID})
	si.HasSecret = manifest.RedactSecrets(si.Config)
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
	skill, ok := h.registry.Get(skillID)
	if !ok {
		Error(c, 404, "技能不存在")
		return
	}
	manifest := skill.Manifest()
	if err := skills.ValidateConfig(manifest, req); err != nil {
		Error(c, 400, err.Error())
		return
	}
	if err := manifest.EncryptSecrets(req); err != nil {
		Error(c, 400, "无法保存技能凭据")
		return
	}
	previous, enabled, err := effectiveSkillConfig(c.Request.Context(), botID, chatID, skillID, nil)
	if err != nil {
		Error(c, 500, "读取技能配置失败")
		return
	}
	if !manifest.PreserveSecrets(req, previous) {
		Error(c, 400, "更换服务地址需重新提供凭据")
		return
	}
	if enabled && !h.checkActivation(c, botID, chatID, manifest, req) {
		return
	}
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, 500, "更新失败")
		return
	}
	defer tx.Rollback(context.Background())
	var old map[string]any
	var live bool
	err = tx.QueryRow(c.Request.Context(), `SELECT config,enabled FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3 FOR UPDATE`, botID, chatID, skillID).Scan(&old, &live)
	if err == pgx.ErrNoRows {
		Error(c, 404, "技能实例不存在")
		return
	}
	if err != nil {
		Error(c, 500, "读取配置失败")
		return
	}
	skills.NormalizeConfig(skillID, old)
	if live != enabled || !reflect.DeepEqual(previous, old) {
		Error(c, 409, "技能配置已变化，请刷新")
		return
	}
	_, err = tx.Exec(c.Request.Context(), `UPDATE skill_instances SET config=$4,updated_at=NOW() WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3`, botID, chatID, skillID, req)
	if err != nil || tx.Commit(c.Request.Context()) != nil {
		Error(c, 500, "更新失败")
		return
	}
	Audit(c, "skill.config.update", "skill_instance", skillID, map[string]interface{}{"bot_id": botID, "chat_id": chatID})
	c.JSON(200, gin.H{"message": "配置已更新", "has_secret": manifest.RedactSecrets(req)})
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
	tenant := middleware.GetTenantID(c)
	rows, err := database.Pool.Query(c, `SELECT 'draft',config FROM interaction_configs WHERE bot_id=$1 AND chat_id=$2 AND tenant_id=$3
	UNION ALL SELECT 'published',config FROM interaction_versions WHERE bot_id=$1 AND chat_id=$2 AND tenant_id=$3 AND status='published'`, bot, chat, tenant)
	if err != nil {
		Error(c, 500, "读取菜单失败")
		return
	}
	defer rows.Close()
	result := gin.H{"commands": commands, "tasks": tasks}
	studio := map[string]interactionConfig{}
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
		var raw []byte
		var snapshot interactionConfig
		if rows.Scan(&source, &raw) != nil || json.Unmarshal(raw, &cfg) != nil || json.Unmarshal(raw, &snapshot) != nil {
			Error(c, 500, "菜单配置无效")
			return
		}
		studio[source] = snapshot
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
	engine := ruleengine.NewEngine(database.Pool, nil, nil)
	uses := func(rule ruleengine.Rule) bool {
		refs, issues := engine.SkillRefs(c.Request.Context(), rule)
		if len(issues) > 0 {
			result["incomplete"] = true
		}
		for _, ref := range refs {
			if ref.Skill == id {
				return true
			}
		}
		return false
	}
	for source, snapshot := range studio {
		flows, _, err := studioFlows(snapshot)
		if err != nil {
			result["incomplete"] = true
			continue
		}
		items := result[source].([]string)
		for _, flow := range flows {
			if uses(ruleengine.Rule{TenantID: tenant, Actions: flow.Actions}) {
				items = append(items, flow.Label)
			}
		}
		result[source] = items
	}
	rules, err := ruleengine.LoadRules(c.Request.Context(), database.Pool, bot, chat)
	if err != nil {
		Error(c, 500, "读取关联规则失败")
		return
	}
	namesUsed := []string{}
	for _, rule := range rules {
		if uses(rule) {
			namesUsed = append(namesUsed, rule.Name)
		}
	}
	result["automations"] = namesUsed
	var sent, failed int
	if err := database.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FILTER (WHERE action='orchestration_sent'),count(*) FILTER(WHERE action='orchestration_failed') FROM message_logs
	 WHERE bot_id=$1 AND chat_id=$2 AND skill=$3 AND created_at>=now()-interval '24 hours'`, bot, chat, id).Scan(&sent, &failed); err != nil {
		Error(c, 500, "读取技能投递统计失败")
		return
	}
	result["orchestration_24h"] = gin.H{"sent": sent, "failed": failed}
	var initial map[string]any
	if c.Request.Method == http.MethodPost {
		if err := c.ShouldBindJSON(&initial); err != nil || initial == nil {
			Error(c, 400, "配置格式无效")
			return
		}
		if err := skills.ValidateConfig(skill.Manifest(), initial); err != nil {
			Error(c, 400, err.Error())
			return
		}
	}
	cfg, enabled, err := effectiveSkillConfig(c.Request.Context(), bot, chat, id, initial)
	if err != nil {
		Error(c, 500, "读取技能配置失败")
		return
	}
	if !enabled {
		result["preflight"] = h.preflight(c.Request.Context(), bot, chat, skill.Manifest(), cfg)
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
