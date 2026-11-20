package botengine

import (
	"bytes"
	"context"
	"fmt"
	"net/http"

	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/taskqueue"
)

// IPC 协议类型 — Supervisor 与 Bot Worker 之间的通信

// HeartbeatRequest Worker → Supervisor 心跳
type HeartbeatRequest struct {
	BotID         string `json:"bot_id"`
	PID           int    `json:"pid"`
	Status        string `json:"status"`
	UptimeSeconds int    `json:"uptime_seconds"`
	WorkerPort    int    `json:"worker_port"`
}

// NodeHeartbeatSnapshot is sent by a remote execution worker. Resource
// sampling is expanded by the node agent, not by one Bot process.
type NodeHeartbeatSnapshot struct {
	NodeID  string `json:"node_id"`
	Address string `json:"address"`
	Version string `json:"version"`
}

// ProcessStatusInfo 进程状态信息（返回给前端）
type ProcessStatusInfo struct {
	BotID         string `json:"bot_id"`
	Status        string `json:"status"` // starting/running/stopped/crashed/restarting
	PID           int    `json:"pid"`
	StartedAt     string `json:"started_at"`
	LastHeartbeat string `json:"last_heartbeat"`
	RestartCount  int    `json:"restart_count"`
	UptimeSeconds int    `json:"uptime_seconds"`
}

// IPCChatByIDRequest Supervisor → Worker: 解析群组
type IPCChatByIDRequest struct {
	ChatID int64 `json:"chat_id"`
}

// IPCChatByIDResponse Worker 返回群组信息
type IPCChatByIDResponse struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

// IPCSyncCommandsRequest Supervisor → Worker: 同步命令
type IPCSyncCommandsRequest struct {
	ChatID    int64                    `json:"chat_id"`
	Version   int                      `json:"version"`
	Checksum  string                   `json:"checksum"`
	UserCmds  []map[string]interface{} `json:"user_cmds"`
	AdminCmds []map[string]interface{} `json:"admin_cmds"`
}

// IPCSyncCommandsResponse Worker 返回同步结果
type IPCSyncCommandsResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	Version   int    `json:"version"`
	Checksum  string `json:"checksum"`
	UserCmds  int    `json:"user_cmds"`
	AdminCmds int    `json:"admin_cmds"`
}

// ForwardWebhook Supervisor → Worker：将 Telegram Webhook 原始更新转发给 worker
// 由 worker 的 /ipc/webhook 端点接收并喂给 telebot.ProcessUpdate 处理
func (pm *ProcessManager) ForwardWebhook(botID string, body []byte) error {
	pm.mu.RLock()
	proc, ok := pm.processes[botID]
	pm.mu.RUnlock()
	if !ok || proc.WorkerPort == 0 {
		return taskqueue.Enqueue(context.Background(), database.Pool, botID, "telegram_update", body)
	}

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/ipc/webhook", proc.WorkerPort),
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		if queueErr := taskqueue.Enqueue(context.Background(), database.Pool, botID, "telegram_update", body); queueErr == nil {
			return nil
		}
		return fmt.Errorf("IPC 转发失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if queueErr := taskqueue.Enqueue(context.Background(), database.Pool, botID, "telegram_update", body); queueErr == nil {
			return nil
		}
		return fmt.Errorf("IPC returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// GetWorkerPort 返回 bot 的 worker IPC 端口
func (pm *ProcessManager) GetWorkerPort(botID string) int {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	if proc, ok := pm.processes[botID]; ok {
		return proc.WorkerPort
	}
	return 0
}
