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
	"github.com/telegrambothub/backend/internal/outbox"
	"github.com/telegrambothub/backend/internal/ruleengine"
	"github.com/telegrambothub/backend/internal/skills"
)

type menuSyncer interface {
	IPCSyncCommands(string, botengine.IPCSyncCommandsRequest) (*botengine.IPCSyncCommandsResponse, error)
}

type InteractionHandler struct {
	engine   menuSyncer
	registry *skills.SkillRegistry
}

const skillSyncEvent = "skill.commands.sync"

const interactionSyncEvent = "interaction.commands.sync"

type interactionSyncPayload struct {
	TenantID        string            `json:"tenant_id"`
	BotID           string            `json:"bot_id"`
	ChatID          int64             `json:"chat_id"`
	Version         int               `json:"version"`
	PreviousVersion int               `json:"previous_version"`
	Checksum        string            `json:"checksum"`
	Commands        []json.RawMessage `json:"commands"`
}

func NewInteractionHandler(engine *botengine.Engine, registry *skills.SkillRegistry) *InteractionHandler {
	return &InteractionHandler{engine: engine, registry: registry}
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
	if !AuthorizeWorkspace(c, PermissionEdit) {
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
	issues := append(validateInteractionConfig(cfg), interactionSkillIssues(c, cfg)...)
	c.JSON(http.StatusOK, gin.H{"ok": len(issues) == 0, "issues": issues})
}

var studioCommandName = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

type studioFlow struct {
	Path, Label string
	Actions     []ruleengine.Action
}

func studioFlows(cfg interactionConfig) ([]studioFlow, []ruleengine.CommandPolicy, error) {
	var flows []studioFlow
	policies := make([]ruleengine.CommandPolicy, 0, len(cfg.Commands))
	for n, raw := range cfg.Commands {
		var cmd struct {
			ruleengine.CommandPolicy
			Actions []ruleengine.Action
		}
		if err := json.Unmarshal(raw, &cmd); err != nil {
			return nil, nil, err
		}
		policies = append(policies, cmd.CommandPolicy)
		if cmd.Enabled && !cmd.MenuOnly {
			flows = append(flows, studioFlow{fmt.Sprintf("commands[%d].actions", n), "/" + cmd.Name, cmd.Actions})
		}
	}
	for n, raw := range cfg.Menus {
		var menu struct {
			Enabled bool
			Title   string
			OnEnter []ruleengine.Action `json:"on_enter"`
			Buttons []struct {
				Text     string
				Enabled  bool
				Behavior struct {
					Type string
					Run  struct{ Actions []ruleengine.Action } `json:"run_actions"`
				}
			}
		}
		if err := json.Unmarshal(raw, &menu); err != nil {
			return nil, nil, err
		}
		if !menu.Enabled {
			continue
		}
		flows = append(flows, studioFlow{fmt.Sprintf("menus[%d].on_enter", n), menu.Title, menu.OnEnter})
		for j, b := range menu.Buttons {
			if b.Enabled && b.Behavior.Type == "run_actions" {
				flows = append(flows, studioFlow{fmt.Sprintf("menus[%d].buttons[%d].behavior.run_actions.actions", n, j), menu.Title + " / " + b.Text, b.Behavior.Run.Actions})
			}
		}
	}
	return flows, policies, nil
}

func interactionSkillIssues(c *gin.Context, cfg interactionConfig) []gin.H {
	flows, policies, err := studioFlows(cfg)
	if err != nil {
		return []gin.H{validationIssue("error", "invalid_actions", "actions", "动作格式无效", "Invalid actions")}
	}
	engine := ruleengine.NewEngine(database.Pool, nil, nil)
	engine.DraftCommands = policies
	var issues []gin.H
	for _, flow := range flows {
		for _, issue := range engine.SkillIssues(c.Request.Context(), ruleengine.Rule{TenantID: middleware.GetTenantID(c), BotID: &cfg.BotID, ChatID: &cfg.ChatID, Actions: flow.Actions}) {
			issues = append(issues, validationIssue(issue.Severity, issue.Code, flow.Path, "请检查技能启用状态、命令权限和动作配置："+issue.Message, issue.Message))
		}
	}
	return issues
}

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
	if !AuthorizeWorkspace(c, PermissionPublish) {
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
	if issues := append(validateInteractionConfig(req.Config), interactionSkillIssues(c, req.Config)...); len(issues) > 0 {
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
	var version, previousVersion int
	if err == nil {
		scanErr := tx.QueryRow(context.Background(), `SELECT version FROM interaction_versions WHERE bot_id=$1 AND chat_id=$2 AND status='published' ORDER BY version DESC LIMIT 1`, botID, chatID).Scan(&previousVersion)
		if scanErr != nil && !errors.Is(scanErr, pgx.ErrNoRows) {
			err = scanErr
		}
	}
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
	if err == nil {
		err = outbox.Enqueue(context.Background(), tx, middleware.GetTenantID(c), interactionSyncEvent, interactionSyncKey(botID, chatID, version), interactionSyncPayload{
			TenantID: middleware.GetTenantID(c), BotID: botID, ChatID: chatID, Version: version, PreviousVersion: previousVersion, Checksum: checksum, Commands: req.Config.Commands,
		})
	}
	if err != nil || tx.Commit(context.Background()) != nil {
		Error(c, http.StatusInternalServerError, "publish interaction failed")
		return
	}
	Audit(c, "interaction.publish", "chat", strconv.FormatInt(chatID, 10), map[string]any{"bot_id": botID, "version": version})
	c.JSON(http.StatusAccepted, gin.H{"version": version, "checksum": checksum, "deployment_status": "pending"})
}

func interactionSyncKey(botID string, chatID int64, version int) string {
	return fmt.Sprintf("interaction-sync:%s:%d:%d", botID, chatID, version)
}

func (h *InteractionHandler) HandleOutbox(ctx context.Context, event outbox.Event) error {
	if event.Kind != interactionSyncEvent && event.Kind != skillSyncEvent {
		return fmt.Errorf("unsupported outbox event %q", event.Kind)
	}
	var payload interactionSyncPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return err
	}
	// Resolve the live version on every retry. Never replay a superseded menu.
	var raw []byte
	var version int
	err := database.Pool.QueryRow(ctx, `SELECT version,checksum,config FROM interaction_versions
		WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3 AND status='published' ORDER BY version DESC LIMIT 1`,
		payload.TenantID, payload.BotID, payload.ChatID).Scan(&version, &payload.Checksum, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		if event.Kind == skillSyncEvent && payload.Version == 0 {
			return h.syncTelegramCommands(payload.BotID, payload.ChatID, 0, "", nil)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if event.Kind == skillSyncEvent && payload.Version > 0 {
		var enabled bool
		if err := database.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM chat_health WHERE bot_id=$1 AND chat_id=$2 AND auto_repair)`, payload.BotID, payload.ChatID).Scan(&enabled); err != nil {
			return err
		}
		if !enabled || version != payload.Version {
			return nil
		}
	}
	if event.Kind == interactionSyncEvent && version != payload.Version {
		return nil
	}
	var cfg interactionConfig
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	err = h.syncTelegramCommands(payload.BotID, payload.ChatID, version, payload.Checksum, cfg.Commands)
	if event.Kind == skillSyncEvent {
		if err == nil {
			return h.completeInteractionDeployment(ctx, payload.TenantID, payload.BotID, payload.ChatID, version)
		}
		_, _ = database.Pool.Exec(ctx, `UPDATE interaction_versions SET sync_error='菜单同步失败，请检查机器人连接并重试' WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3 AND version=$4 AND status='published'`, payload.TenantID, payload.BotID, payload.ChatID, version)
		return err
	}
	if err == nil {
		return h.completeInteractionDeployment(ctx, payload.TenantID, payload.BotID, payload.ChatID, payload.Version)
	}
	_, _ = database.Pool.Exec(ctx, `UPDATE interaction_versions SET deployment_status='pending',sync_error=$5 WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3 AND version=$4`, payload.TenantID, payload.BotID, payload.ChatID, payload.Version, err.Error())
	if event.Attempts >= event.MaxAttempts {
		if restoreErr := h.failInteractionDeployment(ctx, payload.TenantID, payload.BotID, payload.ChatID, payload.Version, payload.PreviousVersion, err); restoreErr != nil {
			return fmt.Errorf("%v; restore previous version: %w", err, restoreErr)
		}
	}
	return err
}

func (h *InteractionHandler) Reconcile(ctx context.Context) {
	rows, err := database.Pool.Query(ctx, `SELECT v.tenant_id,v.bot_id,v.chat_id,v.version,v.checksum,v.config,
		COALESCE((SELECT MAX(p.version) FROM interaction_versions p WHERE p.bot_id=v.bot_id AND p.chat_id=v.chat_id AND p.version<v.version),0)
		FROM interaction_versions v WHERE v.status='published' AND v.deployment_status<>'applied'`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var payload interactionSyncPayload
		var raw []byte
		if rows.Scan(&payload.TenantID, &payload.BotID, &payload.ChatID, &payload.Version, &payload.Checksum, &raw, &payload.PreviousVersion) != nil {
			continue
		}
		var cfg interactionConfig
		if json.Unmarshal(raw, &cfg) != nil {
			continue
		}
		payload.Commands = cfg.Commands
		tx, beginErr := database.Pool.Begin(ctx)
		if beginErr != nil {
			continue
		}
		enqueueErr := outbox.Enqueue(ctx, tx, payload.TenantID, interactionSyncEvent, interactionSyncKey(payload.BotID, payload.ChatID, payload.Version), payload)
		if enqueueErr != nil || tx.Commit(ctx) != nil {
			_ = tx.Rollback(ctx)
		}
	}
}

func (h *InteractionHandler) syncTelegramCommands(botID string, chatID int64, version int, checksum string, commands []json.RawMessage) error {
	if h.engine == nil {
		return errors.New("worker sync unavailable")
	}
	items, err := commandCatalog(h.registry, botID, chatID)
	if err != nil {
		return err
	}
	users, admins := publishedMenus(commands, items)
	result, err := h.engine.IPCSyncCommands(botID, botengine.IPCSyncCommandsRequest{ChatID: chatID, Version: version, Checksum: checksum, UserCmds: users, AdminCmds: admins})
	if err != nil {
		return err
	}
	if result == nil || !result.Success {
		return errors.New("worker did not confirm menu synchronization")
	}
	if result.Version != version || result.Checksum != checksum {
		return fmt.Errorf("worker acknowledged version %d checksum %s, expected version %d checksum %s", result.Version, result.Checksum, version, checksum)
	}
	return nil
}

func publishedMenus(commands []json.RawMessage, items []CommandSettingItem) (users, admins []map[string]interface{}) {
	if len(commands) == 0 {
		return legacyMenus(items)
	}
	merged := make([]CommandSettingItem, 0, len(items))
	byName := map[string]CommandSettingItem{}
	for _, item := range items {
		byName[item.CommandName] = item
	}
	for _, raw := range commands {
		var cmd struct {
			Name          string `json:"name"`
			MenuOnly      bool   `json:"menu_only"`
			Description   string `json:"description"`
			DescriptionEn string `json:"description_en"`
			Enabled       bool   `json:"enabled"`
			Scope         struct {
				Visibility string `json:"visibility"`
				Visible    bool   `json:"visible"`
				InMenu     bool   `json:"in_menu"`
			} `json:"scope"`
		}
		err := json.Unmarshal(raw, &cmd)
		name := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(cmd.Name), "/"))
		item, found := byName[name]
		// A disabled or private Studio entry must also shadow a same-named native command.
		delete(byName, name)
		if err != nil || name == "" || !cmd.Enabled || !cmd.Scope.Visible || !cmd.Scope.InMenu || cmd.Scope.Visibility == "whitelist" {
			continue
		}
		if !cmd.MenuOnly {
			item = CommandSettingItem{CommandName: name, SkillEnabled: true, Visible: true, InMenu: true}
		} else if !found {
			continue
		}
		description := strings.TrimSpace(cmd.Description)
		if description == "" {
			description = strings.TrimSpace(cmd.DescriptionEn)
		}
		if description == "" {
			description = name
		}
		item.Description = description
		item.AdminOnly = item.AdminOnly || cmd.Scope.Visibility == "admin"
		merged = append(merged, item)
	}
	for _, item := range items {
		if _, missing := byName[item.CommandName]; missing {
			merged = append(merged, item)
		}
	}
	return legacyMenus(merged)
}

func (h *InteractionHandler) completeInteractionDeployment(ctx context.Context, tenantID, botID string, chatID int64, version int) error {
	_, err := database.Pool.Exec(ctx, `UPDATE interaction_versions SET deployment_status='applied',worker_applied_at=NOW(),telegram_synced_at=NOW(),sync_error='' WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3 AND version=$4`, tenantID, botID, chatID, version)
	return err
}

func (h *InteractionHandler) failInteractionDeployment(ctx context.Context, tenantID, botID string, chatID int64, failedVersion, previousVersion int, syncErr error) error {
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `UPDATE interaction_versions SET status='superseded',deployment_status='failed',sync_error=$5 WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3 AND version=$4`, tenantID, botID, chatID, failedVersion, syncErr.Error())
	if err == nil && previousVersion > 0 {
		_, err = tx.Exec(ctx, `UPDATE interaction_versions SET status='published' WHERE tenant_id=$1 AND bot_id=$2 AND chat_id=$3 AND version=$4`, tenantID, botID, chatID, previousVersion)
	}
	if err == nil && previousVersion > 0 {
		_, err = tx.Exec(ctx, `UPDATE interaction_configs c SET config=v.config,checksum=v.checksum,version=c.version+1,updated_at=NOW()
			FROM interaction_versions v WHERE c.tenant_id=$1 AND c.bot_id=$2 AND c.chat_id=$3
			AND v.tenant_id=$1 AND v.bot_id=$2 AND v.chat_id=$3 AND v.version=$4`, tenantID, botID, chatID, previousVersion)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	return err
}

func (h *InteractionHandler) Versions(c *gin.Context) {
	botID, chatID, ok := interactionScope(c)
	if !ok {
		return
	}
	rows, err := database.Pool.Query(context.Background(), `SELECT version,status,note,created_by,created_at,published_at,checksum,deployment_status,worker_applied_at,telegram_synced_at,sync_error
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
		var publishedAt, workerAppliedAt, telegramSyncedAt *time.Time
		var deploymentStatus, syncError string
		if rows.Scan(&version, &status, &note, &createdBy, &createdAt, &publishedAt, &checksum, &deploymentStatus, &workerAppliedAt, &telegramSyncedAt, &syncError) == nil {
			items = append(items, gin.H{"version": version, "status": status, "note": note, "created_by": createdBy, "created_at": createdAt, "published_at": publishedAt, "checksum": checksum, "deployment_status": deploymentStatus, "worker_applied_at": workerAppliedAt, "telegram_synced_at": telegramSyncedAt, "sync_error": syncError})
		}
	}
	c.JSON(http.StatusOK, items)
}

func (h *InteractionHandler) Rollback(c *gin.Context) {
	botID, chatID, ok := interactionScope(c)
	if !ok {
		return
	}
	if !AuthorizeWorkspace(c, PermissionPublish) {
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
	var snapshot interactionConfig
	if json.Unmarshal(raw, &snapshot) != nil {
		Error(c, 422, "invalid interaction version")
		return
	}
	snapshot.BotID, snapshot.ChatID = botID, chatID
	if issues := interactionSkillIssues(c, snapshot); len(issues) > 0 {
		c.JSON(422, gin.H{"error": "interaction validation failed", "issues": issues})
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
	var newVersion, previousVersion int
	if err == nil {
		scanErr := tx.QueryRow(c.Request.Context(), `SELECT version FROM interaction_versions WHERE bot_id=$1 AND chat_id=$2 AND status='published' ORDER BY version DESC LIMIT 1`, botID, chatID).Scan(&previousVersion)
		if scanErr != nil && !errors.Is(scanErr, pgx.ErrNoRows) {
			err = scanErr
		}
	}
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
	if err == nil {
		var restored interactionConfig
		if err = json.Unmarshal(raw, &restored); err == nil {
			err = outbox.Enqueue(c.Request.Context(), tx, middleware.GetTenantID(c), interactionSyncEvent, interactionSyncKey(botID, chatID, newVersion), interactionSyncPayload{
				TenantID: middleware.GetTenantID(c), BotID: botID, ChatID: chatID, Version: newVersion, PreviousVersion: previousVersion, Checksum: checksum, Commands: restored.Commands,
			})
		}
	}
	if err != nil || tx.Commit(c.Request.Context()) != nil {
		Error(c, http.StatusInternalServerError, "rollback interaction failed")
		return
	}
	Audit(c, "interaction.rollback", "chat", strconv.FormatInt(chatID, 10), map[string]any{"bot_id": botID, "source_version": req.Version, "version": newVersion})
	c.JSON(http.StatusAccepted, gin.H{"version": newVersion, "checksum": checksum, "deployment_status": "pending"})
}
