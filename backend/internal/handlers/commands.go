package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/skills"
)

type CommandHandler struct {
	registry *skills.SkillRegistry
	engine   menuSyncer
}

func NewCommandHandler(registry *skills.SkillRegistry, engine *botengine.Engine) *CommandHandler {
	return &CommandHandler{registry: registry, engine: engine}
}

// CommandSettingItem 命令设置项
type CommandSettingItem struct {
	SkillName    string `json:"skill_name"`
	SkillNameEn  string `json:"skill_name_en"`
	SkillID      string `json:"skill_id"`
	CommandName  string `json:"command_name"`
	Description  string `json:"description"`
	AdminOnly    bool   `json:"admin_only"`
	Visible      bool   `json:"visible"`
	InMenu       bool   `json:"in_menu"`
	SkillEnabled bool   `json:"skill_enabled"` // 该技能在本群是否已启用
}

// GetCommands 获取所有命令及其设置
func (h *CommandHandler) GetCommands(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatIDStr := c.Param("chatId")

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return
	}
	if !AuthorizeChat(c, userID, botID, chatID) {
		return
	}

	items, err := commandCatalog(h.registry, botID, chatID)
	if err != nil {
		Error(c, 500, "读取命令配置失败")
		return
	}
	c.JSON(200, items)
}

