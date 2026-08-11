package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
	"github.com/telegrambothub/backend/internal/skills"
)

type AdminHandler struct {
	engine   *botengine.Engine
	registry *skills.SkillRegistry
}

func NewAdminHandler(engine *botengine.Engine, registry *skills.SkillRegistry) *AdminHandler {
	return &AdminHandler{engine: engine, registry: registry}
}

// GetUsers 获取所有用户列表
func (h *AdminHandler) GetUsers(c *gin.Context) {
	search := c.Query("search")

	query := `SELECT u.id, u.email, u.name, u.role, u.plan, u.plan_expires_at, u.created_at,
	          COUNT(b.id) as bot_count
	          FROM users u LEFT JOIN bots b ON b.user_id = u.id`
	args := []interface{}{}
	if search != "" {
		query += ` WHERE u.email ILIKE $1 OR u.name ILIKE $1`
		args = append(args, "%"+search+"%")
	}
	query += ` GROUP BY u.id ORDER BY u.created_at DESC`

	rows, err := database.Pool.Query(context.Background(), query, args...)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	var users []models.AdminUserItem
	for rows.Next() {
		var u models.AdminUserItem
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Plan, &u.PlanExpiresAt, &u.CreatedAt, &u.BotCount); err != nil {
			continue
		}
		users = append(users, u)
	}
	if users == nil {
		users = []models.AdminUserItem{}
	}
	c.JSON(http.StatusOK, users)
}

