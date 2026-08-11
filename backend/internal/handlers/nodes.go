package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/opsalerts"
	"github.com/telegrambothub/backend/internal/taskqueue"
)

type NodeHandler struct{ engine *botengine.Engine }

func NewNodeHandler(engine *botengine.Engine) *NodeHandler { return &NodeHandler{engine: engine} }

type nodeHeartbeat struct {
	NodeID       string            `json:"node_id"`
	Address      string            `json:"address"`
	CPUPercent   float32           `json:"cpu_percent"`
	MemPercent   float32           `json:"mem_percent"`
	MemUsedMB    int64             `json:"mem_used_mb"`
	MemTotalMB   int64             `json:"mem_total_mb"`
	Load1        float32           `json:"load1"`
	WorkerCount  int               `json:"worker_count"`
	Version      string            `json:"version"`
	WGPublicKey  string            `json:"wg_public_key"`
	WGInternalIP string            `json:"wg_internal_ip"`
	WGEndpoint   string            `json:"wg_endpoint"`
	Region       string            `json:"region"`
	Labels       map[string]string `json:"labels"`
}

func (h *NodeHandler) refreshLocal() {
	_, _ = database.Pool.Exec(context.Background(), `UPDATE nodes SET status='online',last_heartbeat=NOW(),lease_expires_at=NOW()+INTERVAL '90 seconds',updated_at=NOW(),worker_count=(SELECT COUNT(*) FROM bots WHERE status='active' AND COALESCE(node_id,'local')='local') WHERE id='local'`)
	_, _ = database.Pool.Exec(context.Background(), `UPDATE nodes SET status='offline' WHERE id<>'local' AND last_heartbeat<NOW()-INTERVAL '2 minutes' AND status<>'draining'`)
}