func commandCatalog(registry *skills.SkillRegistry, botID string, chatID int64) ([]CommandSettingItem, error) {
	// 从技能注册中心获取所有命令定义（合并管理后台的命令级文案覆盖）
	defs := skills.ApplyCommandOverrides(context.Background(), database.Pool, registry.Definitions())
	// Registry definitions come from a map; keep newly enabled skills in a stable menu order.
	sort.Slice(defs, func(i, j int) bool { return defs[i].ID < defs[j].ID })
	var result []CommandSettingItem

	// 从数据库获取已保存的覆盖设置
	settingsMap := make(map[string]CommandSettingItem)
	rows, err := database.Pool.Query(context.Background(),
		`SELECT skill_id, command_name, admin_only, visible, in_menu FROM command_settings
		 WHERE bot_id=$1 AND chat_id=$2`, botID, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item CommandSettingItem
		if err := rows.Scan(&item.SkillID, &item.CommandName, &item.AdminOnly, &item.Visible, &item.InMenu); err != nil {
			return nil, err
		}
		settingsMap[item.CommandName] = item
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	plan := userPlanForBot(botID)
	enabledSkills := map[string]bool{}
	rows, err = database.Pool.Query(context.Background(), `SELECT i.skill_id,COALESCE(p.value,'')
	FROM skill_instances i
	LEFT JOIN system_settings e ON e.key='skill_enabled.'||i.skill_id
	LEFT JOIN system_settings p ON p.key='skill_min_plan.'||i.skill_id
	WHERE i.bot_id=$1 AND i.chat_id=$2 AND i.enabled AND COALESCE(e.value::boolean,true)`, botID, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, min string
		if err := rows.Scan(&id, &min); err != nil {
			return nil, err
		}
		skill, ok := registry.Get(id)
		if !ok {
			continue
		}
		if min == "" {
			min = defaultSkillMinPlan(skill.Manifest().Tier)
		}
		enabledSkills[id] = planAllows(plan, min)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}

	// 合并：技能定义 + DB 覆盖
	for _, def := range defs {
		for _, cmd := range def.Commands {
			item := CommandSettingItem{
				SkillID: def.ID, SkillName: def.Name, SkillNameEn: def.NameEn,
				CommandName:  cmd.Name,
				Description:  cmd.Description,
				AdminOnly:    cmd.AdminOnly,
				Visible:      true,
				InMenu:       true,
				SkillEnabled: enabledSkills[def.ID],
			}
			// DB 覆盖
			if dbSetting, ok := settingsMap[cmd.Name]; ok {
				item.AdminOnly = cmd.AdminOnly || dbSetting.AdminOnly
				item.Visible = dbSetting.Visible
				item.InMenu = dbSetting.InMenu
			}
			result = append(result, item)
		}
	}

	if result == nil {
		result = []CommandSettingItem{}
	}
	return result, nil
}

// UpdateCommands 批量更新命令设置
func (h *CommandHandler) UpdateCommands(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatIDStr := c.Param("chatId")

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return
	}
	if !AuthorizeChat(c, userID, botID, chatID) {
		return
	}

	var req struct {
		Commands []CommandSettingItem `json:"commands"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, 500, "无法更新命令")
		return
	}
	defer tx.Rollback(context.Background())
	for _, cmd := range req.Commands {
		def, ok := h.registry.CommandRegistry().Get(cmd.CommandName)
		if !ok || def.SkillID != cmd.SkillID {
			Error(c, 400, "技能与命令不匹配")
			return
		}
		cmd.AdminOnly = cmd.AdminOnly || def.AdminOnly
		_, err := tx.Exec(c.Request.Context(),
			`INSERT INTO command_settings (bot_id, chat_id, skill_id, command_name, admin_only, visible, in_menu)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)
			 ON CONFLICT (bot_id, chat_id, command_name) DO UPDATE SET
			   admin_only=$5, visible=$6, in_menu=$7, updated_at=NOW()`,
			botID, chatID, cmd.SkillID, cmd.CommandName, cmd.AdminOnly, cmd.Visible, cmd.InMenu)
		if err != nil {
			Error(c, 500, "命令更新失败")
			return
		}
	}
	if err := commitMenuChange(c, tx, botID, chatID); err != nil {
		Error(c, 500, "菜单同步任务保存失败")
		return
	}

	OKMessage(c, "更新成功")
}

// SyncCommands 同步命令到 Telegram setMyCommands
func (h *CommandHandler) SyncCommands(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatIDStr := c.Param("chatId")

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return
	}
	if !AuthorizeChat(c, userID, botID, chatID) {
		return
	}

	var version int
	var checksum string
	var config interactionConfig
	err = database.Pool.QueryRow(c, `SELECT version,checksum,config FROM interaction_versions WHERE bot_id=$1 AND chat_id=$2 AND status='published' ORDER BY version DESC LIMIT 1`, botID, chatID).Scan(&version, &checksum, &config)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		Error(c, 500, "读取发布版本失败")
		return
	}
	items, err := commandCatalog(h.registry, botID, chatID)
	if err != nil {
		Error(c, 500, "读取命令配置失败")
		return
	}
	userCmds, adminCmds := publishedMenus(config.Commands, items)
	resp, err := h.engine.IPCSyncCommands(botID, botengine.IPCSyncCommandsRequest{
		ChatID: chatID, Version: version, Checksum: checksum, UserCmds: userCmds, AdminCmds: adminCmds,
	})
	if err != nil || resp == nil || !resp.Success || resp.Version != version || resp.Checksum != checksum {
		Error(c, 502, "菜单同步未确认")
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": resp.Message, "user_cmds": resp.UserCmds, "admin_cmds": resp.AdminCmds})
}

func legacyMenus(items []CommandSettingItem) (userCmds, adminCmds []map[string]interface{}) {
	for _, cmd := range items {
		if !cmd.SkillEnabled || !cmd.Visible || !cmd.InMenu {
			continue
		}
		entry := map[string]interface{}{"command": cmd.CommandName, "description": cmd.Description}
		if cmd.AdminOnly {
			adminCmds = append(adminCmds, entry)
		} else {
			userCmds = append(userCmds, entry)
		}
	}
	// Telegram scope 为覆盖制：命中 chat_administrators 后 chat scope 对管理员不再生效。
	// 因此管理员 scope 必须推送「普通命令 + 管理员专属命令」的并集，否则管理员看不到普通命令。
	adminCmds = append(append([]map[string]interface{}{}, userCmds...), adminCmds...)

	return userCmds, adminCmds
}

// GetButtonPanel 获取按钮面板配置
func (h *CommandHandler) GetButtonPanel(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatIDStr := c.Param("chatId")

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return
	}
	if !AuthorizeChat(c, userID, botID, chatID) {
		return
	}

	var enabled bool
	var buttonsJSON []byte
	err = database.Pool.QueryRow(context.Background(),
		`SELECT enabled, buttons FROM button_panels WHERE bot_id=$1 AND chat_id=$2`,
		botID, chatID).Scan(&enabled, &buttonsJSON)

	if err != nil {
		// 没有记录，返回默认值
		c.JSON(http.StatusOK, gin.H{
			"enabled": false,
			"buttons": []interface{}{},
		})
		return
	}

	var buttons interface{}
	json.Unmarshal(buttonsJSON, &buttons)
	if buttons == nil {
		buttons = []interface{}{}
	}

	c.JSON(http.StatusOK, gin.H{
		"enabled": enabled,
		"buttons": buttons,
	})
}

// UpdateButtonPanel 更新按钮面板配置
func (h *CommandHandler) UpdateButtonPanel(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatIDStr := c.Param("chatId")

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "chat_id 无效")
		return
	}
	if !AuthorizeChat(c, userID, botID, chatID) {
		return
	}

	var req struct {
		Enabled bool `json:"enabled"`
		Buttons []struct {
			Command string `json:"command"`
			Label   string `json:"label"`
			Row     int    `json:"row"`
		} `json:"buttons"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	buttonsJSON, _ := json.Marshal(req.Buttons)

	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO button_panels (bot_id, chat_id, enabled, buttons)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (bot_id, chat_id) DO UPDATE SET
		   enabled=$3, buttons=$4, updated_at=NOW()`,
		botID, chatID, req.Enabled, string(buttonsJSON))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败: " + err.Error()})
		return
	}

	OKMessage(c, "保存成功")
}

// 避免未使用导入
var _ = fmt.Sprintf
