package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/database"
)

type NodeHandler struct{}

func NewNodeHandler() *NodeHandler { return &NodeHandler{} }

type nodeHeartbeat struct {
	NodeID       string  `json:"node_id"`
	Address      string  `json:"address"`
	CPUPercent   float32 `json:"cpu_percent"`
	MemPercent   float32 `json:"mem_percent"`
	MemUsedMB    int64   `json:"mem_used_mb"`
	MemTotalMB   int64   `json:"mem_total_mb"`
	Load1        float32 `json:"load1"`
	WorkerCount  int     `json:"worker_count"`
	Version      string  `json:"version"`
	WGPublicKey  string  `json:"wg_public_key"`
	WGInternalIP string  `json:"wg_internal_ip"`
	WGEndpoint   string  `json:"wg_endpoint"`
}

func (h *NodeHandler) refreshLocal() {
	_, _ = database.Pool.Exec(context.Background(), `UPDATE nodes SET status='online',last_heartbeat=NOW(),updated_at=NOW(),worker_count=(SELECT COUNT(*) FROM bots WHERE status='active' AND COALESCE(node_id,'local')='local') WHERE id='local'`)
	_, _ = database.Pool.Exec(context.Background(), `UPDATE nodes SET status='offline' WHERE id<>'local' AND last_heartbeat<NOW()-INTERVAL '2 minutes' AND status<>'draining'`)
}

func (h *NodeHandler) List(c *gin.Context) {
	h.refreshLocal()
	rows, err := database.Pool.Query(context.Background(), `SELECT n.id,n.name,n.address,n.status,n.capacity,n.cpu_percent,n.mem_percent,n.mem_used_mb,n.mem_total_mb,n.load1,n.worker_count,n.worker_count,n.worker_count,n.version,n.last_heartbeat,n.created_at,n.is_default,n.order_index,n.wg_enabled,n.wg_public_key,n.wg_internal_ip,n.wg_endpoint FROM nodes n ORDER BY CASE WHEN id='local' THEN 0 ELSE 1 END,is_default DESC,order_index,created_at`)
	if err != nil {
		Error(c, 500, "query nodes failed")
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, name, address, status, version, wgKey, wgIP, wgEndpoint string
		var capacity, workers, running, total, order int
		var cpu, mem, load float32
		var memUsed, memTotal int64
		var heartbeat, created *time.Time
		var def, wg bool
		if rows.Scan(&id, &name, &address, &status, &capacity, &cpu, &mem, &memUsed, &memTotal, &load, &workers, &running, &total, &version, &heartbeat, &created, &def, &order, &wg, &wgKey, &wgIP, &wgEndpoint) == nil {
			out = append(out, gin.H{"id": id, "name": name, "address": address, "status": status, "capacity": capacity, "cpu_percent": cpu, "mem_percent": mem, "mem_used_mb": memUsed, "mem_total_mb": memTotal, "load1": load, "worker_count": workers, "running_workers": running, "total_workers": total, "version": version, "last_heartbeat": heartbeat, "created_at": created, "is_default": def, "order_index": order, "wg_enabled": wg, "wg_public_key": wgKey, "wg_internal_ip": wgIP, "wg_endpoint": wgEndpoint})
		}
	}
	c.JSON(http.StatusOK, out)
}

func (h *NodeHandler) Get(c *gin.Context) {
	h.refreshLocal()
	rows, err := database.Pool.Query(context.Background(), `SELECT id,name,address,status,capacity,cpu_percent,mem_percent,mem_used_mb,mem_total_mb,load1,worker_count,version,last_heartbeat,created_at,is_default,order_index,wg_enabled,wg_public_key,wg_internal_ip,wg_endpoint FROM nodes WHERE id=$1`, c.Param("id"))
	if err != nil {
		Error(c, 404, "node not found")
		return
	}
	defer rows.Close()
	if !rows.Next() {
		Error(c, 404, "node not found")
		return
	}
	var id, name, address, status, version, wgKey, wgIP, wgEndpoint string
	var capacity, workers, order int
	var cpu, mem, load float32
	var memUsed, memTotal int64
	var heartbeat, created *time.Time
	var def, wg bool
	if rows.Scan(&id, &name, &address, &status, &capacity, &cpu, &mem, &memUsed, &memTotal, &load, &workers, &version, &heartbeat, &created, &def, &order, &wg, &wgKey, &wgIP, &wgEndpoint) != nil {
		Error(c, 500, "read node failed")
		return
	}
	c.JSON(200, gin.H{"id": id, "name": name, "address": address, "status": status, "capacity": capacity, "cpu_percent": cpu, "mem_percent": mem, "mem_used_mb": memUsed, "mem_total_mb": memTotal, "load1": load, "worker_count": workers, "running_workers": workers, "total_workers": workers, "version": version, "last_heartbeat": heartbeat, "created_at": created, "is_default": def, "order_index": order, "wg_enabled": wg, "wg_public_key": wgKey, "wg_internal_ip": wgIP, "wg_endpoint": wgEndpoint})
}

func (h *NodeHandler) Create(c *gin.Context) {
	var req struct {
		Name      string `json:"name" binding:"required"`
		Capacity  int    `json:"capacity"`
		WireGuard bool   `json:"wireguard"`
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
	_, err := database.Pool.Exec(context.Background(), `INSERT INTO nodes(id,name,token_hash,status,capacity,wg_enabled,order_index) VALUES($1,$2,$3,'offline',$4,$5,(SELECT COALESCE(MAX(order_index),-1)+1 FROM nodes WHERE id<>'local'))`, id, req.Name, hex.EncodeToString(sum[:]), req.Capacity, req.WireGuard)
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
	tag, err := database.Pool.Exec(context.Background(), `UPDATE nodes SET address=COALESCE(NULLIF($3,''),address),status=CASE WHEN status='draining' THEN status ELSE 'online' END,cpu_percent=$4,mem_percent=$5,mem_used_mb=$6,mem_total_mb=$7,load1=$8,worker_count=$9,version=$10,last_heartbeat=NOW(),updated_at=NOW(),wg_public_key=COALESCE(NULLIF($11,''),wg_public_key),wg_internal_ip=COALESCE(NULLIF($12,''),wg_internal_ip),wg_endpoint=COALESCE(NULLIF($13,''),wg_endpoint) WHERE id=$1 AND token_hash=$2`, id, hex.EncodeToString(sum[:]), req.Address, req.CPUPercent, req.MemPercent, req.MemUsedMB, req.MemTotalMB, req.Load1, req.WorkerCount, req.Version, req.WGPublicKey, req.WGInternalIP, req.WGEndpoint)
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 401, "invalid node token")
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func (h *NodeHandler) Update(c *gin.Context) {
	var req struct {
		Name     *string `json:"name"`
		Address  *string `json:"address"`
		Capacity *int    `json:"capacity"`
		Draining *bool   `json:"draining"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, 400, "invalid node")
		return
	}
	_, err := database.Pool.Exec(context.Background(), `UPDATE nodes SET name=COALESCE($2,name),address=COALESCE($3,address),capacity=COALESCE($4,capacity),status=CASE WHEN $5::boolean IS NULL THEN status WHEN $5 THEN 'draining' ELSE 'online' END,updated_at=NOW() WHERE id=$1`, c.Param("id"), req.Name, req.Address, req.Capacity, req.Draining)
	if err != nil {
		Error(c, 500, "update node failed")
		return
	}
	OKMessage(c, "ok")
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
