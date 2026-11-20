package botengine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

// ProcessStatus 进程状态类型
type ProcessStatus string

const (
	StatusStarting   ProcessStatus = "starting"
	StatusRunning    ProcessStatus = "running"
	StatusStopped    ProcessStatus = "stopped"
	StatusCrashed    ProcessStatus = "crashed"
	StatusRestarting ProcessStatus = "restarting"
)

// BotProcess 单个 Bot 的子进程管理
type BotProcess struct {
	BotID         string
	Cmd           *exec.Cmd
	Status        ProcessStatus
	StartedAt     time.Time
	LastHeartbeat time.Time
	RestartCount  int
	PID           int
	WorkerPort    int
	LeaseToken    int64
	EncToken      string // 保留用于重启
	stopChan      chan struct{}
	done          chan struct{}
}

// ProcessManager 管理所有 Bot 子进程
type ProcessManager struct {
	processes     map[string]*BotProcess
	workerBin     string
	supervisorURL string
	nodeID        string
	ownerID       string
	leases        botLeaseStore
	mu            sync.RWMutex
	startMu       sync.Mutex
}

func NewProcessManager(workerBin, supervisorURL string) *ProcessManager {
	nodeID := os.Getenv("TBH_NODE_ID")
	if nodeID == "" {
		nodeID = "local"
	}
	var leases botLeaseStore
	if database.Pool != nil {
		leases = postgresBotLeaseStore{db: database.Pool}
	}
	return &ProcessManager{
		processes:     make(map[string]*BotProcess),
		workerBin:     workerBin,
		supervisorURL: supervisorURL,
		nodeID:        nodeID,
		ownerID:       nodeID + ":" + uuid.NewString(),
		leases:        leases,
	}
}

// StartBot 启动 Bot 子进程
func (pm *ProcessManager) StartBot(botID, encToken string) error {
	pm.startMu.Lock()
	defer pm.startMu.Unlock()
	pm.mu.Lock()
	// 已存在则先停止
	if existing, ok := pm.processes[botID]; ok {
		pm.mu.Unlock()
		pm.stopProcess(existing)
		pm.mu.Lock()
		delete(pm.processes, botID)
	}
	pm.mu.Unlock()

	var leaseToken int64
	if pm.leases != nil {
		var err error
		leaseToken, err = pm.leases.Acquire(context.Background(), botID, pm.nodeID, pm.ownerID, botLeaseTTL)
		if err != nil {
			return fmt.Errorf("acquire bot runtime lease: %w", err)
		}
	}

	// 从环境变量获取连接信息（supervisor 自己也读同样的 .env）
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
			os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD"),
			os.Getenv("DB_HOST"), os.Getenv("DB_PORT"), os.Getenv("DB_NAME"))
	}
	redisAddr := os.Getenv("REDIS_HOST") + ":" + os.Getenv("REDIS_PORT")
	encKey := os.Getenv("ENCRYPTION_KEY")

	proc := &BotProcess{
		BotID:      botID,
		EncToken:   encToken,
		Status:     StatusStarting,
		LeaseToken: leaseToken,
		StartedAt:  time.Now(),
		stopChan:   make(chan struct{}),
		done:       make(chan struct{}),
	}

	workerArgs := []string{"-bot-id", botID}
	cmd := exec.Command(pm.workerBin, workerArgs...)
	if prlimit, err := exec.LookPath("prlimit"); err == nil {
		memoryMB := envInt("TBH_WORKER_MEMORY_MB", 768)
		noFile := envInt("TBH_WORKER_NOFILE", 256)
		args := []string{fmt.Sprintf("--as=%d", int64(memoryMB)*1024*1024), fmt.Sprintf("--nofile=%d", noFile), "--", pm.workerBin}
		args = append(args, workerArgs...)
		cmd = exec.Command(prlimit, args...)
	}
	cmd.Env = append(cmd.Environ(),
		"TBH_BOT_ID="+botID,
		"TBH_BOT_TOKEN_ENC="+encToken,
		"TBH_DB_URL="+dbURL,
		"TBH_REDIS_ADDR="+redisAddr,
		"TBH_ENCRYPTION_KEY="+encKey,
		"TBH_SUPERVISOR_URL="+pm.supervisorURL,
		"TBH_BOT_LEASE_OWNER="+pm.ownerID,
		"TBH_BOT_LEASE_TOKEN="+strconv.FormatInt(leaseToken, 10),
		"TBH_NODE_TOKEN="+os.Getenv("TBH_NODE_TOKEN"),
		"TBH_NODE_ID="+pm.nodeID,
		"TBH_NODE_ADDRESS="+autoDetectNodeAddress(),
		"TBH_RUNTIME_VERSION="+os.Getenv("TBH_RUNTIME_VERSION"),
	)

	// Webhook 模式：若配置了 BOT_WEBHOOK_DOMAIN，则通知 worker 不走 Long Polling，
	// 并异步向 Telegram 注册 Webhook 回调地址（更新由 Supervisor 转发给 worker）
	webhookEnabled, webhookDomain, webhookSecret := loadWebhookConfig()
	if webhookEnabled && webhookDomain != "" {
		cmd.Env = append(cmd.Env, "TBH_WEBHOOK_MODE=1")
		if rawToken, derr := middleware.DecryptToken(encToken); derr == nil {
			go setTelegramWebhook(rawToken, webhookDomain, webhookSecret, botID)
		}
	}

	// 继承父进程(stdout/stderr)，由 systemd 捕获进 journal（此前设为 nil 会被导向 /dev/null，导致 worker 日志丢失）
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		if pm.leases != nil {
			_ = pm.leases.Release(context.Background(), botID, pm.ownerID, leaseToken)
		}
		return fmt.Errorf("启动 worker 进程失败: %w", err)
	}

	proc.Cmd = cmd
	proc.PID = cmd.Process.Pid
	proc.Status = StatusStarting

	pm.mu.Lock()
	pm.processes[botID] = proc
	pm.mu.Unlock()

	log.Printf("🚀 Bot %s 子进程已启动 (PID: %d)", botID, proc.PID)

	// 等待进程退出（异步）
	go pm.waitProcess(proc)

	return nil
}

