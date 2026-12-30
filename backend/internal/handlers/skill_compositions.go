package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/planutil"
	"github.com/telegrambothub/backend/internal/skills"
)

type compositionQueryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type compositionState struct {
	Exists   bool           `json:"exists"`
	Config   map[string]any `json:"-"`
	Enabled  bool           `json:"enabled"`
	Revision string         `json:"-"`
}

type compositionSnapshot struct {
	Exists     bool               `json:"exists"`
	Enabled    bool               `json:"enabled"`
	Revision   string             `json:"revision"`
	ConfigHash string             `json:"config_hash,omitempty"`
	RulesJoin  *rulesJoinSettings `json:"rules_join,omitempty"`
}

type rulesJoinSettings struct {
	ShowOnJoin  *bool `json:"show_on_join"`
	ForceAccept *bool `json:"force_accept"`
}

type compositionSkillPreview struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	NameEn              string   `json:"name_en"`
	Enabled             bool     `json:"enabled"`
	Commands            []string `json:"commands"`
	RequiredPermissions []string `json:"required_permissions"`
	Missing             []string `json:"missing"`
}

type compositionPreview struct {
	Composition skills.Composition        `json:"composition"`
	Revisions   map[string]string         `json:"revisions"`
	Skills      []compositionSkillPreview `json:"skills"`
	Missing     []string                  `json:"missing"`
	CanApply    bool                      `json:"can_apply"`
}

type compositionRequest struct {
	Revisions      map[string]string `json:"revisions"`
	CaptchaTimeout *int              `json:"captcha_timeout" binding:"omitempty,min=30,max=600"`
}

func compositionDefaults(m skills.SkillManifest) map[string]any {
	cfg := map[string]any{}
	for _, field := range m.ConfigSchema {
		if field.Default != nil {
			cfg[field.Key] = field.Default
		}
	}
	raw, err := json.Marshal(cfg)
	if err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	skills.NormalizeConfig(m.ID, cfg)
	if m.ID == "rules" {
		cfg["show_on_join"] = true
		cfg["force_accept"] = true
	}
	return cfg
}

func loadCompositionStates(ctx context.Context, q compositionQueryer, bot string, chat int64, ids []string, lock bool) (map[string]compositionState, error) {
	states := make(map[string]compositionState, len(ids))
	for _, id := range ids {
		states[id] = compositionState{Revision: "new"}
	}
	sql := `SELECT skill_id,config,enabled,id::text||':'||xmin::text FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id=ANY($3) ORDER BY skill_id`
	if lock {
		sql += ` FOR UPDATE`
	}
	rows, err := q.Query(ctx, sql, bot, chat, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, revision string
		var state compositionState
		if err := rows.Scan(&id, &state.Config, &state.Enabled, &revision); err != nil {
			return nil, err
		}
		state.Exists, state.Revision = true, revision
		states[id] = state
	}
	return states, rows.Err()
}

func (h *SkillHandler) buildCompositionPreview(ctx context.Context, bot string, chat int64, composition skills.Composition) (compositionPreview, error) {
	states, err := loadCompositionStates(ctx, database.Pool, bot, chat, composition.Skills, false)
	if err != nil {
		return compositionPreview{}, err
	}
	result := compositionPreview{Composition: composition, Revisions: map[string]string{}, Skills: []compositionSkillPreview{}, Missing: []string{}, CanApply: true}
	hasRights := false
	userPlan := planutil.EffectivePlanByBot(ctx, database.Pool, bot)
	for _, id := range composition.Skills {
		registered, ok := h.registry.Get(id)
		if !ok {
			return compositionPreview{}, pgx.ErrNoRows
		}
		manifest := registered.Manifest()
		state := states[id]
		result.Revisions[id] = state.Revision
		cfg := compositionDefaults(manifest)
		for key, value := range state.Config {
			cfg[key] = value
		}
		skills.NormalizeConfig(id, cfg)
		item := compositionSkillPreview{ID: id, Name: manifest.Name, NameEn: manifest.NameEn, Enabled: state.Enabled, Commands: []string{}, RequiredPermissions: append([]string{}, skills.RequiredRights(id, cfg)...), Missing: []string{}}
		for _, command := range registered.Commands() {
			item.Commands = append(item.Commands, "/"+command.Name)
		}
		hasRights = hasRights || len(item.RequiredPermissions) > 0
		if !database.GetBoolSetting(ctx, "skill_enabled."+id, true) {
			item.Missing = append(item.Missing, "skill_disabled")
		}
		minimum := database.GetSetting(ctx, "skill_min_plan."+id, defaultSkillMinPlan(manifest.Tier))
		if !planutil.Allows(userPlan, minimum) {
			item.Missing = append(item.Missing, "plan:"+minimum)
		}
		if err := skills.ValidateConfig(manifest, cfg); err != nil {
			item.Missing = append(item.Missing, "configuration_invalid")
		}
		for _, key := range manifest.SecretFields {
			if strings.TrimSpace(stringValue(cfg[key])) == "" {
				item.Missing = append(item.Missing, "credential:"+key)
			}
		}
		result.Skills = append(result.Skills, item)
	}
	if hasRights {
		rights, ok := h.rights(ctx, bot, chat)
		for i := range result.Skills {
			for _, required := range result.Skills[i].RequiredPermissions {
				if !ok {
					result.Skills[i].Missing = append(result.Skills[i].Missing, "telegram_unavailable")
					break
				}
				if rights.Status != "creator" && (rights.Status != "administrator" || required == "can_delete_messages" && !rights.Delete || required == "can_restrict_members" && !rights.Restrict) {
					result.Skills[i].Missing = append(result.Skills[i].Missing, required)
				}
			}
		}
	}
	result.Missing = result.Missing[:0]
	for _, item := range result.Skills {
		for _, missing := range item.Missing {
			result.Missing = append(result.Missing, item.ID+":"+missing)
		}
	}
	result.CanApply = len(result.Missing) == 0
	return result, nil
}

