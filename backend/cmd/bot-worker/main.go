package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/handlers"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/skills"
	"github.com/telegrambothub/backend/internal/taskqueue"
	"github.com/telegrambothub/backend/internal/twoway"
	telebot "gopkg.in/telebot.v3"
)

func main() {
	botID := os.Getenv("TBH_BOT_ID")
	tenantID := ""
	encToken := os.Getenv("TBH_BOT_TOKEN_ENC")
	dbURL := os.Getenv("TBH_DB_URL")
	redisAddr := os.Getenv("TBH_REDIS_ADDR")
	encKey := os.Getenv("TBH_ENCRYPTION_KEY")
	supervisorURL := os.Getenv("TBH_SUPERVISOR_URL")

	if botID == "" || encToken == "" {
		log.Fatalf("❌ 缺少必要环境变量 TBH_BOT_ID 或 TBH_BOT_TOKEN_ENC")
	}

	// 1. 初始化加密 & 解密 token
	middleware.InitEncryption(encKey)
	token, err := middleware.DecryptToken(encToken)
	if err != nil {
		log.Fatalf("❌ Token 解密失败: %v", err)
	}

	// 2. 连接数据库
	if err := database.Connect(dbURL); err != nil {
		log.Fatalf("❌ 数据库连接失败: %v", err)
	}
	defer database.Close()
	if err := database.Pool.QueryRow(context.Background(), `SELECT tenant_id::text FROM bots WHERE id=$1`, botID).Scan(&tenantID); err != nil {
		log.Fatalf("❌ 无法读取 bot 所属租户: %v", err)
	}

	// 3. 连接 Redis
	if err := database.ConnectRedis(redisAddr); err != nil {
		log.Fatalf("❌ Redis 连接失败: %v", err)
	}

	// 4. 注册技能
	registry := skills.NewRegistry()
	skillsToRegister := []skills.Skill{
		&skills.AntiSpam{},
		&skills.AntiFlood{},
		&skills.Captcha{},
		&skills.Welcome{},
		&skills.AutoReply{},
		&skills.WarnSystem{},
		&skills.Stats{},
		&skills.Alert{},
		&skills.AIAssistant{},
		&skills.TypeLocks{},
		&skills.ContentFilter{},
		&skills.Rules{},
		// 新增技能
		&skills.ScheduledMessages{},
		&skills.Reminder{},
		&skills.Polls{},
		&skills.CustomCommands{},
		&skills.AFK{},
		&skills.Tags{},
		// 第二批技能
		&skills.Translation{},
		&skills.Quotes{},
		&skills.Lottery{},
		&skills.RSSFeed{},
		&skills.Weather{},
		&skills.Currency{},
		&skills.AutoCleanup{},
		&skills.VoiceTranscribe{},
		&skills.MediaSaver{},
		&skills.Checkin{},
		&skills.Commerce{},
		&skills.TwoWayInbox{},
	}
	for _, s := range skillsToRegister {
		if err := registry.Register(s); err != nil {
			log.Printf("⚠️ 注册技能 %s 失败: %v", s.Manifest().ID, err)
		}
	}
	log.Printf("🧩 已注册 %d 个技能", len(registry.All()))

	// 5. 创建 telebot 实例（LongPoller 模式）
	tb, err := telebot.NewBot(telebot.Settings{
		Token: token,
		Poller: &telebot.LongPoller{
			Timeout: 10 * time.Second,
			AllowedUpdates: []string{
				"message", "edited_message", "channel_post", "edited_channel_post",
				"inline_query", "chosen_inline_result",
				"callback_query", "shipping_query", "pre_checkout_query",
				"poll", "poll_answer",
				"my_chat_member", "chat_member", "chat_join_request",
			},
		},
	})
	if err != nil {
		log.Fatalf("❌ 创建 telebot 失败: %v", err)
	}

	// 6. 创建 Instance 并注册 handler
	inst := &botengine.Instance{
		ID:       botID,
		TenantID: tenantID,
		Bot:      tb,
		Registry: registry,
	}
	inst.RegisterHandlers()

	// 6.5 启动独立定时任务调度器 (P1: 主动扫描到期任务，不依赖消息流量)
	stopScheduler := make(chan struct{})
	go skills.StartScheduler(botID, tb, database.Pool, database.Redis, stopScheduler, inst.ScheduledSkillConfig)

	// 7. 启动 IPC 服务（随机端口）
	ipcPort := startIPCServer(inst, botID)
	log.Printf("📡 IPC 服务监听端口 %d", ipcPort)

	// 8. 启动心跳
	go startHeartbeat(supervisorURL, botID, os.Getpid(), ipcPort)
	go startNodeHeartbeat(supervisorURL, os.Getenv("TBH_NODE_ID"), os.Getenv("TBH_NODE_TOKEN"))
	go monitorBotLease(botID)
	go handlers.MonitorConfiguration(inst)
	stopQueue := make(chan struct{})
	go startTaskQueue(botID, inst, stopQueue)

	// 9. 优雅关闭
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
		<-sigCh
		log.Printf("📥 收到停止信号，正在优雅关闭...")
		close(stopScheduler)
		close(stopQueue)
		tb.Stop()
		// 发送最终心跳
		sendHeartbeat(supervisorURL, botID, os.Getpid(), ipcPort, "stopped")
		time.Sleep(1 * time.Second)
		database.Close()
		os.Exit(0)
	}()

	// 10. 启动 telebot（Webhook 模式不启用 Long Polling，更新由 Supervisor 转发）
	webhookMode := os.Getenv("TBH_WEBHOOK_MODE") == "1"
	if webhookMode {
		log.Printf("🌐 Bot worker %s 以 Webhook 模式运行（更新由 Supervisor 转发至本进程）", botID)
		select {}
	}
	log.Printf("🤖 Bot worker %s 已启动 (Long Polling) username: @%s", botID, tb.Me.Username)
	tb.Start()
	log.Printf("🛑 Bot worker %s polling 已停止", botID)
}

