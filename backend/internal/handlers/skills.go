package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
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
	defs := h.registry.Definitions()
	c.JSON(http.StatusOK, defs)
}

// GetInstances 获取某个群组的技能实例列表
func (h *SkillHandler) GetInstances(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatID := c.Param("chatId")

	// 验证 bot 所有权
	if !h.verifyBotOwnership(botID, userID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, bot_id, chat_id, skill_id, config, enabled, created_at
		 FROM skill_instances WHERE bot_id = $1 AND chat_id = $2`, botID, chatID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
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
	chatID := c.Param("chatId")
	skillID := c.Param("skillId")

	// 验证 bot 所有权
	if !h.verifyBotOwnership(botID, userID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	// 验证技能存在
	if _, ok := h.registry.Get(skillID); !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "技能不存在"})
		return
	}

	var req models.ToggleSkillRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	configJSON, _ := json.Marshal(req.Config)

	var si models.SkillInstance
	err := database.Pool.QueryRow(context.Background(),
		`INSERT INTO skill_instances (bot_id, chat_id, skill_id, config, enabled)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (bot_id, chat_id, skill_id)
		 DO UPDATE SET config = $4, enabled = $5, updated_at = NOW()
		 RETURNING id, bot_id, chat_id, skill_id, config, enabled, created_at`,
		botID, chatID, skillID, configJSON, req.Enabled).
		Scan(&si.ID, &si.BotID, &si.ChatID, &si.SkillID, &configJSON, &si.Enabled, &si.CreatedAt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败: " + err.Error()})
		return
	}

	if configJSON != nil {
		_ = json.Unmarshal(configJSON, &si.Config)
	}

	c.JSON(http.StatusOK, si)
}

// UpdateConfig 更新技能配置
func (h *SkillHandler) UpdateConfig(c *gin.Context) {
	userID := middleware.GetUserID(c)
	botID := c.Param("id")
	chatID := c.Param("chatId")
	skillID := c.Param("skillId")

	if !h.verifyBotOwnership(botID, userID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}

	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	configJSON, _ := json.Marshal(req)

	_, err := database.Pool.Exec(context.Background(),
		`UPDATE skill_instances SET config = $4, updated_at = NOW()
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = $3`,
		botID, chatID, skillID, configJSON)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "配置已更新"})
}

// verifyBotOwnership 验证 bot 所有权
func (h *SkillHandler) verifyBotOwnership(botID, userID string) bool {
	var ownerID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT user_id FROM bots WHERE id = $1`, botID).Scan(&ownerID)
	if err != nil {
		return false
	}
	return ownerID == userID
}