// waitProcess 等待子进程退出并处理重启
func (pm *ProcessManager) waitProcess(proc *BotProcess) {
	err := proc.Cmd.Wait()
	close(proc.done)

	pm.mu.Lock()
	if proc.Status == StatusStopped {
		// 手动停止，不重启
		log.Printf("🛑 Bot %s 进程已正常停止", proc.BotID)
		delete(pm.processes, proc.BotID)
		pm.mu.Unlock()
		return
	}
	pm.mu.Unlock()

	if err != nil {
		log.Printf("💥 Bot %s 进程异常退出: %v", proc.BotID, err)
	}

	// 自动重启（指数退避，最多 5 次）
	pm.autoRestart(proc)
}

// autoRestart 自动重启崩溃的子进程
func (pm *ProcessManager) autoRestart(proc *BotProcess) {
	maxRestarts := 5
	delay := 5 * time.Second

	for attempt := 1; attempt <= maxRestarts; attempt++ {
		// 检查是否被手动停止
		pm.mu.RLock()
		current, exists := pm.processes[proc.BotID]
		pm.mu.RUnlock()
		if !exists || current.Status == StatusStopped {
			log.Printf("🛑 Bot %s 已停止，不再重启", proc.BotID)
			return
		}

		log.Printf("🔄 Bot %s 第 %d 次重启（%v 后）", proc.BotID, attempt, delay)
		time.Sleep(delay)
		delay *= 2

		// 重新设置状态
		pm.mu.Lock()
		current.Status = StatusRestarting
		current.RestartCount = attempt
		pm.mu.Unlock()

		// 重新启动
		if err := pm.StartBot(proc.BotID, proc.EncToken); err != nil {
			log.Printf("❌ Bot %s 第 %d 次重启失败: %v", proc.BotID, attempt, err)
			continue
		}

		// 启动成功，等待新进程
		pm.mu.RLock()
		newProc, exists := pm.processes[proc.BotID]
		pm.mu.RUnlock()
		if !exists {
			return
		}
		// 新进程的 waitProcess 会接管监控
		_ = newProc
		return
	}

	// 超过最大重启次数
	log.Printf("❌ Bot %s 超过最大重启次数 %d，标记为 error", proc.BotID, maxRestarts)
	pm.mu.Lock()
	delete(pm.processes, proc.BotID)
	pm.mu.Unlock()
	database.Pool.Exec(context.Background(),
		`UPDATE bots SET status = 'error' WHERE id = $1`, proc.BotID)
}