func monitorBotLease(botID string) {
	ownerID := os.Getenv("TBH_BOT_LEASE_OWNER")
	token, err := strconv.ParseInt(os.Getenv("TBH_BOT_LEASE_TOKEN"), 10, 64)
	if ownerID == "" || err != nil || token <= 0 {
		return
	}
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	failures := 0
	for ; ; <-ticker.C {
		var valid bool
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		tag, dbErr := database.Pool.Exec(ctx, `UPDATE bot_runtime_leases SET worker_seen_at=now() WHERE bot_id=$1 AND owner_id=$2 AND fencing_token=$3 AND expires_at>now()`, botID, ownerID, token)
		cancel()
		err = dbErr
		valid = tag.RowsAffected() == 1
		if err != nil {
			failures++
			if failures < 3 {
				continue
			}
		} else if valid {
			failures = 0
			continue
		}
		log.Printf("bot runtime lease lost bot=%s token=%d; stopping fenced worker", botID, token)
		if process, findErr := os.FindProcess(os.Getpid()); findErr == nil {
			_ = process.Signal(syscall.SIGTERM)
		}
		return
	}
}

func startTaskQueue(botID string, inst *botengine.Instance, stop <-chan struct{}) {
	workerID := fmt.Sprintf("%s:%d", botID, os.Getpid())
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			task, err := taskqueue.Claim(context.Background(), database.Pool, botID, workerID)
			if err != nil {
				continue
			}
			leaseCtx, cancelLease := context.WithCancel(context.Background())
			leaseDone := make(chan struct{})
			go func() {
				defer close(leaseDone)
				leaseTicker := time.NewTicker(30 * time.Second)
				defer leaseTicker.Stop()
				for {
					select {
					case <-leaseCtx.Done():
						return
					case <-leaseTicker.C:
						if !taskqueue.Refresh(leaseCtx, database.Pool, task) {
							return
						}
					}
				}
			}()
			switch task.Kind {
			case "telegram_update":
				var update telebot.Update
				if err = json.Unmarshal(task.Payload, &update); err == nil {
					inst.Bot.ProcessUpdate(update)
				}
			case twoway.TaskKind:
				var payload twoway.CopyTask
				if err = json.Unmarshal(task.Payload, &payload); err == nil {
					err = twoway.Deliver(context.Background(), database.Pool, inst.Bot, payload)
				}
			default:
				err = fmt.Errorf("unsupported task kind %s", task.Kind)
			}
			cancelLease()
			<-leaseDone
			if err != nil {
				taskqueue.Fail(context.Background(), database.Pool, task, err)
				continue
			}
			taskqueue.Complete(context.Background(), database.Pool, task)
		}
	}
}

