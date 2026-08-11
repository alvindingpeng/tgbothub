package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

type InteractionHandler struct{}

func NewInteractionHandler() *InteractionHandler { return &InteractionHandler{} }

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
		Meta: map[string]any{"name": "", "updated_by": "", "updated_at": ""},
		Commands: []json.RawMessage{}, Menus: []json.RawMessage{},
		Settings: map[string]any{
			"menu_button": map[string]any{"type": "commands", "text": "", "web_app_url": ""},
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
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM interaction_configs WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3`,
		middleware.GetTenantID(c), botID, chatID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusOK, emptyInteraction(botID, chatID))
		return
	}
	if err != nil {
		Error(c, http.StatusInternalServerError, "load interaction failed")
		return
	}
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
		if database.Pool.QueryRow(context.Background(), `SELECT checksum FROM interaction_configs WHERE bot_id=$1 AND chat_id=$2`, botID, chatID).Scan(&current) == nil && current != expected {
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
	_, _, ok = decodeInteraction(c, botID, chatID)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "issues": []any{}})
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
	c.JSON(http.StatusOK, gin.H{"version": version, "checksum": checksum})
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
	var req struct{ Version int `json:"version"` }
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
	_, err := database.Pool.Exec(context.Background(), `INSERT INTO interaction_configs(tenant_id,bot_id,chat_id,config,checksum,version,updated_by)
		VALUES($1,$2,$3,$4,$5,1,$6) ON CONFLICT(bot_id,chat_id) DO UPDATE SET config=$4,checksum=$5,version=interaction_configs.version+1,updated_by=$6,updated_at=NOW()`, middleware.GetTenantID(c), botID, chatID, raw, checksum, middleware.GetUserID(c))
	if err != nil {
		Error(c, http.StatusInternalServerError, "rollback interaction failed")
		return
	}
	Audit(c, "interaction.rollback", "chat", strconv.FormatInt(chatID, 10), map[string]any{"bot_id": botID, "source_version": req.Version})
	c.JSON(http.StatusOK, gin.H{"version": req.Version, "checksum": checksum})
}
