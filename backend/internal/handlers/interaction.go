package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

type InteractionHandler struct{ engine *botengine.Engine }

func NewInteractionHandler(engine *botengine.Engine) *InteractionHandler {
	return &InteractionHandler{engine: engine}
}

type interactionConfig struct {
	SchemaVersion int               `json:"schema_version"`
	BotID         string            `json:"bot_id"`
	ChatID        int64             `json:"chat_id"`
	Meta          map[string]any    `json:"meta"`
	Commands      []json.RawMessage `json:"commands"`
	Menus         []json.RawMessage `json:"menus"`
	Settings      map[string]any    `json:"settings"`
}

func interactionChecksum(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func interactionScope(c *gin.Context) (string, int64, bool) {
	botID := c.Param("id")
	chatID, err := strconv.ParseInt(c.Param("chatId"), 10, 64)
	if err != nil {
		Error(c, http.StatusBadRequest, "invalid chat_id")
		return "", 0, false
	}
	if !AuthorizeChat(c, middleware.GetUserID(c), botID, chatID) {
		return "", 0, false
	}
	return botID, chatID, true
}

func emptyInteraction(botID string, chatID int64) interactionConfig {
	return interactionConfig{
		SchemaVersion: 1, BotID: botID, ChatID: chatID,
		Meta:     map[string]any{"name": "", "updated_by": "", "updated_at": ""},
		Commands: []json.RawMessage{}, Menus: []json.RawMessage{},
		Settings: map[string]any{
			"menu_button":        map[string]any{"type": "commands", "text": "", "web_app_url": ""},
			"callback_ttl_hours": 24,
			"fallback":           map[string]any{"enabled": false, "text": ""},
		},
	}
}

func decodeInteraction(c *gin.Context, botID string, chatID int64) (interactionConfig, []byte, bool) {
	var cfg interactionConfig
	if c.ShouldBindJSON(&cfg) != nil {
		Error(c, http.StatusBadRequest, "invalid interaction config")
		return cfg, nil, false
	}
	if cfg.SchemaVersion == 0 {
		cfg.SchemaVersion = 1
	}
	cfg.BotID, cfg.ChatID = botID, chatID
	if cfg.Meta == nil {
		cfg.Meta = map[string]any{}
	}
	cfg.Meta["updated_by"] = middleware.GetUserID(c)
	cfg.Meta["updated_at"] = time.Now().UTC().Format(time.RFC3339)
	if cfg.Commands == nil {
		cfg.Commands = []json.RawMessage{}
	}
	if cfg.Menus == nil {
		cfg.Menus = []json.RawMessage{}
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		Error(c, http.StatusBadRequest, "invalid interaction config")
		return cfg, nil, false
	}
	return cfg, raw, true
}

func (h *InteractionHandler) Get(c *gin.Context) {
	botID, chatID, ok := interactionScope(c)
	if !ok {
		return
	}
	var raw []byte
	var checksum string
	var version int
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config,checksum,version FROM interaction_configs WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3`,
		middleware.GetTenantID(c), botID, chatID).Scan(&raw, &checksum, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusOK, emptyInteraction(botID, chatID))
		return
	}
	if err != nil {
		Error(c, http.StatusInternalServerError, "load interaction failed")
		return
	}
	c.Header("ETag", `"`+checksum+`"`)
	c.Header("X-Interaction-Version", strconv.Itoa(version))
	c.Data(http.StatusOK, "application/json", raw)
}

func (h *InteractionHandler) Save(c *gin.Context) {
	botID, chatID, ok := interactionScope(c)
	if !ok {
		return
	}
	_, raw, ok := decodeInteraction(c, botID, chatID)
	if !ok {
		return
	}
	checksum := interactionChecksum(raw)
	if expected := c.GetHeader("If-Match"); expected != "" {
		var current string
		if database.Pool.QueryRow(context.Background(), `SELECT checksum FROM interaction_configs WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3`, middleware.GetTenantID(c), botID, chatID).Scan(&current) == nil && current != expected {
			Error(c, http.StatusConflict, "interaction draft changed")
			return
		}
	}
	var version int
	err := database.Pool.QueryRow(context.Background(), `INSERT INTO interaction_configs(tenant_id,bot_id,chat_id,config,checksum,version,updated_by)
		VALUES($1,$2,$3,$4,$5,1,$6) ON CONFLICT(bot_id,chat_id) DO UPDATE SET config=$4,checksum=$5,version=interaction_configs.version+1,updated_by=$6,updated_at=NOW()
		RETURNING version`, middleware.GetTenantID(c), botID, chatID, raw, checksum, middleware.GetUserID(c)).Scan(&version)
	if err != nil {
		Error(c, http.StatusInternalServerError, "save interaction failed")
		return
	}
	Audit(c, "interaction.save", "chat", strconv.FormatInt(chatID, 10), map[string]any{"bot_id": botID, "version": version})
	c.JSON(http.StatusOK, gin.H{"checksum": checksum, "version": version})
}

func (h *InteractionHandler) Validate(c *gin.Context) {
	botID, chatID, ok := interactionScope(c)
	if !ok {
		return
	}
	cfg, _, ok := decodeInteraction(c, botID, chatID)
	if !ok {
		return
	}
	issues := validateInteractionConfig(cfg)
	c.JSON(http.StatusOK, gin.H{"ok": len(issues) == 0, "issues": issues})
}

var studioCommandName = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

func validateInteractionConfig(cfg interactionConfig) []gin.H {
	issues := make([]gin.H, 0)
	seen := map[string]bool{}
	for index, raw := range cfg.Commands {
		var cmd struct {
			Name     string            `json:"name"`
			Enabled  bool              `json:"enabled"`
			MenuOnly bool              `json:"menu_only"`
			Actions  []json.RawMessage `json:"actions"`
		}
		path := fmt.Sprintf("commands[%d]", index)
		if json.Unmarshal(raw, &cmd) != nil {
			issues = append(issues, validationIssue("error", "invalid_command", path, "命令格式无效", "Invalid command"))
			continue
		}
		name := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(cmd.Name), "/"))
		if !studioCommandName.MatchString(name) {
			issues = append(issues, validationIssue("error", "invalid_command_name", path+".name", "命令名只能包含小写字母、数字和下划线，最长 32 位", "Use lowercase letters, numbers and underscores, up to 32 characters"))
		}
		if seen[name] {
			issues = append(issues, validationIssue("error", "duplicate_command", path+".name", "命令名重复", "Duplicate command name"))
		}
		seen[name] = true
		if cmd.Enabled && !cmd.MenuOnly && len(cmd.Actions) == 0 {
			issues = append(issues, validationIssue("error", "missing_actions", path+".actions", "自定义命令至少需要一个动作", "A custom command needs at least one action"))
		}
	}
	return issues
}

func validationIssue(severity, code, path, message, messageEn string) gin.H {
	return gin.H{"severity": severity, "code": code, "path": path, "message": message, "message_en": messageEn}
}

func (h *InteractionHandler) Publish(c *gin.Context) {
	botID, chatID, ok := interactionScope(c)
	if !ok {
		return
	}
	var req struct {
		Note   string            `json:"note"`
		Config interactionConfig `json:"config"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, http.StatusBadRequest, "invalid publish request")
		return
	}
	req.Config.BotID, req.Config.ChatID = botID, chatID
	if req.Config.SchemaVersion == 0 {
		req.Config.SchemaVersion = 1
	}
	if issues := validateInteractionConfig(req.Config); len(issues) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "interaction validation failed", "issues": issues})
		return
	}
	raw, err := json.Marshal(req.Config)
	if err != nil {
		Error(c, http.StatusBadRequest, "invalid interaction config")
		return
	}
	checksum := interactionChecksum(raw)
	tx, err := database.Pool.Begin(context.Background())
	if err != nil {
		Error(c, http.StatusInternalServerError, "publish interaction failed")
		return
	}
	defer tx.Rollback(context.Background())
	_, err = tx.Exec(context.Background(), `SELECT pg_advisory_xact_lock(hashtext($1))`, botID+":"+strconv.FormatInt(chatID, 10))
	var version int
	if err == nil {
		err = tx.QueryRow(context.Background(), `SELECT COALESCE(MAX(version),0)+1 FROM interaction_versions WHERE bot_id=$1 AND chat_id=$2`, botID, chatID).Scan(&version)
	}
	if err == nil {
		_, err = tx.Exec(context.Background(), `UPDATE interaction_versions SET status='superseded' WHERE bot_id=$1 AND chat_id=$2 AND status='published'`, botID, chatID)
	}
	if err == nil {
		_, err = tx.Exec(context.Background(), `INSERT INTO interaction_versions(tenant_id,bot_id,chat_id,version,status,config,note,checksum,created_by,published_at)
			VALUES($1,$2,$3,$4,'published',$5,$6,$7,$8,NOW())`, middleware.GetTenantID(c), botID, chatID, version, raw, req.Note, checksum, middleware.GetUserID(c))
	}
	if err == nil {
		_, err = tx.Exec(context.Background(), `INSERT INTO interaction_configs(tenant_id,bot_id,chat_id,config,checksum,version,updated_by)
			VALUES($1,$2,$3,$4,$5,1,$6) ON CONFLICT(bot_id,chat_id) DO UPDATE SET config=$4,checksum=$5,version=interaction_configs.version+1,updated_by=$6,updated_at=NOW()`, middleware.GetTenantID(c), botID, chatID, raw, checksum, middleware.GetUserID(c))
	}
	if err != nil || tx.Commit(context.Background()) != nil {
		Error(c, http.StatusInternalServerError, "publish interaction failed")
		return
	}
	Audit(c, "interaction.publish", "chat", strconv.FormatInt(chatID, 10), map[string]any{"bot_id": botID, "version": version})
	syncWarning := h.syncTelegramCommands(botID, chatID, req.Config.Commands)
	c.JSON(http.StatusOK, gin.H{"version": version, "checksum": checksum, "sync_warning": syncWarning})
}