func (h *NodeHandler) List(c *gin.Context) {
	h.refreshLocal()
	rows, err := database.Pool.Query(context.Background(), `SELECT n.id,n.name,n.address,n.status,n.capacity,n.cpu_percent,n.mem_percent,n.mem_used_mb,n.mem_total_mb,n.load1,n.worker_count,n.worker_count,n.worker_count,n.version,n.last_heartbeat,n.created_at,n.is_default,n.order_index,n.wg_enabled,n.wg_public_key,n.wg_internal_ip,n.wg_endpoint,n.region,n.labels,n.scheduling_enabled,n.drain_started_at,n.lease_expires_at,n.fencing_token FROM nodes n ORDER BY CASE WHEN id='local' THEN 0 ELSE 1 END,is_default DESC,order_index,created_at`)
	if err != nil {
		Error(c, 500, "query nodes failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, name, address, status, version, wgKey, wgIP, wgEndpoint, region string
		var labels json.RawMessage
		var capacity, workers, running, total, order int
		var cpu, mem, load float32
		var memUsed, memTotal int64
		var heartbeat, created, drainStartedAt, leaseExpiresAt *time.Time
		var def, wg, schedulingEnabled bool
		var fencingToken int64
		if rows.Scan(&id, &name, &address, &status, &capacity, &cpu, &mem, &memUsed, &memTotal, &load, &workers, &running, &total, &version, &heartbeat, &created, &def, &order, &wg, &wgKey, &wgIP, &wgEndpoint, &region, &labels, &schedulingEnabled, &drainStartedAt, &leaseExpiresAt, &fencingToken) == nil {
			out = append(out, gin.H{"id": id, "name": name, "address": address, "status": status, "capacity": capacity, "cpu_percent": cpu, "mem_percent": mem, "mem_used_mb": memUsed, "mem_total_mb": memTotal, "load1": load, "worker_count": workers, "running_workers": running, "total_workers": total, "version": version, "last_heartbeat": heartbeat, "created_at": created, "is_default": def, "order_index": order, "wg_enabled": wg, "wg_public_key": wgKey, "wg_internal_ip": wgIP, "wg_endpoint": wgEndpoint, "region": region, "labels": labels, "scheduling_enabled": schedulingEnabled, "drain_started_at": drainStartedAt, "lease_expires_at": leaseExpiresAt, "fencing_token": fencingToken})
		}
	}
	c.JSON(http.StatusOK, out)
}

func (h *NodeHandler) Get(c *gin.Context) {
	h.refreshLocal()
	rows, err := database.Pool.Query(context.Background(), `SELECT id,name,address,status,capacity,cpu_percent,mem_percent,mem_used_mb,mem_total_mb,load1,worker_count,version,last_heartbeat,created_at,is_default,order_index,wg_enabled,wg_public_key,wg_internal_ip,wg_endpoint,region,labels,scheduling_enabled,drain_started_at,lease_expires_at,fencing_token FROM nodes WHERE id=$1`, c.Param("id"))
	if err != nil {
		Error(c, 404, "node not found")
		return
	}
	defer rows.Close()
	if !rows.Next() {
		Error(c, 404, "node not found")
		return
	}
	var id, name, address, status, version, wgKey, wgIP, wgEndpoint, region string
	var labels json.RawMessage
	var capacity, workers, order int
	var cpu, mem, load float32
	var memUsed, memTotal int64
	var heartbeat, created, drainStartedAt, leaseExpiresAt *time.Time
	var def, wg, schedulingEnabled bool
	var fencingToken int64
	if rows.Scan(&id, &name, &address, &status, &capacity, &cpu, &mem, &memUsed, &memTotal, &load, &workers, &version, &heartbeat, &created, &def, &order, &wg, &wgKey, &wgIP, &wgEndpoint, &region, &labels, &schedulingEnabled, &drainStartedAt, &leaseExpiresAt, &fencingToken) != nil {
		Error(c, 500, "read node failed")
		return
	}
	c.JSON(200, gin.H{"id": id, "name": name, "address": address, "status": status, "capacity": capacity, "cpu_percent": cpu, "mem_percent": mem, "mem_used_mb": memUsed, "mem_total_mb": memTotal, "load1": load, "worker_count": workers, "running_workers": workers, "total_workers": workers, "version": version, "last_heartbeat": heartbeat, "created_at": created, "is_default": def, "order_index": order, "wg_enabled": wg, "wg_public_key": wgKey, "wg_internal_ip": wgIP, "wg_endpoint": wgEndpoint, "region": region, "labels": labels, "scheduling_enabled": schedulingEnabled, "drain_started_at": drainStartedAt, "lease_expires_at": leaseExpiresAt, "fencing_token": fencingToken})
}

func (h *NodeHandler) Create(c *gin.Context) {
	var req struct {
		Name      string            `json:"name" binding:"required"`
		Capacity  int               `json:"capacity"`
		WireGuard bool              `json:"wireguard"`
		Region    string            `json:"region"`
		Labels    map[string]string `json:"labels"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid node")
		return
	}
	if req.Capacity < 1 {
		req.Capacity = 50
	}
	id := uuid.NewString()
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(token))
	if req.Labels == nil {
		req.Labels = map[string]string{}
	}
	labels, _ := json.Marshal(req.Labels)
	_, err := database.Pool.Exec(context.Background(), `INSERT INTO nodes(id,name,token_hash,status,capacity,wg_enabled,region,labels,order_index) VALUES($1,$2,$3,'offline',$4,$5,$6,$7,(SELECT COALESCE(MAX(order_index),-1)+1 FROM nodes WHERE id<>'local'))`, id, req.Name, hex.EncodeToString(sum[:]), req.Capacity, req.WireGuard, strings.TrimSpace(req.Region), string(labels))
	if err != nil {
		Error(c, 500, "create node failed")
		return
	}
	c.JSON(201, gin.H{"token": token, "node": gin.H{"id": id, "name": req.Name, "status": "offline", "capacity": req.Capacity, "wg_enabled": req.WireGuard}})
}

func (h *NodeHandler) Heartbeat(c *gin.Context) {
	var req nodeHeartbeat
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid heartbeat")
		return
	}
	id := c.Param("id")
	if id == "" {
		id = req.NodeID
	}
	token := c.GetHeader("X-Node-Token")
	if token == "" {
		token = strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	}
	sum := sha256.Sum256([]byte(token))
	if req.Labels == nil {
		req.Labels = map[string]string{}
	}
	labels, _ := json.Marshal(req.Labels)
	var fencingToken int64
	err := database.Pool.QueryRow(context.Background(), `UPDATE nodes SET address=COALESCE(NULLIF($3,''),address),status=CASE WHEN status='draining' THEN status ELSE 'online' END,cpu_percent=$4,mem_percent=$5,mem_used_mb=$6,mem_total_mb=$7,load1=$8,worker_count=$9,version=$10,last_heartbeat=NOW(),updated_at=NOW(),wg_public_key=COALESCE(NULLIF($11,''),wg_public_key),wg_internal_ip=COALESCE(NULLIF($12,''),wg_internal_ip),wg_endpoint=COALESCE(NULLIF($13,''),wg_endpoint),region=COALESCE(NULLIF($14,''),region),labels=CASE WHEN $15::jsonb='{}'::jsonb THEN labels ELSE $15::jsonb END,fencing_token=CASE WHEN lease_expires_at IS NULL OR lease_expires_at<NOW() THEN fencing_token+1 ELSE fencing_token END,lease_expires_at=NOW()+INTERVAL '90 seconds' WHERE id=$1 AND token_hash=$2 RETURNING fencing_token`, id, hex.EncodeToString(sum[:]), req.Address, req.CPUPercent, req.MemPercent, req.MemUsedMB, req.MemTotalMB, req.Load1, req.WorkerCount, req.Version, req.WGPublicKey, req.WGInternalIP, req.WGEndpoint, strings.TrimSpace(req.Region), string(labels)).Scan(&fencingToken)
	if err != nil {
		Error(c, 401, "invalid node token")
		return
	}
	c.JSON(200, gin.H{"ok": true, "fencing_token": fencingToken, "lease_seconds": 90})
}

func (h *NodeHandler) Update(c *gin.Context) {
	var req struct {
		Name              *string           `json:"name"`
		Address           *string           `json:"address"`
		Capacity          *int              `json:"capacity"`
		Draining          *bool             `json:"draining"`
		Region            *string           `json:"region"`
		Labels            map[string]string `json:"labels"`
		SchedulingEnabled *bool             `json:"scheduling_enabled"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid node")
		return
	}
	if req.Labels == nil {
		req.Labels = map[string]string{}
	}
	labels, _ := json.Marshal(req.Labels)
	_, err := database.Pool.Exec(context.Background(), `UPDATE nodes SET name=COALESCE($2,name),address=COALESCE($3,address),capacity=COALESCE($4,capacity),status=CASE WHEN $5::boolean IS NULL THEN status WHEN $5 THEN 'draining' ELSE 'online' END,drain_started_at=CASE WHEN $5::boolean IS NULL THEN drain_started_at WHEN $5 THEN NOW() ELSE NULL END,region=COALESCE($6,region),labels=CASE WHEN $7::jsonb='{}'::jsonb THEN labels ELSE $7::jsonb END,scheduling_enabled=COALESCE($8,scheduling_enabled),updated_at=NOW() WHERE id=$1`, c.Param("id"), req.Name, req.Address, req.Capacity, req.Draining, req.Region, string(labels), req.SchedulingEnabled)
	if err != nil {
		Error(c, 500, "update node failed")
		return
	}
	OKMessage(c, "ok")
}

func (h *NodeHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	if id == "local" {
		Error(c, http.StatusBadRequest, "local node cannot be deleted")
		return
	}
	var bots int
	if err := database.Pool.QueryRow(c.Request.Context(), `SELECT COUNT(*) FROM bots WHERE node_id=$1`, id).Scan(&bots); err != nil {
		Error(c, http.StatusInternalServerError, "query node failed")
		return
	}
	if bots > 0 {
		Error(c, http.StatusConflict, "migrate bots before deleting this node")
		return
	}
	tag, err := database.Pool.Exec(c.Request.Context(), `DELETE FROM nodes WHERE id=$1`, id)
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, http.StatusNotFound, "node not found")
		return
	}
	Audit(c, "admin.node.delete", "node", id, nil)
	OKMessage(c, "ok")
}

