package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/skills"
)

type CommandHandler struct {
	registry *skills.SkillRegistry
	engine   *botengine.Engine
}

func NewCommandHandler(registry *skills.SkillRegistry, engine *botengine.Engine) *CommandHandler {
	return &CommandHandler{registry: registry, engine: engine}
}

// CommandSettingItem 命令设置项
type CommandSettingItem struct {
	SkillID     string `json:"skill_id"`
	CommandName string `json:"command_name"`
	Description string `json:"description"`
	AdminOnly   bool   `json:"admin_only"`
	Visible     bool   `json:"visible"`
	InMenu      bool   `json:"in_menu"`
}

// GetCommands 获取所有命令及其设置
func (h *CommandHandler) GetCommands(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatIDStr := c.Param("chatId")

	if !h.verifyBotOwnership(botID, userID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "chat_id 无效"})
		return
	}

	// 从技能注册中心获取所有命令定义
	defs := h.registry.Definitions()
	var result []CommandSettingItem

	// 从数据库获取已保存的覆盖设置
	settingsMap := make(map[string]CommandSettingItem)
	rows, err := database.Pool.Query(context.Background(),
		`SELECT skill_id, command_name, admin_only, visible, in_menu FROM command_settings
		 WHERE bot_id=$1 AND chat_id=$2`, botID, chatID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var s CommandSettingItem
			if err := rows.Scan(&s.SkillID, &s.CommandName, &s.AdminOnly, &s.Visible, &s.InMenu); err == nil {
				settingsMap[s.CommandName] = s
			}
		}
	}

	// 合并：技能定义 + DB 覆盖
	for _, def := range defs {
		for _, cmd := range def.Commands {
			item := CommandSettingItem{
				SkillID:     def.ID,
				CommandName: cmd.Name,
				Description: cmd.Description,
				AdminOnly:   cmd.AdminOnly,
				Visible:     true,
				InMenu:      true,
			}
			// DB 覆盖
			if dbSetting, ok := settingsMap[cmd.Name]; ok {
				item.AdminOnly = dbSetting.AdminOnly
				item.Visible = dbSetting.Visible
				item.InMenu = dbSetting.InMenu
			}
			result = append(result, item)
		}
	}

	if result == nil {
		result = []CommandSettingItem{}
	}
	c.JSON(http.StatusOK, result)
}

// UpdateCommands 批量更新命令设置
func (h *CommandHandler) UpdateCommands(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatIDStr := c.Param("chatId")

	if !h.verifyBotOwnership(botID, userID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "chat_id 无效"})
		return
	}

	var req struct {
		Commands []CommandSettingItem `json:"commands"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	for _, cmd := range req.Commands {
		_, err := database.Pool.Exec(context.Background(),
			`INSERT INTO command_settings (bot_id, chat_id, skill_id, command_name, admin_only, visible, in_menu)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)
			 ON CONFLICT (bot_id, chat_id, command_name) DO UPDATE SET
			   admin_only=$5, visible=$6, in_menu=$7, updated_at=NOW()`,
			botID, chatID, cmd.SkillID, cmd.CommandName, cmd.AdminOnly, cmd.Visible, cmd.InMenu)
		if err != nil {
			log.Printf("⚠️ 更新命令设置失败 %s: %v", cmd.CommandName, err)
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "更新成功"})
}

// SyncCommands 同步命令到 Telegram setMyCommands
func (h *CommandHandler) SyncCommands(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatIDStr := c.Param("chatId")

	if !h.verifyBotOwnership(botID, userID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "chat_id 无效"})
		return
	}

	// 获取命令设置 — 先从 DB 查，如果没有则从技能定义获取
	dbSettings := make(map[string]struct {
		adminOnly bool
		visible   bool
		inMenu    bool
	})
	rows, err := database.Pool.Query(context.Background(),
		`SELECT command_name, admin_only, visible, in_menu FROM command_settings
		 WHERE bot_id=$1 AND chat_id=$2`, botID, chatID)
	if err == nil {
		for rows.Next() {
			var name string
			var adminOnly, visible, inMenu bool
			if rows.Scan(&name, &adminOnly, &visible, &inMenu) == nil {
				dbSettings[name] = struct {
					adminOnly bool
					visible   bool
					inMenu    bool
				}{adminOnly, visible, inMenu}
			}
		}
		rows.Close()
	}

	// 从技能定义获取所有命令，合并 DB 覆盖
	var userCmds, adminCmds []map[string]interface{}
	defs := h.registry.Definitions()
	for _, def := range defs {
		for _, cmd := range def.Commands {
			adminOnly := cmd.AdminOnly
			visible := true
			inMenu := true
			if db, ok := dbSettings[cmd.Name]; ok {
				adminOnly = db.adminOnly
				visible = db.visible
				inMenu = db.inMenu
			}
			if !visible || !inMenu {
				continue
			}
			entry := map[string]interface{}{
				"command":     cmd.Name,
				"description": cmd.Description,
			}
			if adminOnly {
				adminCmds = append(adminCmds, entry)
			} else {
				userCmds = append(userCmds, entry)
			}
		}
	}

	// 通过 IPC 调用 worker 同步命令
	resp, err := h.engine.IPCSyncCommands(botID, botengine.IPCSyncCommandsRequest{
		ChatID:    chatID,
		UserCmds:  userCmds,
		AdminCmds: adminCmds,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "同步失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":    resp.Message,
		"user_cmds":  resp.UserCmds,
		"admin_cmds": resp.AdminCmds,
	})
}

// GetButtonPanel 获取按钮面板配置
func (h *CommandHandler) GetButtonPanel(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatIDStr := c.Param("chatId")

	if !h.verifyBotOwnership(botID, userID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "chat_id 无效"})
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

	if !h.verifyBotOwnership(botID, userID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "chat_id 无效"})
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
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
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

	c.JSON(http.StatusOK, gin.H{"message": "保存成功"})
}

func (h *CommandHandler) verifyBotOwnership(botID, userID string) bool {
	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT user_id FROM bots WHERE id = $1`, botID).Scan(&ownerID)
	if err != nil {
		return false
	}
	return ownerID == userID
}

// 避免未使用导入
var _ = fmt.Sprintf