func (h *InteractionHandler) syncTelegramCommands(botID string, chatID int64, commands []json.RawMessage) string {
	if h.engine == nil {
		return "worker sync unavailable"
	}
	var users, admins []map[string]interface{}
	for _, raw := range commands {
		var cmd struct {
			Name          string `json:"name"`
			Description   string `json:"description"`
			DescriptionEn string `json:"description_en"`
			Enabled       bool   `json:"enabled"`
			Scope         struct {
				Visibility string `json:"visibility"`
				Visible    bool   `json:"visible"`
				InMenu     bool   `json:"in_menu"`
			} `json:"scope"`
		}
		if json.Unmarshal(raw, &cmd) != nil || !cmd.Enabled || !cmd.Scope.Visible || !cmd.Scope.InMenu {
			continue
		}
		name := strings.TrimPrefix(strings.TrimSpace(cmd.Name), "/")
		if name == "" {
			continue
		}
		description := strings.TrimSpace(cmd.Description)
		if description == "" {
			description = strings.TrimSpace(cmd.DescriptionEn)
		}
		if description == "" {
			description = name
		}
		entry := map[string]interface{}{"command": name, "description": description}
		if cmd.Scope.Visibility == "admin" {
			admins = append(admins, entry)
		} else {
			users = append(users, entry)
		}
	}
	admins = append(append([]map[string]interface{}{}, users...), admins...)
	if _, err := h.engine.IPCSyncCommands(botID, botengine.IPCSyncCommandsRequest{ChatID: chatID, UserCmds: users, AdminCmds: admins}); err != nil {
		return err.Error()
	}
	return ""
}