// stopProcess 停止单个进程（内部方法，不持锁）
func (pm *ProcessManager) stopProcess(proc *BotProcess) {
	proc.Status = StatusStopped
	// Webhook 模式下，停止前撤销 Telegram Webhook，避免回调继续发往已停止的实例
	webhookEnabled, _, _ := loadWebhookConfig()
	if webhookEnabled {
		if rawToken, derr := middleware.DecryptToken(proc.EncToken); derr == nil {
			deleteTelegramWebhook(rawToken)
		}
	}
	if proc.Cmd != nil && proc.Cmd.Process != nil {
		proc.Cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-proc.done:
		case <-time.After(10 * time.Second):
			proc.Cmd.Process.Kill()
			<-proc.done
		}
	}
	if pm.leases != nil && proc.LeaseToken > 0 {
		_ = pm.leases.Release(context.Background(), proc.BotID, pm.ownerID, proc.LeaseToken)
	}
}

// StopBot 停止 Bot 子进程
func (pm *ProcessManager) StopBot(botID string) {
	pm.mu.Lock()
	proc, ok := pm.processes[botID]
	pm.mu.Unlock()
	if !ok {
		return
	}
	pm.stopProcess(proc)
	pm.mu.Lock()
	delete(pm.processes, botID)
	pm.mu.Unlock()
	log.Printf("🛑 Bot %s 已停止", botID)
}

// RestartBot 重启 Bot 子进程
func (pm *ProcessManager) RestartBot(botID string) error {
	pm.mu.RLock()
	proc, ok := pm.processes[botID]
	pm.mu.RUnlock()
	if !ok {
		return fmt.Errorf("bot %s 未运行", botID)
	}
	encToken := proc.EncToken
	pm.StopBot(botID)
	time.Sleep(1 * time.Second)
	return pm.StartBot(botID, encToken)
}

// IsOnline 检查 Bot 是否在线
func (pm *ProcessManager) IsOnline(botID string) bool {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	proc, ok := pm.processes[botID]
	if !ok {
		return false
	}
	return proc.Status == StatusRunning || proc.Status == StatusStarting
}

// GetProcessStatus 获取进程状态
func (pm *ProcessManager) GetProcessStatus(botID string) *ProcessStatusInfo {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	proc, ok := pm.processes[botID]
	if !ok {
		return &ProcessStatusInfo{
			BotID:  botID,
			Status: string(StatusStopped),
		}
	}
	uptime := 0
	if !proc.StartedAt.IsZero() {
		uptime = int(time.Since(proc.StartedAt).Seconds())
	}
	return &ProcessStatusInfo{
		BotID:         botID,
		Status:        string(proc.Status),
		PID:           proc.PID,
		StartedAt:     proc.StartedAt.Format(time.RFC3339),
		LastHeartbeat: proc.LastHeartbeat.Format(time.RFC3339),
		RestartCount:  proc.RestartCount,
		UptimeSeconds: uptime,
	}
}

func (pm *ProcessManager) ListProcessStatus() []ProcessStatusInfo {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	result := make([]ProcessStatusInfo, 0, len(pm.processes))
	for _, proc := range pm.processes {
		uptime := 0
		if !proc.StartedAt.IsZero() {
			uptime = int(time.Since(proc.StartedAt).Seconds())
		}
		result = append(result, ProcessStatusInfo{
			BotID:         proc.BotID,
			Status:        string(proc.Status),
			PID:           proc.PID,
			StartedAt:     proc.StartedAt.Format(time.RFC3339),
			LastHeartbeat: proc.LastHeartbeat.Format(time.RFC3339),
			RestartCount:  proc.RestartCount,
			UptimeSeconds: uptime,
		})
	}
	return result
}