// startIPCServer 启动 IPC HTTP 服务，返回监听的端口号
func startIPCServer(inst *botengine.Instance, botID string) int {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("❌ IPC 监听失败: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()

	// 健康检查
	mux.HandleFunc("/ipc/health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	// 解析群组
	mux.HandleFunc("/ipc/chat-by-id", func(w http.ResponseWriter, r *http.Request) {
		var req botengine.IPCChatByIDRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		chat, err := inst.Bot.ChatByID(req.ChatID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		title := chat.Title
		if title == "" {
			title = "Telegram Chat"
		}
		json.NewEncoder(w).Encode(botengine.IPCChatByIDResponse{
			ID:    chat.ID,
			Title: title,
			Type:  string(chat.Type),
		})
	})

	// 同步命令到 Telegram
	mux.HandleFunc("/ipc/sync-commands", func(w http.ResponseWriter, r *http.Request) {
		var req botengine.IPCSyncCommandsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		chatIDStr := strconv.FormatInt(req.ChatID, 10)
		var syncErrors []string

		// 同步普通用户命令（空列表时改用 deleteMyCommands 清除该 scope 的残留命令）
		if len(req.UserCmds) > 0 {
			params := map[string]interface{}{
				"commands": req.UserCmds,
				"scope":    map[string]string{"type": "chat", "chat_id": chatIDStr},
			}
			if _, err := inst.Bot.Raw("setMyCommands", params); err != nil {
				log.Printf("⚠️ 同步普通用户命令失败: %v", err)
				syncErrors = append(syncErrors, "user commands: "+err.Error())
			}
		} else {
			if _, err := inst.Bot.Raw("deleteMyCommands", map[string]interface{}{
				"scope": map[string]string{"type": "chat", "chat_id": chatIDStr},
			}); err != nil {
				log.Printf("⚠️ 清除普通用户命令失败: %v", err)
				syncErrors = append(syncErrors, "delete user commands: "+err.Error())
			}
		}

		// 同步管理员命令（上游已合并普通命令，保证管理员可见全部有权命令）
		if len(req.AdminCmds) > 0 {
			params := map[string]interface{}{
				"commands": req.AdminCmds,
				"scope":    map[string]string{"type": "chat_administrators", "chat_id": chatIDStr},
			}
			if _, err := inst.Bot.Raw("setMyCommands", params); err != nil {
				log.Printf("⚠️ 同步管理员命令失败: %v", err)
				syncErrors = append(syncErrors, "admin commands: "+err.Error())
			}
		} else {
			if _, err := inst.Bot.Raw("deleteMyCommands", map[string]interface{}{
				"scope": map[string]string{"type": "chat_administrators", "chat_id": chatIDStr},
			}); err != nil {
				log.Printf("⚠️ 清除管理员命令失败: %v", err)
				syncErrors = append(syncErrors, "delete admin commands: "+err.Error())
			}
		}
		botengine.InvalidateStudioConfig(botID, req.ChatID)
		database.Pool.Exec(r.Context(), `UPDATE bot_runtime_leases SET check_requested=true WHERE bot_id=$1 AND owner_id=$2`, botID, os.Getenv("TBH_BOT_LEASE_OWNER"))
		if len(syncErrors) > 0 {
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(botengine.IPCSyncCommandsResponse{
				Success: false, Message: strings.Join(syncErrors, "; "), Version: req.Version, Checksum: req.Checksum,
			})
			return
		}

		json.NewEncoder(w).Encode(botengine.IPCSyncCommandsResponse{
			Success:   true,
			Message:   "同步成功",
			Version:   req.Version,
			Checksum:  req.Checksum,
			UserCmds:  len(req.UserCmds),
			AdminCmds: len(req.AdminCmds),
		})
	})

	// 接收 Supervisor 转发的 Telegram Webhook 更新
	mux.HandleFunc("/ipc/webhook", func(w http.ResponseWriter, r *http.Request) {
		var update telebot.Update
		if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		inst.Bot.ProcessUpdate(update)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	go http.Serve(listener, mux)
	return port
}

// startHeartbeat 定期向 supervisor 发送心跳
func startHeartbeat(supervisorURL, botID string, pid, workerPort int) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		sendHeartbeat(supervisorURL, botID, pid, workerPort, "running")
	}
}

func sendHeartbeat(supervisorURL, botID string, pid, workerPort int, status string) {
	req := botengine.HeartbeatRequest{
		BotID:      botID,
		PID:        pid,
		Status:     status,
		WorkerPort: workerPort,
	}
	body, _ := json.Marshal(req)
	resp, err := http.Post(supervisorURL+"/api/internal/heartbeat", "application/json", bytes.NewReader(body))
	if err != nil {
		log.Printf("⚠️ 心跳发送失败: %v", err)
		return
	}
	resp.Body.Close()
}

// startNodeHeartbeat keeps the execution node's control-plane lease fresh.
// Lease records belong to the process manager, so worker PIDs are only
// telemetry and never authoritative ownership.
func startNodeHeartbeat(supervisorURL, nodeID, nodeToken string) {
	if nodeID == "" {
		nodeID = "local"
	}
	if nodeToken == "" {
		// Local control-plane workers are leased by the supervisor itself.
		if nodeID != "local" {
			log.Printf("node heartbeat disabled: TBH_NODE_TOKEN is not configured")
		}
		return
	}
	interval, err := time.ParseDuration(os.Getenv("TBH_NODE_HEARTBEAT_INTERVAL"))
	if err != nil || interval < 10*time.Second {
		interval = 30 * time.Second
	}
	post := func() {
		payload := botengine.NodeHeartbeatSnapshot{NodeID: nodeID, Address: os.Getenv("TBH_NODE_ADDRESS"), Version: os.Getenv("TBH_RUNTIME_VERSION")}
		body, _ := json.Marshal(payload)
		req, err := http.NewRequest(http.MethodPost, strings.TrimRight(supervisorURL, "/")+"/api/internal/nodes/"+nodeID+"/heartbeat", bytes.NewReader(body))
		if err != nil {
			return
		}
		req.Header.Set("X-Node-Token", nodeToken)
		req.Header.Set("Content-Type", "application/json")
		resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err != nil {
			log.Printf("node heartbeat failed node=%s: %v", nodeID, err)
			return
		}
		resp.Body.Close()
	}
	post()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		post()
	}
}

// 避免未使用导入
var _ = fmt.Sprintf
var _ = context.Background