func (h *NodeHandler) SetDefault(c *gin.Context) {
	id := c.Param("id")
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, http.StatusInternalServerError, "set default node failed")
		return
	}
	defer tx.Rollback(c.Request.Context())
	if _, err = tx.Exec(c.Request.Context(), `UPDATE nodes SET is_default=false`); err == nil {
		commandTag, updateErr := tx.Exec(c.Request.Context(), `UPDATE nodes SET is_default=true,updated_at=NOW() WHERE id=$1`, id)
		err = updateErr
		if err == nil && commandTag.RowsAffected() != 1 {
			err = fmt.Errorf("node not found")
		}
	}
	if err != nil || tx.Commit(c.Request.Context()) != nil {
		Error(c, http.StatusNotFound, "node not found")
		return
	}
	Audit(c, "admin.node.default", "node", id, nil)
	OKMessage(c, "ok")
}

func (h *NodeHandler) Reorder(c *gin.Context) {
	var req struct {
		IDs []string `json:"ids" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, http.StatusBadRequest, "invalid node order")
		return
	}
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, http.StatusInternalServerError, "reorder nodes failed")
		return
	}
	defer tx.Rollback(c.Request.Context())
	for order, id := range req.IDs {
		if id == "local" {
			continue
		}
		if _, err = tx.Exec(c.Request.Context(), `UPDATE nodes SET order_index=$2,updated_at=NOW() WHERE id=$1`, id, order); err != nil {
			Error(c, http.StatusInternalServerError, "reorder nodes failed")
			return
		}
	}
	if err = tx.Commit(c.Request.Context()); err != nil {
		Error(c, http.StatusInternalServerError, "reorder nodes failed")
		return
	}
	OKMessage(c, "ok")
}

func (h *NodeHandler) AddWireGuardPeer(c *gin.Context) {
	var req struct {
		PublicKey string `json:"public_key" binding:"required"`
		Endpoint  string `json:"endpoint"`
		NodeIP    string `json:"node_ip"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, http.StatusBadRequest, "invalid WireGuard peer")
		return
	}
	tag, err := database.Pool.Exec(c.Request.Context(), `UPDATE nodes SET wg_enabled=true,wg_public_key=$2,wg_endpoint=$3,wg_internal_ip=$4,updated_at=NOW() WHERE id=$1`, c.Param("id"), strings.TrimSpace(req.PublicKey), strings.TrimSpace(req.Endpoint), strings.TrimSpace(req.NodeIP))
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, http.StatusNotFound, "node not found")
		return
	}
	Audit(c, "admin.node.wireguard.update", "node", c.Param("id"), nil)
	OKMessage(c, "ok")
}