// HandleHeartbeat 处理 Worker 的心跳
func (pm *ProcessManager) HandleHeartbeat(req HeartbeatRequest) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	proc, ok := pm.processes[req.BotID]
	if !ok {
		// 收到未知 bot 的心跳，可能进程刚被停止
		return
	}
	proc.LastHeartbeat = time.Now()
	proc.Status = StatusRunning
	if req.WorkerPort > 0 {
		proc.WorkerPort = req.WorkerPort
	}
}

// MonitorLoop 监控循环，检查心跳超时
func (pm *ProcessManager) MonitorLoop() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		pm.reconcileAssignments()
		pm.mu.RLock()
		var timedOut []*BotProcess
		for _, proc := range pm.processes {
			if proc.Status == StatusRunning && (time.Since(proc.LastHeartbeat) > 30*time.Second || !workerHealthy(proc.WorkerPort)) {
				timedOut = append(timedOut, proc)
			}
		}
		pm.mu.RUnlock()

		for _, proc := range timedOut {
			log.Printf("⚠️ Bot %s 心跳超时（最后心跳: %v），标记为 crashed", proc.BotID, proc.LastHeartbeat)
			pm.mu.Lock()
			proc.Status = StatusCrashed
			pm.mu.Unlock()
			// 杀死进程，触发自动重启
			if proc.Cmd != nil && proc.Cmd.Process != nil {
				proc.Cmd.Process.Kill()
			}
		}
	}
}

// StartAll 启动所有活跃的 Bot
func (pm *ProcessManager) StartAll() error {
	rows, err := database.Pool.Query(context.Background(), `
		SELECT b.id,b.token_enc FROM bots b
		WHERE b.status='active' AND COALESCE(b.node_id,'local')=$1
		AND NOT EXISTS(
			SELECT 1 FROM node_migrations m
			WHERE m.bot_id=b.id AND m.source_node_id=$1
			AND m.status IN ('pending','starting_target','running')
			AND m.expires_at>NOW()
		)`, pm.nodeID)
	if err != nil {
		return fmt.Errorf("查询 bots 失败: %w", err)
	}
	defer rows.Close()

	var bots []struct {
		ID       string
		TokenEnc string
	}
	for rows.Next() {
		var b struct {
			ID       string
			TokenEnc string
		}
		if err := rows.Scan(&b.ID, &b.TokenEnc); err != nil {
			continue
		}
		bots = append(bots, b)
	}

	for _, b := range bots {
		if err := pm.StartBot(b.ID, b.TokenEnc); err != nil {
			log.Printf("❌ 启动 Bot %s 失败: %v", b.ID, err)
		}
	}

	log.Printf("✅ 已启动 %d 个 bot 子进程", len(bots))
	return nil
}

