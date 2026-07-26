package botengine

// IPC 协议类型 — Supervisor 与 Bot Worker 之间的通信

// HeartbeatRequest Worker → Supervisor 心跳
type HeartbeatRequest struct {
	BotID         string `json:"bot_id"`
	PID           int    `json:"pid"`
	Status        string `json:"status"`
	UptimeSeconds int    `json:"uptime_seconds"`
	WorkerPort    int    `json:"worker_port"`
}

// ProcessStatusInfo 进程状态信息（返回给前端）
type ProcessStatusInfo struct {
	BotID         string `json:"bot_id"`
	Status        string `json:"status"`          // starting/running/stopped/crashed/restarting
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
	ChatID     int64                     `json:"chat_id"`
	UserCmds   []map[string]interface{}  `json:"user_cmds"`
	AdminCmds  []map[string]interface{}  `json:"admin_cmds"`
}

// IPCSyncCommandsResponse Worker 返回同步结果
type IPCSyncCommandsResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	UserCmds  int    `json:"user_cmds"`
	AdminCmds int    `json:"admin_cmds"`
}
