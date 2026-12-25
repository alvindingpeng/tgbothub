package handlers

import (
	"context"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/skills"
)

func (h *SkillHandler) Versions(c *gin.Context) {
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
	m := skill.Manifest()
	ctx := c.Request.Context()
	tenant := middleware.GetTenantID(c)
	if c.Request.Method == http.MethodDelete {
		tag, err := database.Pool.Exec(ctx, "DELETE FROM skill_templates WHERE tenant_id=$1 AND skill_id=$2 AND id::text=$3", tenant, id, c.Param("template"))
		if err != nil || tag.RowsAffected() != 1 {
			Error(c, 404, "模板不存在")
			return
		}
		Audit(c, "skill.template.delete", "skill_template", c.Param("template"), gin.H{"skill_id": id})
		c.Status(204)
		return
	}
	if c.Request.Method == http.MethodPost {
		var req struct {
			Name   string
			Config map[string]any
		}
		if c.ShouldBindJSON(&req) != nil || req.Config == nil || strings.TrimSpace(req.Name) == "" || utf8.RuneCountInString(req.Name) > 80 {
			Error(c, 400, "模板参数无效")
			return
		}
		m.RedactSecrets(req.Config)
		if err := skills.ValidateConfig(m, req.Config); err != nil {
			Error(c, 400, err.Error())
			return
		}
		var template string
		err := database.Pool.QueryRow(ctx, "INSERT INTO skill_templates(tenant_id,skill_id,name,config) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING RETURNING id", tenant, id, strings.TrimSpace(req.Name), req.Config).Scan(&template)
		if err == pgx.ErrNoRows {
			Error(c, 409, "已有同名模板")
			return
		}
		if err != nil {
			Error(c, 500, "模板保存失败")
			return
		}
		Audit(c, "skill.template.create", "skill_template", template, gin.H{"skill_id": id})
		c.JSON(201, gin.H{"id": template})
		return
	}
	rows, err := database.Pool.Query(ctx, `SELECT v.revision::text AS id, '' AS name,v.config,v.schema_version,v.created_at FROM skill_config_versions v JOIN skill_instances s ON s.id=v.instance_id WHERE s.bot_id=$1 AND s.chat_id=$2 AND s.skill_id=$3
 UNION ALL SELECT id::text,name,config,schema_version,created_at FROM skill_templates WHERE tenant_id=$4 AND skill_id=$3 ORDER BY created_at DESC`, bot, chat, id, tenant)
	if err != nil {
		Error(c, 500, "读取历史失败")
		return
	}
	defer rows.Close()
	result := []gin.H{}
	for rows.Next() {
		var key, name string
		var version int
		var config map[string]any
		var created time.Time
		if rows.Scan(&key, &name, &config, &version, &created) != nil {
			Error(c, 500, "历史配置无效")
			return
		}
		m.RedactSecrets(config)
		skills.NormalizeConfig(id, config)
		result = append(result, gin.H{"id": key, "name": name, "schema_version": version, "created_at": created, "config": config})
	}
	if rows.Err() != nil {
		Error(c, 500, "读取历史失败")
		return
	}
	c.JSON(200, result)
}

func (h *SkillHandler) Simulate(c *gin.Context) {
	if _, _, ok := interactionScope(c); !ok {
		return
	}
	id := c.Param("skillId")
	skill, ok := h.registry.Get(id)
	if !ok {
		Error(c, 404, "技能不存在")
		return
	}
	var req struct {
		Config map[string]any
		Text   string
	}
	if c.ShouldBindJSON(&req) != nil || req.Config == nil || len(req.Text) > 16384 {
		Error(c, 400, "测试输入无效")
		return
	}
	m := skill.Manifest()
	m.RedactSecrets(req.Config)
	if err := skills.ValidateConfig(m, req.Config); err != nil {
		Error(c, 400, err.Error())
		return
	}
	c.JSON(200, gin.H{"outputs": skills.Preview(skill, req.Config, req.Text), "permissions": skills.RequiredRights(id, req.Config)})
}

