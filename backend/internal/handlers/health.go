package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

func menuState(raw []byte, expected []map[string]interface{}) string {
	var response struct {
		OK     bool
		Result []struct{ Command, Description string }
	}
	if json.Unmarshal(raw, &response) != nil || !response.OK || response.Result == nil {
		return "unknown"
	}
	if len(response.Result) != len(expected) {
		return "drift"
	}
	for i, item := range response.Result {
		if item.Command != expected[i]["command"] || item.Description != expected[i]["description"] {
			return "drift"
		}
	}
	return "ok"
}

func OnlineCount(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	var online, total int
	err := database.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FILTER(WHERE l.expires_at>now() AND l.worker_seen_at>now()-interval '35 seconds'),count(*) FROM bots b LEFT JOIN bot_runtime_leases l ON l.bot_id=b.id AND l.node_id=COALESCE(b.node_id,'local') WHERE b.tenant_id=$1 AND b.status='active'`, middleware.GetTenantID(c)).Scan(&online, &total)
	if err != nil {
		Error(c, 500, "status unavailable")
		return
	}
	OK(c, gin.H{"online": online, "total": total})
}

// Probes run in the lease-owning worker. A failed read is never a reason to write to Telegram.
func MonitorConfiguration(inst *botengine.Instance) {
	owner := os.Getenv("TBH_BOT_LEASE_OWNER")
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		var due bool
		err := database.Pool.QueryRow(ctx, `UPDATE bot_runtime_leases SET check_requested=false WHERE bot_id=$1 AND owner_id=$2 AND expires_at>now()
   AND (check_requested OR checked_at IS NULL OR checked_at<now()-interval '5 minutes') RETURNING true`, inst.ID, owner).Scan(&due)
		cancel()
		if err == nil && due {
			probeConfiguration(inst, owner)
		}
		<-ticker.C
	}
}

func probeConfiguration(inst *botengine.Instance, owner string) {
	ctx := context.Background()
	expected := ""
	if database.GetBoolSetting(ctx, "bot_webhook_enabled", false) {
		domain := database.GetSetting(ctx, "bot_webhook_domain", os.Getenv("BOT_WEBHOOK_DOMAIN"))
		expected = fmt.Sprintf("https://%s/webhook/%s", domain, inst.ID)
	}
	var hook struct {
		OK     bool
		Result *struct {
			URL     string
			Pending int `json:"pending_update_count"`
		}
	}
	state := "unknown"
	var pending *int
	raw, err := inst.Bot.Raw("getWebhookInfo", map[string]string{})
	if err == nil && json.Unmarshal(raw, &hook) == nil && hook.OK && hook.Result != nil {
		pending = &hook.Result.Pending
		state = "ok"
		if hook.Result.URL != expected || (expected != "") != (os.Getenv("TBH_WEBHOOK_MODE") == "1") {
			state = "drift"
		}
	}
	db := database.Pool
	tag, err := db.Exec(ctx, `UPDATE bot_runtime_leases SET checked_at=now(),webhook_state=$3,pending_updates=$4 WHERE bot_id=$1 AND owner_id=$2 AND expires_at>now()`, inst.ID, owner, state, pending)
	if err != nil || tag.RowsAffected() != 1 || state == "unknown" {
		return
	}
	rows, err := db.Query(ctx, `SELECT c.id,COALESCE(v.version,0),COALESCE(v.config,'{}'),
 ARRAY(SELECT skill_id FROM skill_instances s WHERE s.bot_id=c.bot_id AND s.chat_id=c.id AND s.enabled)
 FROM chats c LEFT JOIN interaction_versions v ON v.bot_id=c.bot_id AND v.chat_id=c.id AND v.status='published'
 LEFT JOIN chat_health h ON h.bot_id=c.bot_id AND h.chat_id=c.id
 WHERE c.bot_id=$1 AND COALESCE(c.type,'group') IN ('group','supergroup')
 ORDER BY h.checked_at NULLS FIRST,c.id LIMIT 30`, inst.ID)
	if err != nil {
		return
	}
	type target struct {
		chat    int64
		version int
		cfg     interactionConfig
		skills  []string
	}
	var targets []target
	for rows.Next() {
		var t target
		if rows.Scan(&t.chat, &t.version, &t.cfg, &t.skills) == nil {
			targets = append(targets, t)
		}
	}
	rows.Close()
	for _, t := range targets {
		items, err := commandCatalog(inst.Registry, inst.ID, t.chat)
		if err != nil {
			continue
		}
		users, admins := publishedMenus(t.cfg.Commands, items)
		inspect := func(scope string, want []map[string]interface{}) string {
			raw, err := inst.Bot.Raw("getMyCommands", map[string]any{"scope": map[string]any{"type": scope, "chat_id": t.chat}})
			if err != nil {
				return "unknown"
			}
			return menuState(raw, want)
		}
		user := inspect("chat", users)
		admin := inspect("chat_administrators", admins)
		blocked := []string{}
		for _, id := range t.skills {
			if !inst.PlatformAllowsSkill(id) {
				blocked = append(blocked, id)
			}
		}
		if t.version > 0 && user != "unknown" && admin != "unknown" && (user == "drift" || admin == "drift") {
			// Only repair a repeated, confirmed difference against the same applied release.
			tag, err := db.Exec(ctx, `WITH repair AS (
 UPDATE chat_health h SET last_repair_at=now(),user_menu='pending',admin_menu='pending',checked_at=now()
 FROM interaction_versions v,bot_runtime_leases l
 WHERE h.bot_id=$1 AND h.chat_id=$2 AND h.owner_id=$3 AND h.auto_repair AND h.version=$4
 AND h.user_menu=$5 AND h.admin_menu=$6 AND h.checked_at>now()-interval '12 minutes'
 AND (h.last_repair_at IS NULL OR h.last_repair_at<now()-interval '1 hour')
 AND l.bot_id=h.bot_id AND l.owner_id=h.owner_id AND l.expires_at>now() AND l.worker_seen_at>now()-interval '35 seconds'
 AND v.bot_id=h.bot_id AND v.chat_id=h.chat_id AND v.version=h.version AND v.status='published' AND v.deployment_status='applied'
 AND NOT EXISTS(SELECT 1 FROM outbox_events e WHERE e.status IN ('pending','running') AND e.payload->>'bot_id'=h.bot_id::text AND e.payload->>'chat_id'=h.chat_id::text)
 RETURNING v.tenant_id,h.bot_id,h.chat_id,h.version)
 INSERT INTO outbox_events(tenant_id,kind,idempotency_key,payload) SELECT tenant_id,$7,'health:'||gen_random_uuid(),to_jsonb(repair) FROM repair`, inst.ID, t.chat, owner, t.version, user, admin, skillSyncEvent)
			if err == nil && tag.RowsAffected() == 1 {
				continue
			}
		}
		tag, err := db.Exec(ctx, `INSERT INTO chat_health(bot_id,chat_id,owner_id,version,user_menu,admin_menu,blocked_skills)
    SELECT bot_id,$2,owner_id,$4,$5,$6,$7 FROM bot_runtime_leases WHERE bot_id=$1 AND owner_id=$3 AND expires_at>now()
    ON CONFLICT(bot_id,chat_id) DO UPDATE SET owner_id=EXCLUDED.owner_id,checked_at=now(),version=EXCLUDED.version,user_menu=EXCLUDED.user_menu,admin_menu=EXCLUDED.admin_menu,blocked_skills=EXCLUDED.blocked_skills`, inst.ID, t.chat, owner, t.version, user, admin, blocked)
		if err != nil || tag.RowsAffected() != 1 {
			return
		}
		if len(targets) > 1 {
			time.Sleep(time.Second)
		}
	}
}

func FleetHealth(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	var data []byte
	err := database.Pool.QueryRow(c.Request.Context(), `SELECT COALESCE(json_agg(f),'[]') FROM (
 SELECT b.id,b.username,b.status,COALESCE(b.node_id,'local') AS node,n.last_heartbeat,
 COALESCE(n.lease_expires_at>now() AND n.status IN ('online','draining'),false) node_online,
 COALESCE(l.expires_at>now() AND l.worker_seen_at>now()-interval '35 seconds',false) worker_online,
 l.worker_seen_at,l.checked_at,l.pending_updates,CASE WHEN l.checked_at>now()-interval '12 minutes' THEN l.webhook_state ELSE 'unknown' END webhook,
 (SELECT count(*) FROM worker_tasks WHERE bot_id=b.id AND status IN ('pending','running')) queued,
 COALESCE((SELECT json_agg(g) FROM (SELECT c.id::text chat_id,c.title,h.checked_at,h.auto_repair,h.blocked_skills,h.user_menu,h.admin_menu,
 v.version,v.deployment_status,COALESCE(h.checked_at>now()-interval '12 minutes' AND h.version=COALESCE(v.version,0),false) fresh
 FROM chats c LEFT JOIN chat_health h ON h.bot_id=b.id AND h.chat_id=c.id AND h.owner_id=l.owner_id
 LEFT JOIN interaction_versions v ON v.bot_id=b.id AND v.chat_id=c.id AND v.status='published'
 WHERE c.bot_id=b.id AND COALESCE(c.type,'group') IN ('group','supergroup') ORDER BY c.id) g),'[]') AS chats
 FROM bots b LEFT JOIN nodes n ON n.id=COALESCE(b.node_id,'local') LEFT JOIN bot_runtime_leases l ON l.bot_id=b.id AND l.node_id=n.id
 WHERE b.tenant_id=$1 ORDER BY b.created_at) f`, middleware.GetTenantID(c)).Scan(&data)
	if err != nil {
		Error(c, 500, "health unavailable")
		return
	}
	c.Data(200, "application/json", data)
}

func RequestCheck(c *gin.Context) {
	bot := c.Param("id")
	if !authorizeBot(c, bot, PermissionOperate) {
		return
	}
	tag, err := database.Pool.Exec(c.Request.Context(), `UPDATE bot_runtime_leases SET check_requested=true WHERE bot_id=$1 AND expires_at>now() AND (checked_at IS NULL OR checked_at<now()-interval '30 seconds')`, bot)
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 409, "Worker offline or checked within 30 seconds")
		return
	}
	Audit(c, "health.check", "bot", bot, nil)
	OKMessage(c, "queued")
}

func RepairMenu(c *gin.Context) {
	bot, chat, ok := interactionScope(c)
	if !ok || !AuthorizeWorkspace(c, PermissionPublish) {
		return
	}
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, 500, "queue unavailable")
		return
	}
	defer tx.Rollback(context.Background())
	tag, err := tx.Exec(c.Request.Context(), `UPDATE chat_health h SET user_menu='pending',admin_menu='pending' FROM bot_runtime_leases l WHERE h.bot_id=$1 AND h.chat_id=$2 AND l.bot_id=h.bot_id AND h.owner_id=l.owner_id AND l.expires_at>now() AND l.worker_seen_at>now()-interval '35 seconds' AND h.version=coalesce((SELECT v.version FROM interaction_versions v WHERE v.bot_id=h.bot_id AND v.chat_id=h.chat_id AND v.status='published'),0) AND h.checked_at>now()-interval '12 minutes' AND (h.user_menu='drift' OR h.admin_menu='drift')`, bot, chat)
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 409, "check menu before repair")
		return
	}
	if commitMenuChange(c, tx, bot, chat) != nil {
		Error(c, 500, "queue unavailable")
		return
	}
	Audit(c, "health.menu.repair", "bot", bot, gin.H{"chat_id": chat})
	OKMessage(c, "queued")
}

func SetAutoRepair(c *gin.Context) {
	bot, chat, ok := interactionScope(c)
	if !ok || !AuthorizeWorkspace(c, PermissionPublish) {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if c.ShouldBindJSON(&req) != nil || req.Enabled == nil {
		Error(c, 400, "enabled required")
		return
	}
	tag, err := database.Pool.Exec(c.Request.Context(), `UPDATE chat_health h SET auto_repair=$3 WHERE bot_id=$1 AND chat_id=$2 AND (NOT $3 OR EXISTS(SELECT 1 FROM interaction_versions v WHERE v.bot_id=h.bot_id AND v.chat_id=h.chat_id AND v.status='published' AND v.version=h.version))`, bot, chat, *req.Enabled)
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 409, "diagnose published menu first")
		return
	}
	Audit(c, "health.auto_repair", "bot", bot, gin.H{"chat_id": chat, "enabled": *req.Enabled})
	OKMessage(c, "ok")
}