// UpdateUserRole 修改用户角色
func (h *AdminHandler) UpdateUserRole(c *gin.Context) {
	userID := c.Param("id")
	currentUserID := middleware.GetUserID(c)

	if userID == currentUserID {
		Error(c, http.StatusBadRequest, "不能修改自己的角色")
		return
	}

	var req struct {
		Role string `json:"role" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	if req.Role != "admin" && req.Role != "user" {
		Error(c, http.StatusBadRequest, "角色无效")
		return
	}

	_, err := database.Pool.Exec(context.Background(),
		`UPDATE users SET role=$2, updated_at=NOW() WHERE id=$1`, userID, req.Role)
	if err != nil {
		Error(c, http.StatusInternalServerError, "更新失败")
		return
	}
	Audit(c, "admin.user.role.update", "user", userID, map[string]interface{}{"role": req.Role})
	OKMessage(c, "角色已更新")
}

// UpdateUserPlan 修改用户会员等级
func (h *AdminHandler) UpdateUserPlan(c *gin.Context) {
	userID := c.Param("id")

	var req struct {
		Plan      string  `json:"plan" binding:"required"`
		ExpiresAt *string `json:"expires_at"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	if req.Plan != "free" && req.Plan != "pro" && req.Plan != "enterprise" {
		Error(c, http.StatusBadRequest, "等级无效")
		return
	}

	var expiresStr interface{}
	if req.ExpiresAt != nil && *req.ExpiresAt != "" {
		expiresStr = *req.ExpiresAt
	}

	_, err := database.Pool.Exec(context.Background(),
		`UPDATE users SET plan=$2, plan_expires_at=$3, updated_at=NOW() WHERE id=$1`,
		userID, req.Plan, expiresStr)
	if err != nil {
		Error(c, http.StatusInternalServerError, "更新失败")
		return
	}
	Audit(c, "admin.user.plan.update", "user", userID, map[string]interface{}{"plan": req.Plan, "expires_at": req.ExpiresAt})
	OKMessage(c, "等级已更新")
}

// GetAllBots 获取所有用户的 Bot 列表
func (h *AdminHandler) GetAllBots(c *gin.Context) {
	rows, err := database.Pool.Query(context.Background(),
		`SELECT b.id, COALESCE(b.username, ''), COALESCE(b.first_name, ''),
		        b.status, b.created_at, u.email, COALESCE(NULLIF(u.name, ''), u.email),
		        COUNT(DISTINCT ch.id) AS chat_count,
		        COUNT(ml.id) FILTER (WHERE ml.created_at > NOW() - INTERVAL '24 hours') AS msg_count
		 FROM bots b
		 JOIN users u ON b.user_id = u.id
		 LEFT JOIN chats ch ON ch.bot_id = b.id
		 LEFT JOIN message_logs ml ON ml.bot_id = b.id
		 GROUP BY b.id, u.id
		 ORDER BY b.created_at DESC`)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	type AdminBotItem struct {
		ID            string    `json:"id"`
		Username      string    `json:"username"`
		FirstName     string    `json:"first_name"`
		Status        string    `json:"status"`
		ProcessStatus string    `json:"process_status"`
		CreatedAt     time.Time `json:"created_at"`
		OwnerEmail    string    `json:"owner_email"`
		OwnerName     string    `json:"owner_name"`
		Online        bool      `json:"online"`
		PID           int       `json:"pid"`
		Source        string    `json:"source"`
		ChatCount     int       `json:"chat_count"`
		MsgCount      int       `json:"msg_count"`
	}
	botMap := map[string]AdminBotItem{}
	var bots []AdminBotItem
	for rows.Next() {
		var b AdminBotItem
		if err := rows.Scan(&b.ID, &b.Username, &b.FirstName, &b.Status, &b.CreatedAt, &b.OwnerEmail, &b.OwnerName, &b.ChatCount, &b.MsgCount); err != nil {
			log.Printf("⚠️ 读取后台 Bot 数据失败: %v", err)
			continue
		}
		b.Source = "database"
		b.ProcessStatus = "stopped"
		if h.engine != nil {
			b.Online = h.engine.IsOnline(b.ID)
			if ps := h.engine.GetProcessStatus(b.ID); ps != nil {
				b.PID = ps.PID
				b.ProcessStatus = ps.Status
			}
		}
		botMap[b.ID] = b
		bots = append(bots, b)
	}
	if h.engine != nil {
		for _, ps := range h.engine.ListProcessStatus() {
			if _, ok := botMap[ps.BotID]; ok {
				continue
			}
			b := AdminBotItem{
				ID:            ps.BotID,
				FirstName:     ps.BotID,
				Status:        "unknown",
				ProcessStatus: ps.Status,
				Online:        ps.Status == "running" || ps.Status == "starting",
				PID:           ps.PID,
				Source:        "process",
			}
			_ = database.Pool.QueryRow(context.Background(),
				`SELECT COALESCE(username, ''), COALESCE(first_name, ''), status, created_at
				 FROM bots WHERE id=$1`, ps.BotID).
				Scan(&b.Username, &b.FirstName, &b.Status, &b.CreatedAt)
			bots = append(bots, b)
		}
	}
	if bots == nil {
		bots = []AdminBotItem{}
	}
	c.JSON(http.StatusOK, bots)
}

// GetStats 系统统计报表
func (h *AdminHandler) GetStats(c *gin.Context) {
	var stats models.AdminStats

	// 用户统计
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*), COUNT(*) FILTER (WHERE role='admin') FROM users`).Scan(&stats.TotalUsers, &stats.AdminUsers)

	// 会员分布
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FILTER (WHERE plan='free'), COUNT(*) FILTER (WHERE plan='pro'), COUNT(*) FILTER (WHERE plan='enterprise') FROM users`).Scan(&stats.FreeUsers, &stats.ProUsers, &stats.EnterpriseUsers)

	// Bot 统计
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*), COUNT(*) FILTER (WHERE status='active') FROM bots`).Scan(&stats.TotalBots, &stats.ActiveBots)

	// 群组统计
	database.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM chats`).Scan(&stats.TotalChats)

	// 消息统计
	database.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM message_logs`).Scan(&stats.TotalMessages)

	// 24h 活跃用户（有消息日志的用户）
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(DISTINCT b.user_id) FROM bots b JOIN message_logs ml ON ml.bot_id = b.id WHERE ml.created_at > NOW() - INTERVAL '24 hours'`).Scan(&stats.ActiveUsers)

	c.JSON(http.StatusOK, stats)
}

// GetSettings 获取系统设置
func (h *AdminHandler) GetSettings(c *gin.Context) {
	rows, err := database.Pool.Query(context.Background(),
		`SELECT key, value FROM system_settings ORDER BY key`)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	settings := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			continue
		}
		settings[key] = value
	}
	c.JSON(http.StatusOK, settings)
}