// Batch is restricted to the same bot. Never enable a skill or copy credentials implicitly.
func (h *SkillHandler) Batch(c *gin.Context) {
	bot, _, ok := interactionScope(c)
	if !ok {
		return
	}
	id := c.Param("skillId")
	skill, ok := h.registry.Get(id)
	if !ok {
		Error(c, 404, "技能不存在")
		return
	}
	m := skill.Manifest()
	var req struct {
		Chats     []int64           `json:"chat_ids"`
		Config    map[string]any    `json:"config"`
		Revisions map[string]string `json:"revisions"`
	}
	if c.ShouldBindJSON(&req) != nil || len(req.Chats) == 0 || len(req.Chats) > 20 || req.Config == nil {
		Error(c, 400, "请选择 1 至 20 个群组")
		return
	}
	slices.Sort(req.Chats)
	req.Chats = slices.Compact(req.Chats)
	m.RedactSecrets(req.Config)
	if err := skills.ValidateConfig(m, req.Config); err != nil {
		Error(c, 400, err.Error())
		return
	}
	ctx := c.Request.Context()
	configs := map[int64]map[string]any{}
	revisions := map[string]string{}
	changes := map[string][]string{}
	for _, chat := range req.Chats {
		if !AuthorizeChat(c, middleware.GetUserID(c), bot, chat) {
			return
		}
		var old map[string]any
		var enabled bool
		var revision string
		err := database.Pool.QueryRow(ctx, `SELECT config,enabled,id::text||':'||xmin::text FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3`, bot, chat, id).Scan(&old, &enabled, &revision)
		if err != nil && err != pgx.ErrNoRows {
			Error(c, 500, "读取目标配置失败")
			return
		}
		key := strconv.FormatInt(chat, 10)
		if err == pgx.ErrNoRows {
			revision = "new"
		}
		revisions[key] = revision
		cfg := maps.Clone(req.Config)
		if !m.PreserveSecrets(cfg, old) {
			Error(c, 400, "目标群凭据服务地址不同，请单独配置")
			return
		}
		if enabled && !h.checkActivation(c, bot, chat, m, cfg) {
			return
		}
		configs[chat] = cfg
		changes[key] = []string{}
		for _, f := range m.ConfigSchema {
			if !slices.Contains(m.SecretFields, f.Key) && !reflect.DeepEqual(old[f.Key], cfg[f.Key]) {
				changes[key] = append(changes[key], f.Key)
			}
		}
	}
	if req.Revisions == nil {
		c.JSON(200, gin.H{"revisions": revisions, "changes": changes})
		return
	}
	if !maps.Equal(req.Revisions, revisions) {
		Error(c, 409, "配置有变化，请重新预览")
		return
	}
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		Error(c, 500, "启动批量更新失败")
		return
	}
	defer tx.Rollback(context.Background())
	for _, chat := range req.Chats {
		key := strconv.FormatInt(chat, 10)
		var changed int64
		if revisions[key] == "new" {
			tag, e := tx.Exec(ctx, `INSERT INTO skill_instances(bot_id,chat_id,skill_id,config,enabled) VALUES($1,$2,$3,$4,false) ON CONFLICT DO NOTHING`, bot, chat, id, configs[chat])
			err = e
			changed = tag.RowsAffected()
		} else {
			tag, e := tx.Exec(ctx, `UPDATE skill_instances SET config=$4,updated_at=now() WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3 AND id::text||':'||xmin::text=$5`, bot, chat, id, configs[chat], revisions[key])
			err = e
			changed = tag.RowsAffected()
		}
		if err != nil || changed != 1 {
			Error(c, 409, "批量应用失败，请重新预览")
			return
		}
	}
	if tx.Commit(ctx) != nil {
		Error(c, 500, "批量应用失败")
		return
	}
	Audit(c, "skill.config.batch", "skill", id, gin.H{"bot_id": bot, "chat_ids": req.Chats})
	c.JSON(200, gin.H{"updated": len(req.Chats)})
}