func (h *SkillHandler) ListCompositions(c *gin.Context) {
	if _, _, ok := interactionScope(c); !ok {
		return
	}
	c.JSON(http.StatusOK, skills.Compositions())
}

func (h *SkillHandler) PreviewComposition(c *gin.Context) {
	bot, chat, ok := interactionScope(c)
	if !ok {
		return
	}
	composition, ok := skills.FindComposition(c.Param("compositionId"))
	if !ok {
		Error(c, http.StatusNotFound, "组合方案不存在")
		return
	}
	var req compositionRequest
	if c.Request.ContentLength != 0 && c.ShouldBindJSON(&req) != nil {
		Error(c, http.StatusBadRequest, "验证超时应在 30 至 600 秒之间")
		return
	}
	preview, err := h.buildCompositionPreview(c.Request.Context(), bot, chat, composition)
	if err != nil {
		Error(c, http.StatusInternalServerError, "组合预检失败")
		return
	}
	if req.CaptchaTimeout != nil && preview.Revisions["captcha"] != "new" {
		Error(c, http.StatusConflict, "仅可设置新建验证技能的超时")
		return
	}
	c.JSON(http.StatusOK, preview)
}

func (h *SkillHandler) ApplyComposition(c *gin.Context) {
	bot, chat, ok := interactionScope(c)
	if !ok || !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	composition, ok := skills.FindComposition(c.Param("compositionId"))
	if !ok {
		Error(c, http.StatusNotFound, "组合方案不存在")
		return
	}
	var req compositionRequest
	if c.ShouldBindJSON(&req) != nil || len(req.Revisions) != len(composition.Skills) {
		Error(c, http.StatusBadRequest, "请先预检组合方案")
		return
	}
	preview, err := h.buildCompositionPreview(c.Request.Context(), bot, chat, composition)
	if err != nil {
		Error(c, http.StatusInternalServerError, "组合预检失败")
		return
	}
	if !preview.CanApply {
		c.JSON(http.StatusUnprocessableEntity, preview)
		return
	}
	if !equalStringMaps(req.Revisions, preview.Revisions) || (req.CaptchaTimeout != nil && preview.Revisions["captcha"] != "new") {
		Error(c, http.StatusConflict, "技能状态已变化，请重新预检")
		return
	}

	ctx := c.Request.Context()
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		Error(c, http.StatusInternalServerError, "无法启动组合应用")
		return
	}
	defer tx.Rollback(context.Background())
	states, err := loadCompositionStates(ctx, tx, bot, chat, composition.Skills, true)
	if err != nil {
		Error(c, http.StatusInternalServerError, "读取技能状态失败")
		return
	}
	lockedRevisions := make(map[string]string, len(states))
	for id, state := range states {
		lockedRevisions[id] = state.Revision
	}
	if !equalStringMaps(req.Revisions, lockedRevisions) {
		Error(c, http.StatusConflict, "技能状态已变化，请重新预检")
		return
	}

	before := map[string]compositionSnapshot{}
	for _, id := range composition.Skills {
		registered, _ := h.registry.Get(id)
		state := states[id]
		before[id] = snapshotOf(id, state)
		if !state.Exists {
			cfg := compositionDefaults(registered.Manifest())
			if id == "captcha" && req.CaptchaTimeout != nil {
				cfg["timeout"] = *req.CaptchaTimeout
			}
			_, err = tx.Exec(ctx, `INSERT INTO skill_instances(bot_id,chat_id,skill_id,config,enabled) VALUES($1,$2,$3,$4,true)`, bot, chat, id, cfg)
		} else {
			if composition.ID == "member-onboarding" && id == "rules" {
				cfg := cloneConfig(state.Config)
				cfg["show_on_join"], cfg["force_accept"] = true, true
				_, err = tx.Exec(ctx, `UPDATE skill_instances SET config=$4,enabled=true,updated_at=now() WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3`, bot, chat, id, cfg)
			} else {
				_, err = tx.Exec(ctx, `UPDATE skill_instances SET enabled=true,updated_at=now() WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3`, bot, chat, id)
			}
		}
		if err != nil {
			Error(c, http.StatusConflict, "组合应用失败，请重新预检")
			return
		}
	}
	afterStates, err := loadCompositionStates(ctx, tx, bot, chat, composition.Skills, true)
	if err != nil {
		Error(c, http.StatusInternalServerError, "读取组合结果失败")
		return
	}
	after := map[string]compositionSnapshot{}
	for id, state := range afterStates {
		after[id] = snapshotOf(id, state)
	}
	rawBefore, err := json.Marshal(before)
	if err != nil {
		Error(c, http.StatusInternalServerError, "保存组合快照失败")
		return
	}
	rawAfter, err := json.Marshal(after)
	if err != nil {
		Error(c, http.StatusInternalServerError, "保存组合快照失败")
		return
	}
	var runID string
	err = tx.QueryRow(ctx, `INSERT INTO skill_composition_runs(tenant_id,bot_id,chat_id,composition_id,before_state,after_state,created_by) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, middleware.GetTenantID(c), bot, chat, composition.ID, rawBefore, rawAfter, middleware.GetUserID(c)).Scan(&runID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "保存组合记录失败")
		return
	}
	if err = commitMenuChange(c, tx, bot, chat); err != nil {
		Error(c, http.StatusInternalServerError, "技能菜单同步任务保存失败")
		return
	}
	Audit(c, "skill.composition.apply", "skill_composition_run", runID, gin.H{"composition_id": composition.ID, "bot_id": bot, "chat_id": chat})
	c.JSON(http.StatusOK, gin.H{"run_id": runID, "composition_id": composition.ID, "enabled": composition.Skills})
}

func (h *SkillHandler) CompositionRuns(c *gin.Context) {
	bot, chat, ok := interactionScope(c)
	if !ok {
		return
	}
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT id,composition_id,created_at,reverted_at FROM skill_composition_runs WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3 ORDER BY created_at DESC LIMIT 20`, middleware.GetTenantID(c), bot, chat)
	if err != nil {
		Error(c, http.StatusInternalServerError, "读取组合历史失败")
		return
	}
	defer rows.Close()
	result := []gin.H{}
	for rows.Next() {
		var id, composition string
		var created time.Time
		var reverted *time.Time
		if rows.Scan(&id, &composition, &created, &reverted) != nil {
			Error(c, http.StatusInternalServerError, "组合历史无效")
			return
		}
		result = append(result, gin.H{"id": id, "composition_id": composition, "created_at": created, "reverted_at": reverted})
	}
	if rows.Err() != nil {
		Error(c, http.StatusInternalServerError, "读取组合历史失败")
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *SkillHandler) RevertComposition(c *gin.Context) {
	bot, chat, ok := interactionScope(c)
	if !ok || !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	runID, err := uuid.Parse(c.Param("runId"))
	if err != nil {
		Error(c, http.StatusBadRequest, "组合记录无效")
		return
	}
	ctx := c.Request.Context()
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		Error(c, http.StatusInternalServerError, "无法启动撤销")
		return
	}
	defer tx.Rollback(context.Background())
	var compositionID string
	var beforeRaw, afterRaw []byte
	var reverted *time.Time
	err = tx.QueryRow(ctx, `SELECT composition_id,before_state,after_state,reverted_at FROM skill_composition_runs WHERE id=$1 AND tenant_id=$2 AND bot_id=$3 AND chat_id=$4 FOR UPDATE`, runID, middleware.GetTenantID(c), bot, chat).Scan(&compositionID, &beforeRaw, &afterRaw, &reverted)
	if err == pgx.ErrNoRows {
		Error(c, http.StatusNotFound, "组合记录不存在")
		return
	}
	if err != nil {
		Error(c, http.StatusInternalServerError, "读取组合记录失败")
		return
	}
	if reverted != nil {
		Error(c, http.StatusConflict, "组合已撤销")
		return
	}
	composition, exists := skills.FindComposition(compositionID)
	if !exists {
		Error(c, http.StatusConflict, "组合版本已不存在，无法撤销")
		return
	}
	var before, after map[string]compositionSnapshot
	if json.Unmarshal(beforeRaw, &before) != nil || json.Unmarshal(afterRaw, &after) != nil {
		Error(c, http.StatusInternalServerError, "组合快照损坏")
		return
	}
	current, err := loadCompositionStates(ctx, tx, bot, chat, composition.Skills, true)
	if err != nil {
		Error(c, http.StatusInternalServerError, "读取技能状态失败")
		return
	}
	for _, id := range composition.Skills {
		if !snapshotMatches(id, after[id], current[id]) {
			Error(c, http.StatusConflict, "技能应用后已被修改，拒绝覆盖")
			return
		}
	}
	for _, id := range composition.Skills {
		state := before[id]
		if state.Exists {
			if id == "rules" && state.RulesJoin != nil {
				cfg := cloneConfig(current[id].Config)
				restoreRuleJoinSettings(cfg, state.RulesJoin)
				_, err = tx.Exec(ctx, `UPDATE skill_instances SET config=$4,enabled=$5,updated_at=now() WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3`, bot, chat, id, cfg, state.Enabled)
			} else {
				_, err = tx.Exec(ctx, `UPDATE skill_instances SET enabled=$4,updated_at=now() WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3`, bot, chat, id, state.Enabled)
			}
		} else {
			// Keep the generated instance disabled so a revert never deletes config history or work created after apply.
			_, err = tx.Exec(ctx, `UPDATE skill_instances SET enabled=false,updated_at=now() WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3`, bot, chat, id)
		}
		if err != nil {
			Error(c, http.StatusInternalServerError, "撤销组合失败")
			return
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE skill_composition_runs SET reverted_at=now() WHERE id=$1`, runID); err != nil {
		Error(c, http.StatusInternalServerError, "保存撤销记录失败")
		return
	}
	if err = commitMenuChange(c, tx, bot, chat); err != nil {
		Error(c, http.StatusInternalServerError, "技能菜单同步任务保存失败")
		return
	}
	Audit(c, "skill.composition.revert", "skill_composition_run", runID.String(), gin.H{"composition_id": compositionID, "bot_id": bot, "chat_id": chat})
	c.JSON(http.StatusOK, gin.H{"reverted": true, "run_id": runID})
}

func snapshotOf(id string, state compositionState) compositionSnapshot {
	snapshot := compositionSnapshot{Exists: state.Exists, Enabled: state.Enabled, Revision: state.Revision}
	if state.Exists {
		raw, err := json.Marshal(state.Config)
		if err == nil {
			sum := sha256.Sum256(raw)
			snapshot.ConfigHash = hex.EncodeToString(sum[:])
		}
		if id == "rules" {
			snapshot.RulesJoin = &rulesJoinSettings{}
			if value, ok := state.Config["show_on_join"].(bool); ok {
				snapshot.RulesJoin.ShowOnJoin = &value
			}
			if value, ok := state.Config["force_accept"].(bool); ok {
				snapshot.RulesJoin.ForceAccept = &value
			}
		}
	}
	return snapshot
}

func snapshotMatches(id string, expected compositionSnapshot, current compositionState) bool {
	actual := snapshotOf(id, current)
	if expected.Exists != actual.Exists || expected.Enabled != actual.Enabled || expected.Revision != actual.Revision {
		return false
	}
	return expected.ConfigHash == actual.ConfigHash
}

func cloneConfig(config map[string]any) map[string]any {
	copy := make(map[string]any, len(config)+2)
	for key, value := range config {
		copy[key] = value
	}
	return copy
}

func restoreRuleJoinSettings(config map[string]any, settings *rulesJoinSettings) {
	if settings.ShowOnJoin == nil {
		delete(config, "show_on_join")
	} else {
		config["show_on_join"] = *settings.ShowOnJoin
	}
	if settings.ForceAccept == nil {
		delete(config, "force_accept")
	} else {
		config["force_accept"] = *settings.ForceAccept
	}
}

func equalStringMaps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}