func (h *NodeHandler) RemoveWireGuardPeer(c *gin.Context) {
	tag, err := database.Pool.Exec(c.Request.Context(), `UPDATE nodes SET wg_enabled=false,wg_public_key='',wg_endpoint='',wg_internal_ip='',updated_at=NOW() WHERE id=$1`, c.Param("id"))
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, http.StatusNotFound, "node not found")
		return
	}
	Audit(c, "admin.node.wireguard.remove", "node", c.Param("id"), nil)
	OKMessage(c, "ok")
}

func (h *NodeHandler) MigrateBot(c *gin.Context) {
	var req struct {
		NodeID         string            `json:"node_id"`
		Region         string            `json:"region"`
		RequiredLabels map[string]string `json:"required_labels"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, http.StatusBadRequest, "invalid target node")
		return
	}
	if req.NodeID == "" {
		labels, _ := json.Marshal(req.RequiredLabels)
		if len(labels) == 0 || string(labels) == "null" {
			labels = []byte("{}")
		}
		err := database.Pool.QueryRow(c.Request.Context(), `SELECT id FROM nodes
			WHERE status='online' AND scheduling_enabled AND worker_count<capacity
			AND (id='local' OR lease_expires_at>NOW())
			AND cpu_percent<85 AND mem_percent<90
			AND ($1='' OR region=$1) AND labels @> $2::jsonb
			ORDER BY (worker_count::double precision/GREATEST(capacity,1))*0.5+(cpu_percent/100.0)*0.3+(mem_percent/100.0)*0.2 ASC,is_default DESC,order_index ASC
			LIMIT 1`, strings.TrimSpace(req.Region), string(labels)).Scan(&req.NodeID)
		if err != nil {
			Error(c, http.StatusConflict, "no healthy node satisfies capacity and placement constraints")
			return
		}
	}
	var status string
	if err := database.Pool.QueryRow(c.Request.Context(), `SELECT status FROM nodes WHERE id=$1 AND (id='local' OR lease_expires_at>NOW())`, req.NodeID).Scan(&status); err != nil {
		Error(c, http.StatusNotFound, "target node not found")
		return
	}
	if status == "draining" || status == "offline" {
		Error(c, http.StatusConflict, "target node is unavailable")
		return
	}
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, http.StatusInternalServerError, "migration failed")
		return
	}
	defer tx.Rollback(c.Request.Context())
	var sourceNode, token string
	if err = tx.QueryRow(c.Request.Context(), `SELECT COALESCE(node_id,'local'),token_enc FROM bots WHERE id=$1 FOR UPDATE`, c.Param("botId")).Scan(&sourceNode, &token); err != nil {
		Error(c, http.StatusNotFound, "bot not found")
		return
	}
	if sourceNode == req.NodeID {
		Error(c, http.StatusConflict, "bot is already assigned to target node")
		return
	}
	migrationID := uuid.NewString()
	if _, err = tx.Exec(c.Request.Context(), `INSERT INTO bot_migrations(id,bot_id,source_node_id,target_node_id,status,created_by) VALUES($1,$2,$3,$4,'starting_target',$5)`, migrationID, c.Param("botId"), sourceNode, req.NodeID, middleware.GetUserID(c)); err != nil {
		Error(c, http.StatusConflict, "bot already has an active migration")
		return
	}
	if _, err = tx.Exec(c.Request.Context(), `UPDATE bots SET node_id=$2,updated_at=NOW() WHERE id=$1`, c.Param("botId"), req.NodeID); err != nil {
		Error(c, http.StatusInternalServerError, "migration failed")
		return
	}
	if err = tx.Commit(c.Request.Context()); err != nil {
		Error(c, http.StatusInternalServerError, "migration failed")
		return
	}
	if sourceNode == "local" {
		h.engine.StopBot(c.Param("botId"))
	}
	if req.NodeID == "local" {
		if err = h.engine.StartBot(c.Param("botId"), token); err != nil {
			_, _ = database.Pool.Exec(context.Background(), `UPDATE bots SET node_id=$2,updated_at=NOW() WHERE id=$1`, c.Param("botId"), sourceNode)
			_, _ = database.Pool.Exec(context.Background(), `UPDATE bot_migrations SET status='failed',error=$2,completed_at=NOW(),updated_at=NOW() WHERE id=$1`, migrationID, err.Error())
			Error(c, http.StatusBadGateway, "target worker failed to start")
			return
		}
	}
	_, _ = database.Pool.Exec(context.Background(), `UPDATE bot_migrations SET status='succeeded',completed_at=NOW(),updated_at=NOW() WHERE id=$1`, migrationID)
	Audit(c, "admin.bot.migrate", "bot", c.Param("botId"), map[string]interface{}{"node_id": req.NodeID, "region": req.Region, "required_labels": req.RequiredLabels})
	c.JSON(http.StatusAccepted, gin.H{"message": "migration completed", "migration_id": migrationID, "status": "succeeded", "selected_node_id": req.NodeID})
}

func (h *NodeHandler) Migration(c *gin.Context) {
	var out struct {
		ID, BotID, SourceNodeID, TargetNodeID, Status, Error string
		CreatedAt, UpdatedAt                                 time.Time
		CompletedAt                                          *time.Time
	}
	err := database.Pool.QueryRow(c.Request.Context(), `SELECT id,bot_id,source_node_id,target_node_id,status,error,created_at,updated_at,completed_at FROM bot_migrations WHERE id=$1`, c.Param("id")).Scan(&out.ID, &out.BotID, &out.SourceNodeID, &out.TargetNodeID, &out.Status, &out.Error, &out.CreatedAt, &out.UpdatedAt, &out.CompletedAt)
	if err != nil {
		Error(c, http.StatusNotFound, "migration not found")
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *NodeHandler) MonitorAlerts(c *gin.Context) {
	h.refreshLocal()
	deadNodes := make([]gin.H, 0)
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT id,name,status,last_heartbeat FROM nodes WHERE status IN ('offline','draining') ORDER BY last_heartbeat NULLS FIRST`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, name, status string
			var heartbeat *time.Time
			if rows.Scan(&id, &name, &status, &heartbeat) == nil {
				deadNodes = append(deadNodes, gin.H{"id": id, "name": name, "status": status, "last_heartbeat": heartbeat})
			}
		}
	}
	downBots := make([]gin.H, 0)
	botRows, err := database.Pool.Query(c.Request.Context(), `SELECT id,username,COALESCE(node_id,'local'),status FROM bots WHERE status IN ('error','stopped') ORDER BY updated_at DESC LIMIT 100`)
	if err == nil {
		defer botRows.Close()
		for botRows.Next() {
			var id, username, nodeID, status string
			if botRows.Scan(&id, &username, &nodeID, &status) == nil {
				downBots = append(downBots, gin.H{"bot_id": id, "username": username, "node_id": nodeID, "status": status})
			}
		}
	}
	alerts := make([]gin.H, 0)
	alertRows, err := database.Pool.Query(c.Request.Context(), `SELECT source,MAX(created_at),COUNT(*) FROM ops_alerts GROUP BY source ORDER BY MAX(created_at) DESC LIMIT 50`)
	if err == nil {
		defer alertRows.Close()
		for alertRows.Next() {
			var key string
			var last time.Time
			var count int64
			if alertRows.Scan(&key, &last, &count) == nil {
				alerts = append(alerts, gin.H{"key": key, "last_sent": last, "count": count})
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"dead_nodes": deadNodes, "down_bots": downBots, "alerts": alerts})
}