func (pm *ProcessManager) reconcileAssignments() {
	nodeID := pm.nodeID
	rows, err := database.Pool.Query(context.Background(), `SELECT b.id,b.token_enc,
		EXISTS(SELECT 1 FROM node_migrations m WHERE m.bot_id=b.id AND m.target_node_id=$1
			AND m.status IN ('pending','starting_target','running') AND m.expires_at>NOW()) AS target_handoff,
		EXISTS(SELECT 1 FROM node_migrations m WHERE m.bot_id=b.id AND m.source_node_id=$1
			AND m.status IN ('pending','starting_target','running') AND m.expires_at>NOW()) AS source_handoff
		FROM bots b WHERE b.status='active' AND (COALESCE(b.node_id,'local')=$1 OR
		EXISTS(SELECT 1 FROM node_migrations m WHERE m.bot_id=b.id AND m.target_node_id=$1
			AND m.status IN ('pending','starting_target','running') AND m.expires_at>NOW()) OR
		EXISTS(SELECT 1 FROM node_migrations m WHERE m.bot_id=b.id AND m.source_node_id=$1
			AND m.status IN ('pending','starting_target','running') AND m.expires_at>NOW()))`, nodeID)
	if err != nil {
		return
	}
	assigned := map[string]string{}
	handoffs := map[string]bool{}
	sourceHandoffs := map[string]bool{}
	for rows.Next() {
		var id, token string
		var targetHandoff, sourceHandoff bool
		if rows.Scan(&id, &token, &targetHandoff, &sourceHandoff) == nil {
			if !sourceHandoff {
				assigned[id] = token
			}
			handoffs[id] = targetHandoff
			sourceHandoffs[id] = sourceHandoff
		}
	}
	rows.Close()
	pm.mu.RLock()
	running := make([]string, 0, len(pm.processes))
	for id := range pm.processes {
		running = append(running, id)
	}
	pm.mu.RUnlock()
	for _, id := range running {
		if _, ok := assigned[id]; !ok || sourceHandoffs[id] {
			pm.StopBot(id)
			continue
		}
		pm.mu.RLock()
		proc := pm.processes[id]
		pm.mu.RUnlock()
		if pm.leases != nil && proc != nil && pm.leases.Renew(context.Background(), id, pm.ownerID, proc.LeaseToken, botLeaseTTL) != nil {
			log.Printf("bot lease lost bot=%s node=%s token=%d", id, nodeID, proc.LeaseToken)
			pm.StopBot(id)
		}
	}
	for id, token := range assigned {
		if !pm.IsOnline(id) {
			if err := pm.StartBot(id, token); err != nil {
				log.Printf("assignment start failed bot=%s node=%s: %v", id, nodeID, err)
				continue
			}
			if handoffs[id] && !sourceHandoffs[id] {
				go pm.acknowledgeAssignment(id)
			}
		}
	}
}

// acknowledgeAssignment tells the control plane that a remote migration is
// safe to finalize only after this node holds the bot runtime lease.
func (pm *ProcessManager) acknowledgeAssignment(botID string) {
	var migrationID string
	if database.Pool.QueryRow(context.Background(), `SELECT id FROM node_migrations
		WHERE bot_id=$1 AND target_node_id=$2 AND status='starting_target'
		AND expires_at>NOW() ORDER BY created_at DESC LIMIT 1`, botID, pm.nodeID).Scan(&migrationID) != nil {
		return
	}
	if pm.nodeID == "local" {
		if err := FinalizeMigrationForNode(context.Background(), database.Pool, migrationID, pm.nodeID); err != nil {
			log.Printf("local migration acknowledgement failed bot=%s migration=%s: %v", botID, migrationID, err)
		}
		return
	}
	nodeToken := os.Getenv("TBH_NODE_TOKEN")
	if nodeToken == "" || pm.supervisorURL == "" {
		return
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(pm.supervisorURL, "/")+"/api/internal/node-migrations/"+migrationID+"/ack", nil)
	if err != nil {
		return
	}
	req.Header.Set("X-Node-Token", nodeToken)
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		log.Printf("migration acknowledgement failed bot=%s migration=%s: %v", botID, migrationID, err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Printf("migration acknowledgement rejected bot=%s migration=%s status=%d", botID, migrationID, resp.StatusCode)
	}
}

// StopAll 停止所有子进程
func (pm *ProcessManager) StopAll() {
	pm.mu.Lock()
	processes := make([]*BotProcess, 0, len(pm.processes))
	for _, proc := range pm.processes {
		processes = append(processes, proc)
	}
	pm.mu.Unlock()
	for _, proc := range processes {
		pm.stopProcess(proc)
	}
	pm.mu.Lock()
	pm.processes = make(map[string]*BotProcess)
	pm.mu.Unlock()
}