// UpdateSettings 更新系统设置
func (h *AdminHandler) UpdateSettings(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		Settings []models.SystemSetting `json:"settings"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	for _, s := range req.Settings {
		database.Pool.Exec(context.Background(),
			`INSERT INTO system_settings (key, value, updated_by, updated_at)
			 VALUES ($1, $2, $3, NOW())
			 ON CONFLICT (key) DO UPDATE SET value=$2, updated_by=$3, updated_at=NOW()`,
			s.Key, s.Value, userID)
	}
	Audit(c, "admin.settings.update", "system_settings", "", map[string]interface{}{"count": len(req.Settings)})
	OKMessage(c, "设置已更新")
}

// DeleteUser 删除用户
func (h *AdminHandler) DeleteUser(c *gin.Context) {
	userID := c.Param("id")
	currentUserID := middleware.GetUserID(c)

	if userID == currentUserID {
		Error(c, http.StatusBadRequest, "不能删除自己")
		return
	}

	_, err := database.Pool.Exec(context.Background(),
		`DELETE FROM users WHERE id = $1`, userID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "删除失败")
		return
	}
	Audit(c, "admin.user.delete", "user", userID, nil)
	OKMessage(c, "用户已删除")
}

func (h *AdminHandler) GetAuditLogs(c *gin.Context) {
	limit := 100
	if raw := c.Query("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 500 {
			limit = parsed
		}
	}

	rows, err := database.Pool.Query(context.Background(),
		`SELECT al.id, al.actor_id, COALESCE(u.email, ''), al.action, al.target_type,
		        COALESCE(al.target_id, ''), al.detail, COALESCE(al.ip, ''),
		        COALESCE(al.user_agent, ''), al.created_at
		 FROM audit_logs al
		 LEFT JOIN users u ON u.id = al.actor_id
		 ORDER BY al.created_at DESC
		 LIMIT $1`, limit)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	type AuditLogItem struct {
		ID         int64                  `json:"id"`
		ActorID    *string                `json:"actor_id"`
		ActorEmail string                 `json:"actor_email"`
		Action     string                 `json:"action"`
		TargetType string                 `json:"target_type"`
		TargetID   string                 `json:"target_id"`
		Detail     map[string]interface{} `json:"detail"`
		IP         string                 `json:"ip"`
		UserAgent  string                 `json:"user_agent"`
		CreatedAt  time.Time              `json:"created_at"`
	}

	var logs []AuditLogItem
	for rows.Next() {
		var item AuditLogItem
		var detailBytes []byte
		if err := rows.Scan(&item.ID, &item.ActorID, &item.ActorEmail, &item.Action,
			&item.TargetType, &item.TargetID, &detailBytes, &item.IP, &item.UserAgent, &item.CreatedAt); err != nil {
			continue
		}
		if len(detailBytes) > 0 {
			_ = json.Unmarshal(detailBytes, &item.Detail)
		}
		if item.Detail == nil {
			item.Detail = map[string]interface{}{}
		}
		logs = append(logs, item)
	}
	if logs == nil {
		logs = []AuditLogItem{}
	}
	c.JSON(http.StatusOK, logs)
}

func (h *AdminHandler) GetHealth(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	dbStatus := "ok"
	if err := database.Pool.Ping(ctx); err != nil {
		dbStatus = "error"
	}
	redisStatus := "ok"
	if err := database.Redis.Ping(ctx).Err(); err != nil {
		redisStatus = "error"
	}

	var totalBots, activeBots, pausedBots, errorBots int
	_ = database.Pool.QueryRow(ctx,
		`SELECT COUNT(*),
		        COUNT(*) FILTER (WHERE status='active'),
		        COUNT(*) FILTER (WHERE status='paused'),
		        COUNT(*) FILTER (WHERE status='error')
		 FROM bots`).Scan(&totalBots, &activeBots, &pausedBots, &errorBots)

	var activeWorkers int
	rows, err := database.Pool.Query(ctx, `SELECT id FROM bots WHERE status='active'`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err == nil && h.engine != nil && h.engine.IsOnline(id) {
				activeWorkers++
			}
		}
	}

	stats := database.Pool.Stat()
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
		"database": gin.H{
			"status":               dbStatus,
			"open_connections":     stats.TotalConns(),
			"acquired_connections": stats.AcquiredConns(),
			"idle_connections":     stats.IdleConns(),
		},
		"redis": gin.H{"status": redisStatus},
		"bots": gin.H{
			"total":          totalBots,
			"active":         activeBots,
			"paused":         pausedBots,
			"error":          errorBots,
			"online_workers": activeWorkers,
		},
		"settings": gin.H{
			"registration_enabled": database.GetBoolSetting(ctx, "registration_enabled", false),
			"webhook_enabled":      database.GetBoolSetting(ctx, "bot_webhook_enabled", false),
			"webhook_domain":       database.GetSetting(ctx, "bot_webhook_domain", ""),
		},
		"time": time.Now().Format(time.RFC3339),
	})
}

func (h *AdminHandler) GetSkills(c *gin.Context) {
	defs := skills.ApplyCommandOverrides(context.Background(), database.Pool, h.registry.Definitions())
	type item struct {
		skills.SkillManifest
	}
	result := make([]item, 0, len(defs))
	for _, d := range defs {
		d.Enabled = database.GetBoolSetting(context.Background(), "skill_enabled."+d.ID, true)
		d.MinPlan = database.GetSetting(context.Background(), "skill_min_plan."+d.ID, defaultSkillMinPlan(d.Tier))
		d.Name = database.GetSetting(context.Background(), "skill_i18n."+d.ID+".name", d.Name)
		d.NameEn = database.GetSetting(context.Background(), "skill_i18n."+d.ID+".name_en", d.NameEn)
		d.Description = database.GetSetting(context.Background(), "skill_i18n."+d.ID+".description", d.Description)
		d.DescriptionEn = database.GetSetting(context.Background(), "skill_i18n."+d.ID+".description_en", d.DescriptionEn)
		d.CategoryName = database.GetSetting(context.Background(), "skill_i18n."+d.ID+".category_name", d.CategoryName)
		d.CategoryNameEn = database.GetSetting(context.Background(), "skill_i18n."+d.ID+".category_name_en", d.CategoryNameEn)
		result = append(result, item{
			SkillManifest: d,
		})
	}
	c.JSON(http.StatusOK, result)
}

func (h *AdminHandler) UpdateSkillI18n(c *gin.Context) {
	skillID := c.Param("id")
	if _, ok := h.registry.Get(skillID); !ok {
		Error(c, http.StatusNotFound, "技能不存在")
		return
	}
	var req struct {
		Name           string `json:"name"`
		NameEn         string `json:"name_en"`
		Description    string `json:"description"`
		DescriptionEn  string `json:"description_en"`
		CategoryName   string `json:"category_name"`
		CategoryNameEn string `json:"category_name_en"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Name) == "" {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, http.StatusInternalServerError, "保存失败")
		return
	}
	defer tx.Rollback(c.Request.Context())
	values := map[string]string{
		"name": req.Name, "name_en": req.NameEn,
		"description": req.Description, "description_en": req.DescriptionEn,
		"category_name": req.CategoryName, "category_name_en": req.CategoryNameEn,
	}
	for field, value := range values {
		key := "skill_i18n." + skillID + "." + field
		if _, err = tx.Exec(c.Request.Context(), `INSERT INTO system_settings(key,value,updated_by,updated_at) VALUES($1,$2,$3,NOW()) ON CONFLICT(key) DO UPDATE SET value=$2,updated_by=$3,updated_at=NOW()`, key, strings.TrimSpace(value), middleware.GetUserID(c)); err != nil {
			Error(c, http.StatusInternalServerError, "保存失败")
			return
		}
	}
	if err = tx.Commit(c.Request.Context()); err != nil {
		Error(c, http.StatusInternalServerError, "保存失败")
		return
	}
	Audit(c, "admin.skill.i18n.update", "skill", skillID, nil)
	OKMessage(c, "技能文案已更新")
}