func (h *NodeHandler) DeadTasks(c *gin.Context) {
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT id,bot_id,kind,payload,attempts,max_attempts,last_error,created_at,updated_at FROM worker_tasks WHERE tenant_id=$1 AND status='dead' ORDER BY updated_at DESC LIMIT 100`, middleware.GetTenantID(c))
	if err != nil {
		Error(c, http.StatusInternalServerError, "query dead tasks failed")
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var id, botID, kind, lastError string
		var payload json.RawMessage
		var attempts, maxAttempts int
		var createdAt, updatedAt time.Time
		if rows.Scan(&id, &botID, &kind, &payload, &attempts, &maxAttempts, &lastError, &createdAt, &updatedAt) == nil {
			items = append(items, gin.H{"id": id, "bot_id": botID, "kind": kind, "payload": payload, "attempts": attempts, "max_attempts": maxAttempts, "last_error": lastError, "created_at": createdAt, "updated_at": updatedAt})
		}
	}
	c.JSON(http.StatusOK, items)
}

func (h *NodeHandler) ReplayTask(c *gin.Context) {
	ok, err := taskqueue.ReplayDead(c.Request.Context(), database.Pool, middleware.GetTenantID(c), c.Param("id"))
	if err != nil {
		Error(c, http.StatusInternalServerError, "replay task failed")
		return
	}
	if !ok {
		Error(c, http.StatusConflict, "task is not dead or does not exist")
		return
	}
	Audit(c, "admin.task.replay", "worker_task", c.Param("id"), nil)
	c.JSON(http.StatusAccepted, gin.H{"id": c.Param("id"), "status": "pending"})
}

func (h *NodeHandler) TestMonitorAlert(c *gin.Context) {
	id := uuid.NewString()
	tenantID := middleware.GetTenantID(c)
	detail := map[string]interface{}{"requested_by": middleware.GetUserID(c), "test": true}
	raw, _ := json.Marshal(detail)
	if _, err := database.Pool.Exec(c.Request.Context(), `INSERT INTO ops_alerts(id,tenant_id,severity,source,title,detail,dedupe_key) VALUES($1,$2,'warning','monitor.test','Test alert',$3,$4)`, id, tenantID, raw, "monitor-test-"+id); err != nil {
		Error(c, http.StatusInternalServerError, "create test alert failed")
		return
	}
	opsalerts.Notify(database.Pool, id, tenantID, "warning", "Test alert", "monitor.test", detail)
	Audit(c, "admin.monitor.test", "monitor", "system", nil)
	c.JSON(http.StatusOK, gin.H{"message": "test alert queued", "alert_id": id})
}

func (h *NodeHandler) Bots(c *gin.Context) {
	rows, err := database.Pool.Query(context.Background(), `SELECT id,username,status FROM bots WHERE COALESCE(node_id,'local')=$1 ORDER BY created_at`, c.Param("id"))
	if err != nil {
		Error(c, 500, "query bots failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, username, status string
		if rows.Scan(&id, &username, &status) == nil {
			out = append(out, gin.H{"id": id, "username": username, "status": status, "process_status": status})
		}
	}
	c.JSON(200, out)
}

func (h *NodeHandler) Register(c *gin.Context) {
	token := c.GetHeader("X-Node-Token")
	if token == "" {
		token = strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	}
	if token == "" {
		token = c.Query("token")
	}
	if token == "" {
		var req struct {
			Token     string `json:"token"`
			NodeToken string `json:"node_token"`
		}
		if c.ShouldBindJSON(&req) == nil {
			token = req.Token
			if token == "" {
				token = req.NodeToken
			}
		}
	}
	sum := sha256.Sum256([]byte(token))
	var id, name string
	var wg bool
	var wgIP string
	err := database.Pool.QueryRow(context.Background(), `UPDATE nodes SET status='online',last_heartbeat=NOW(),updated_at=NOW() WHERE token_hash=$1 RETURNING id,name,wg_enabled,wg_internal_ip`, hex.EncodeToString(sum[:])).Scan(&id, &name, &wg, &wgIP)
	if err != nil {
		Error(c, 401, "invalid registration token")
		return
	}
	wgConfig := gin.H{"enabled": false}
	if wg {
		snapshot, _ := readWireGuardSnapshot(wireGuardDumpPath, time.Now())
		port := snapshot.Port
		if port == 0 {
			port = 51820
		}
		wgConfig = gin.H{
			"enabled": true, "node_ip": wgIP, "cp_public_key": snapshot.PublicKey,
			"cp_endpoint": os.Getenv("WIREGUARD_PUBLIC_ENDPOINT"), "cp_port": port,
			"control_plane_ip": "10.66.0.1", "allowed_ips": "10.66.0.0/24",
		}
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbHost := os.Getenv("DB_HOST")
		if dbHost == "" || dbHost == "localhost" || dbHost == "127.0.0.1" {
			dbHost = "10.66.0.1"
		}
		dbURL = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
			os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD"), dbHost,
			os.Getenv("DB_PORT"), os.Getenv("DB_NAME"))
	}
	redisHost := os.Getenv("REDIS_HOST")
	if redisHost == "" || redisHost == "localhost" || redisHost == "127.0.0.1" {
		redisHost = "10.66.0.1"
	}
	c.JSON(200, gin.H{
		"id": id, "node_id": id, "name": name, "wireguard": wgConfig, "wg_internal_ip": wgIP,
		"db_url": dbURL, "redis_addr": redisHost + ":" + os.Getenv("REDIS_PORT"),
		"encryption_key": os.Getenv("ENCRYPTION_KEY"), "supervisor_url": os.Getenv("PUBLIC_URL"),
	})
}
