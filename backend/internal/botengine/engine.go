package botengine

import (
	"sync"

	"github.com/telegrambothub/backend/internal/skills"
)

// Engine 多 Bot 管理器 — 委托给 ProcessManager 管理子进程
type Engine struct {
	pm       *ProcessManager
	registry *skills.SkillRegistry
	mu       sync.RWMutex
}

func NewEngine(registry *skills.SkillRegistry, workerBin, supervisorURL string, startMonitor bool) *Engine {
	pm := NewProcessManager(workerBin, supervisorURL)
	if startMonitor {
		go pm.MonitorLoop()
	}
	return &Engine{
		pm:       pm,
		registry: registry,
	}
}

// StartBot 启动一个 bot 子进程
func (e *Engine) StartBot(botID, encryptedToken string) error {
	return e.pm.StartBot(botID, encryptedToken)
}

// StopBot 停止一个 bot 子进程
func (e *Engine) StopBot(botID string) {
	e.pm.StopBot(botID)
}

// RestartBot 重启 bot 子进程
func (e *Engine) RestartBot(botID string) error {
	return e.pm.RestartBot(botID)
}

// IsOnline 检查 bot 是否在线
func (e *Engine) IsOnline(botID string) bool {
	return e.pm.IsOnline(botID)
}

// GetProcessStatus 获取进程状态
func (e *Engine) GetProcessStatus(botID string) *ProcessStatusInfo {
	return e.pm.GetProcessStatus(botID)
}

func (e *Engine) ListProcessStatus() []ProcessStatusInfo {
	return e.pm.ListProcessStatus()
}

// HandleHeartbeat 处理 worker 心跳
func (e *Engine) HandleHeartbeat(req HeartbeatRequest) {
	e.pm.HandleHeartbeat(req)
}

// GetWorkerPort 返回某个 bot worker 的 IPC 端口（用于 Webhook 转发）
func (e *Engine) GetWorkerPort(botID string) int {
	return e.pm.GetWorkerPort(botID)
}

// ForwardWebhook 将 Telegram Webhook 更新转发给对应 worker 的 IPC 端点
func (e *Engine) ForwardWebhook(botID string, body []byte) error {
	return e.pm.ForwardWebhook(botID, body)
}

// IPCChatByID 通过 IPC 解析群组
func (e *Engine) IPCChatByID(botID string, chatID int64) (*IPCChatByIDResponse, error) {
	return e.pm.IPCChatByID(botID, chatID)
}

// IPCSyncCommands 通过 IPC 同步命令
func (e *Engine) IPCSyncCommands(botID string, req IPCSyncCommandsRequest) (*IPCSyncCommandsResponse, error) {
	return e.pm.IPCSyncCommands(botID, req)
}

// StartAll 启动所有活跃的 bot
func (e *Engine) StartAll() error {
	return e.pm.StartAll()
}

// StopAll 停止所有 bot
func (e *Engine) StopAll() {
	e.pm.StopAll()
}

// Registry 返回技能注册中心
func (e *Engine) Registry() *skills.SkillRegistry {
	return e.registry
}