func (h *InteractionHandler) Versions(c *gin.Context) {
	botID, chatID, ok := interactionScope(c)
	if !ok {
		return
	}
	rows, err := database.Pool.Query(context.Background(), `SELECT version,status,note,created_by,created_at,published_at,checksum
		FROM interaction_versions WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3 ORDER BY version DESC`, middleware.GetTenantID(c), botID, chatID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "list interaction versions failed")
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var version int
		var status, note, checksum string
		var createdBy any
		var createdAt time.Time
		var publishedAt *time.Time
		if rows.Scan(&version, &status, &note, &createdBy, &createdAt, &publishedAt, &checksum) == nil {
			items = append(items, gin.H{"version": version, "status": status, "note": note, "created_by": createdBy, "created_at": createdAt, "published_at": publishedAt, "checksum": checksum})
		}
	}
	c.JSON(http.StatusOK, items)
}

func (h *InteractionHandler) Rollback(c *gin.Context) {
	botID, chatID, ok := interactionScope(c)
	if !ok {
		return
	}
	var req struct {
		Version int `json:"version"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Version < 1 {
		Error(c, http.StatusBadRequest, "invalid version")
		return
	}
	var raw []byte
	if database.Pool.QueryRow(context.Background(), `SELECT config FROM interaction_versions WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3 AND version=$4`, middleware.GetTenantID(c), botID, chatID, req.Version).Scan(&raw) != nil {
		Error(c, http.StatusNotFound, "interaction version not found")
		return
	}
	checksum := interactionChecksum(raw)
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, http.StatusInternalServerError, "rollback interaction failed")
		return
	}
	defer tx.Rollback(c.Request.Context())
	_, err = tx.Exec(c.Request.Context(), `SELECT pg_advisory_xact_lock(hashtext($1))`, botID+":"+strconv.FormatInt(chatID, 10))
	var newVersion int
	if err == nil {
		err = tx.QueryRow(c.Request.Context(), `SELECT COALESCE(MAX(version),0)+1 FROM interaction_versions WHERE bot_id=$1 AND chat_id=$2`, botID, chatID).Scan(&newVersion)
	}
	if err == nil {
		_, err = tx.Exec(c.Request.Context(), `UPDATE interaction_versions SET status='superseded' WHERE bot_id=$1 AND chat_id=$2 AND status='published'`, botID, chatID)
	}
	if err == nil {
		_, err = tx.Exec(c.Request.Context(), `INSERT INTO interaction_versions(tenant_id,bot_id,chat_id,version,status,config,note,checksum,created_by,published_at) VALUES($1,$2,$3,$4,'published',$5,$6,$7,$8,NOW())`, middleware.GetTenantID(c), botID, chatID, newVersion, raw, fmt.Sprintf("Rollback from v%d", req.Version), checksum, middleware.GetUserID(c))
	}
	if err == nil {
		_, err = tx.Exec(c.Request.Context(), `INSERT INTO interaction_configs(tenant_id,bot_id,chat_id,config,checksum,version,updated_by) VALUES($1,$2,$3,$4,$5,1,$6) ON CONFLICT(bot_id,chat_id) DO UPDATE SET config=$4,checksum=$5,version=interaction_configs.version+1,updated_by=$6,updated_at=NOW()`, middleware.GetTenantID(c), botID, chatID, raw, checksum, middleware.GetUserID(c))
	}
	if err != nil || tx.Commit(c.Request.Context()) != nil {
		Error(c, http.StatusInternalServerError, "rollback interaction failed")
		return
	}
	var restored interactionConfig
	_ = json.Unmarshal(raw, &restored)
	syncWarning := h.syncTelegramCommands(botID, chatID, restored.Commands)
	Audit(c, "interaction.rollback", "chat", strconv.FormatInt(chatID, 10), map[string]any{"bot_id": botID, "source_version": req.Version, "version": newVersion})
	c.JSON(http.StatusOK, gin.H{"version": newVersion, "checksum": checksum, "sync_warning": syncWarning})
}