// UpdateSkillCommand 更新技能命令级配置（说明/用法/示例/富文本开关）
// PUT /admin/skills/:id/commands/:cmd
func (h *AdminHandler) UpdateSkillCommand(c *gin.Context) {
	skillID := c.Param("id")
	cmdName := c.Param("cmd")

	skill, ok := h.registry.Get(skillID)
	if !ok {
		Error(c, http.StatusNotFound, "技能不存在")
		return
	}
	var target *skills.SkillCommand
	for _, cmd := range skill.Commands() {
		if cmd.Name == cmdName {
			cc := cmd
			target = &cc
			break
		}
	}
	if target == nil {
		Error(c, http.StatusNotFound, "命令不存在")
		return
	}

	var req struct {
		Description string   `json:"description"`
		Usage       string   `json:"usage"`
		Examples    []string `json:"examples"`
		RichText    bool     `json:"rich_text"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	// 空串/空数组存 NULL，表示恢复代码内置默认值
	var descVal, usageVal interface{}
	if s := strings.TrimSpace(req.Description); s != "" {
		descVal = s
	}
	if s := strings.TrimSpace(req.Usage); s != "" {
		usageVal = s
	}
	var examplesVal interface{}
	cleaned := make([]string, 0, len(req.Examples))
	for _, ex := range req.Examples {
		if e := strings.TrimSpace(ex); e != "" {
			cleaned = append(cleaned, e)
		}
	}
	if len(cleaned) > 0 {
		b, _ := json.Marshal(cleaned)
		examplesVal = string(b)
	}

	if descVal == nil && usageVal == nil && examplesVal == nil && !req.RichText {
		// 全部为默认值：删除覆盖记录
		_, err := database.Pool.Exec(context.Background(),
			`DELETE FROM skill_command_overrides WHERE skill_id=$1 AND command_name=$2`, skillID, cmdName)
		if err != nil {
			Error(c, http.StatusInternalServerError, "保存失败")
			return
		}
	} else {
		_, err := database.Pool.Exec(context.Background(),
			`INSERT INTO skill_command_overrides (skill_id, command_name, description, usage, examples, rich_text, updated_by, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
			 ON CONFLICT (skill_id, command_name) DO UPDATE SET
			   description=$3, usage=$4, examples=$5, rich_text=$6, updated_by=$7, updated_at=NOW()`,
			skillID, cmdName, descVal, usageVal, examplesVal, req.RichText, middleware.GetUserID(c))
		if err != nil {
			Error(c, http.StatusInternalServerError, "保存失败")
			return
		}
	}

	skills.InvalidateRichTextCache(skillID, cmdName)
	Audit(c, "admin.skill.command.update", "skill", skillID, map[string]interface{}{
		"command": cmdName, "rich_text": req.RichText,
		"description": req.Description, "usage": req.Usage, "examples": cleaned,
	})
	OKMessage(c, "命令配置已更新")
}

func (h *AdminHandler) UpdateSkill(c *gin.Context) {
	skillID := c.Param("id")
	if _, ok := h.registry.Get(skillID); !ok {
		Error(c, http.StatusNotFound, "技能不存在")
		return
	}
	var req struct {
		Enabled bool   `json:"enabled"`
		MinPlan string `json:"min_plan"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	if req.MinPlan == "" {
		req.MinPlan = "free"
	}
	if !validPlan(req.MinPlan) {
		Error(c, http.StatusBadRequest, "会员等级无效")
		return
	}
	value := "false"
	if req.Enabled {
		value = "true"
	}
	tx, err := database.Pool.Begin(context.Background())
	if err != nil {
		Error(c, http.StatusInternalServerError, "更新失败")
		return
	}
	defer tx.Rollback(context.Background())
	for key, val := range map[string]string{
		"skill_enabled." + skillID:  value,
		"skill_min_plan." + skillID: req.MinPlan,
	} {
		if _, err := tx.Exec(context.Background(),
			`INSERT INTO system_settings (key, value, updated_by, updated_at)
			 VALUES ($1, $2, $3, NOW())
			 ON CONFLICT (key) DO UPDATE SET value=$2, updated_by=$3, updated_at=NOW()`,
			key, val, middleware.GetUserID(c)); err != nil {
			Error(c, http.StatusInternalServerError, "更新失败")
			return
		}
	}
	if !req.Enabled {
		_, _ = tx.Exec(context.Background(),
			`UPDATE skill_instances SET enabled=false, updated_at=NOW() WHERE skill_id=$1`, skillID)
	}
	if err := tx.Commit(context.Background()); err != nil {
		Error(c, http.StatusInternalServerError, "更新失败")
		return
	}
	Audit(c, "admin.skill.update", "skill", skillID, map[string]interface{}{"enabled": req.Enabled, "min_plan": req.MinPlan})
	OKMessage(c, "技能状态已更新")
}

func defaultSkillMinPlan(tier string) string {
	switch tier {
	case "pro":
		return "pro"
	case "enterprise":
		return "enterprise"
	default:
		return "free"
	}
}

func validPlan(plan string) bool {
	return plan == "free" || plan == "pro" || plan == "enterprise"
}