// IPCChatByID 通过 Worker IPC 解析群组
func (pm *ProcessManager) IPCChatByID(botID string, chatID int64) (*IPCChatByIDResponse, error) {
	pm.mu.RLock()
	proc, ok := pm.processes[botID]
	pm.mu.RUnlock()
	if !ok || proc.WorkerPort == 0 {
		return nil, fmt.Errorf("bot 未运行或 IPC 端口未知")
	}

	reqBody, _ := json.Marshal(IPCChatByIDRequest{ChatID: chatID})
	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/ipc/chat-by-id", proc.WorkerPort),
		"application/json",
		bytes.NewReader(reqBody),
	)
	if err != nil {
		return nil, fmt.Errorf("IPC 调用失败: %w", err)
	}
	defer resp.Body.Close()

	var result IPCChatByIDResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return &result, nil
}

// IPCSyncCommands 通过 Worker IPC 同步命令
func (pm *ProcessManager) IPCSyncCommands(botID string, req IPCSyncCommandsRequest) (*IPCSyncCommandsResponse, error) {
	pm.mu.RLock()
	proc, ok := pm.processes[botID]
	pm.mu.RUnlock()
	if !ok || proc.WorkerPort == 0 {
		return nil, fmt.Errorf("bot 未运行或 IPC 端口未知")
	}

	reqBody, _ := json.Marshal(req)
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Post(
		fmt.Sprintf("http://127.0.0.1:%d/ipc/sync-commands", proc.WorkerPort),
		"application/json",
		bytes.NewReader(reqBody),
	)
	if err != nil {
		return nil, fmt.Errorf("IPC 调用失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("worker command sync failed: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var result IPCSyncCommandsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if !result.Success {
		return &result, fmt.Errorf("worker command sync failed: %s", result.Message)
	}
	return &result, nil
}

// ============ Telegram Webhook 注册（仅 Webhook 模式使用） ============

func setTelegramWebhook(token, domain, secret, botID string) {
	if token == "" || domain == "" {
		return
	}
	payload := map[string]interface{}{
		"url":                  fmt.Sprintf("https://%s/webhook/%s", domain, botID),
		"drop_pending_updates": true,
		"allowed_updates": []string{
			"message", "edited_message", "channel_post", "edited_channel_post",
			"callback_query", "my_chat_member", "chat_member", "chat_join_request",
		},
	}
	if secret != "" {
		payload["secret_token"] = secret
	}
	postTelegramWebhook(fmt.Sprintf("https://api.telegram.org/bot%s/setWebhook", token), payload)
}

func deleteTelegramWebhook(token string) {
	if token == "" {
		return
	}
	postTelegramWebhook(
		fmt.Sprintf("https://api.telegram.org/bot%s/deleteWebhook", token),
		map[string]interface{}{"drop_pending_updates": false},
	)
}

func postTelegramWebhook(url string, payload map[string]interface{}) {
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		log.Printf("⚠️ Telegram Webhook API 调用失败: %v", err)
		return
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	log.Printf("Telegram Webhook API status=%d response=%s", resp.StatusCode, string(respBody))
}

func loadWebhookConfig() (bool, string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	enabled := database.GetBoolSetting(ctx, "bot_webhook_enabled", false)
	domain := database.GetSetting(ctx, "bot_webhook_domain", os.Getenv("BOT_WEBHOOK_DOMAIN"))
	secret := database.GetSetting(ctx, "bot_webhook_secret", os.Getenv("WEBHOOK_SECRET"))
	return enabled, domain, secret
}

// 避免未使用导入
var _ = strconv.Itoa

func envInt(key string, fallback int) int {
	v, err := strconv.Atoi(os.Getenv(key))
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

// The control plane needs a reachable address for diagnostics. Operators can
// set TBH_NODE_ADDRESS; otherwise the WG interface is preferred when present.
func autoDetectNodeAddress() string {
	if address := strings.TrimSpace(os.Getenv("TBH_NODE_ADDRESS")); address != "" {
		return address
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range interfaces {
		if iface.Name != "wg0" || iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err == nil && len(addrs) > 0 {
			host, _, err := net.ParseCIDR(addrs[0].String())
			if err == nil {
				return host.String()
			}
		}
	}
	return ""
}

func workerHealthy(port int) bool {
	if port <= 0 {
		return false
	}
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/ipc/health", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
