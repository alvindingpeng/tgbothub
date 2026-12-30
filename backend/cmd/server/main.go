package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/config"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/events"
	"github.com/telegrambothub/backend/internal/handlers"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/observability"
	"github.com/telegrambothub/backend/internal/opsalerts"
	"github.com/telegrambothub/backend/internal/outbox"
	"github.com/telegrambothub/backend/internal/skills"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	}
	shutdownTracing, err := observability.SetupTracing(context.Background(), "telegrambothub-api")
	if err != nil {
		log.Fatalf("initialize tracing: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTracing(ctx); err != nil {
			log.Printf("shutdown tracing: %v", err)
		}
	}()
	// 加载配置
	cfg := config.Load()

	// 初始化加 ? & JWT
	middleware.InitEncryption(cfg.EncryptionKey)
	middleware.InitJWT(cfg.JWTSecret)

	// 连接数据 ?
	log.Println("📦 连接数据 ?...")
	if err := database.Connect(cfg.DatabaseURL()); err != nil {
		log.Fatalf(" ? 数据库连接失 ?: %v", err)
	}
	defer database.Close()
	log.Println(" ? 数据库已连接")

	// 连接 Redis
	log.Println("📦 连接 Redis...")
	if err := database.ConnectRedis(cfg.RedisAddr()); err != nil {
		if len(os.Args) > 1 && os.Args[1] == "--migrate-only" {
			log.Printf("⚠️ Redis 不可用，仅执行数据库迁移: %v", err)
		} else {
			log.Fatalf(" ? Redis 连接失败: %v", err)
		}
	}
	log.Println(" ? Redis 已连 ?")

	// 执行迁移
	log.Println("📋 执行数据库迁 ?...")
	if err := database.Migrate(cfg.DatabaseURL()); err != nil {
		log.Fatalf(" ? 迁移失败: %v", err)
	}
	// 初始化技能注册中 ?
	registry := skills.NewRegistry()
	for _, s := range skills.Builtins() {
		if err := registry.Register(s); err != nil {
			log.Fatalf("register skill %s: %v", s.Manifest().ID, err)
		}
	}
	log.Printf("🧩 已注 ? %d 个技 ?", len(registry.All()))

	if os.Getenv("TBH_SKIP_WORKERS") != "1" {
		count, err := registry.BackfillSecrets(context.Background(), database.Pool)
		if err != nil {
			log.Fatal("skill credential migration failed")
		}
		if count > 0 {
			log.Printf("encrypted %d legacy skill credentials; rotate at provider", count)
		}
	}
	if len(os.Args) > 1 && os.Args[1] == "--migrate-only" {
		log.Println("migrations applied")
		return
	}
	workersEnabled := os.Getenv("TBH_SKIP_WORKERS") != "1"
	if workersEnabled {
		stopWebhookDeliveries := events.StartDeliveryWorker(database.Pool)
		defer stopWebhookDeliveries()
		stopAlerts := opsalerts.Start(database.Pool)
		defer stopAlerts()
	}

	// 初始 ? Bot 引擎（Supervisor 模式 ?
	workerBin := os.Getenv("TBH_WORKER_BIN")
	if workerBin == "" {
		workerBin = "/opt/telegrambothub/bin/bot-worker"
	}
	supervisorURL := "http://127.0.0.1:" + cfg.Port
	engine := botengine.NewEngine(registry, workerBin, supervisorURL, workersEnabled)
	interactionHandler := handlers.NewInteractionHandler(engine, registry)
	if workersEnabled {
		stopOutbox := outbox.Start(database.Pool, interactionHandler.HandleOutbox, interactionHandler.Reconcile)
		defer stopOutbox()
	}
	middleware.RegisterWorkerMetrics(func() []middleware.WorkerMetric {
		statuses := engine.ListProcessStatus()
		metrics := make([]middleware.WorkerMetric, 0, len(statuses))
		for _, status := range statuses {
			metrics = append(metrics, middleware.WorkerMetric{Status: status.Status, RestartCount: status.RestartCount, UptimeSeconds: status.UptimeSeconds})
		}
		return metrics
	})

	// 启动所有已激活的 bot
	log.Println("🤖 启动 Bot 引擎...")
	if workersEnabled {
		if err := engine.StartAll(); err != nil {
			log.Printf("⚠️ 启动 bot 失败: %v", err)
		}
	}

	// 设置 Gin
	if os.Getenv("GIN_MODE") == "release" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	if err := r.SetTrustedProxies([]string{"127.0.0.1", "::1"}); err != nil {
		log.Fatalf("configure trusted proxies: %v", err)
	}
	r.Use(gin.Recovery())
	middleware.MetricsToken = os.Getenv("METRICS_TOKEN")
	r.Use(middleware.Observability())

	// CORS：优先读取环境变量 CORS_ORIGINS（逗号分隔），未配置时默认允许本地及部署服务器
	allowedOrigins := []string{"http://localhost:3000", "http://127.0.0.1:3000"}
	if env := os.Getenv("CORS_ORIGINS"); env != "" {
		for _, o := range strings.Split(env, ",") {
			o = strings.TrimSpace(o)
			if o != "" {
				allowedOrigins = append(allowedOrigins, o)
			}
		}
	} else {
		// 默认部署服务器（可通过 CORS_ORIGINS 覆盖）
		allowedOrigins = append(allowedOrigins, "http://194.59.204.87", "http://194.59.204.87:3000")
	}
	r.Use(cors.New(cors.Config{
		AllowOrigins:     allowedOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "X-Workspace-ID", "If-Match", "X-Locale"},
		AllowCredentials: true,
	}))

	// 健康检 ?
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "service": "telegrambothub-supervisor", "version": version})
	})
	r.GET("/metrics", middleware.MetricsHandler(database.Pool, database.Redis))

	// API 路由
	api := r.Group("/api")
	{
		// 内部端点（仅 localhost，无需认证） ? Worker 心跳
		api.POST("/internal/heartbeat", func(c *gin.Context) {
			// 限制 localhost
			ip := c.ClientIP()
			if ip != "127.0.0.1" && ip != "::1" {
				c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
				return
			}
			var req botengine.HeartbeatRequest
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid"})
				return
			}
			engine.HandleHeartbeat(req)
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		})
		nodeHandler := handlers.NewNodeHandler(engine)
		if workersEnabled {
			go nodeHandler.MonitorMigrations()
		}
		// These endpoints reject public proxy traffic inside the handlers; only
		// loopback and WireGuard peers with a node token are accepted.
		api.POST("/internal/nodes/register", nodeHandler.Register)
		api.POST("/internal/node-bootstrap", nodeHandler.Bootstrap)
		api.POST("/internal/nodes/:id/heartbeat", nodeHandler.Heartbeat)
		api.POST("/internal/node-migrations/:id/ack", nodeHandler.AcknowledgeMigration)

		// 认证（无需 token ?
		authHandler := handlers.NewAuthHandler()
		api.POST("/auth/register", authHandler.Register)
		api.POST("/auth/login", authHandler.Login)

		// Handlers（在 authed group 外定义，以便 webhook 也能访问 ?
		botHandler := handlers.NewBotHandler(engine)
		planHandler := handlers.NewPlanHandler()

		// 以下路由需要认 ?
		authed := api.Group("")
		authed.Use(middleware.AuthMiddleware(), handlers.AuditMiddleware())
		{
			authed.GET("/auth/me", authHandler.Me)
			authed.POST("/auth/logout", authHandler.Logout)
			authed.POST("/client-errors", handlers.ClientError)

			workspaceHandler := handlers.NewWorkspaceHandler()
			authed.GET("/workspaces", workspaceHandler.List)
			authed.POST("/workspaces", workspaceHandler.Create)
			authed.GET("/workspace/members", workspaceHandler.Members)
			authed.POST("/workspace/members", workspaceHandler.AddMember)
			authed.DELETE("/workspace/members/:userId", workspaceHandler.RemoveMember)

			// Dashboard
			dashHandler := handlers.NewDashboardHandler(engine)
			authed.GET("/ops/tasks", handlers.ListTasks)
			authed.GET("/ops/tasks/automation/:id", handlers.AutomationRun)
			authed.POST("/ops/tasks/:source/:id/retry", handlers.RetryTask)
			authed.GET("/ops/health", handlers.FleetHealth)
			authed.GET("/ops/online", handlers.OnlineCount)
			authed.POST("/bots/:id/health/check", handlers.RequestCheck)
			authed.POST("/bots/:id/chats/:chatId/health/auto", handlers.SetAutoRepair)
			authed.POST("/bots/:id/chats/:chatId/health/repair", handlers.RepairMenu)
			authed.GET("/dashboard/stats", dashHandler.Stats)
			authed.GET("/dashboard/activity", dashHandler.RecentActivity)
			authed.GET("/dashboard/trend", dashHandler.MessageTrend)
			authed.GET("/dashboard/bots", dashHandler.BotStatus)
			authed.GET("/rule-schemas", handlers.RuleSchemas)

			// Bots
			authed.GET("/bots", botHandler.List)
			authed.POST("/bots", botHandler.Create)
			authed.DELETE("/bots/:id", botHandler.Delete)
			authed.GET("/bots/:id/chats", botHandler.GetChats)
			authed.POST("/bots/:id/chats", botHandler.AddChat)
			authed.POST("/bots/:id/toggle", botHandler.ToggleStatus)
			authed.GET("/bots/:id/process", botHandler.GetProcessStatus)
			authed.POST("/bots/:id/restart", botHandler.RestartBot)

			// Skills
			skillHandler := handlers.NewSkillHandler(registry)
			authed.GET("/skills", skillHandler.ListDefinitions)
			authed.GET("/bots/:id/chats/:chatId/skills", skillHandler.GetInstances)
			authed.GET("/bots/:id/chats/:chatId/skills/:skillId/impact", skillHandler.Impact)
			authed.POST("/bots/:id/chats/:chatId/skills/:skillId/impact", skillHandler.Impact)
			authed.POST("/bots/:id/chats/:chatId/skills/:skillId/toggle", skillHandler.ToggleSkill)
			authed.PUT("/bots/:id/chats/:chatId/skills/:skillId/config", skillHandler.UpdateConfig)
			authed.GET("/bots/:id/chats/:chatId/skills/:skillId/versions", skillHandler.Versions)
			authed.POST("/bots/:id/chats/:chatId/skills/:skillId/templates", skillHandler.Versions)
			authed.DELETE("/bots/:id/chats/:chatId/skills/:skillId/templates/:template", skillHandler.Versions)
			authed.POST("/bots/:id/chats/:chatId/skills/:skillId/batch", skillHandler.Batch)
			authed.POST("/bots/:id/chats/:chatId/skills/:skillId/simulate", skillHandler.Simulate)
			authed.GET("/bots/:id/chats/:chatId/skill-compositions", skillHandler.ListCompositions)
			authed.POST("/bots/:id/chats/:chatId/skill-compositions/:compositionId/preview", skillHandler.PreviewComposition)
			authed.POST("/bots/:id/chats/:chatId/skill-compositions/:compositionId/apply", skillHandler.ApplyComposition)
			authed.GET("/bots/:id/chats/:chatId/skill-compositions/runs", skillHandler.CompositionRuns)
			authed.POST("/bots/:id/chats/:chatId/skill-compositions/runs/:runId/revert", skillHandler.RevertComposition)

			// Commands (命令管理 + 按钮面板)
			cmdHandler := handlers.NewCommandHandler(registry, engine)
			authed.GET("/bots/:id/chats/:chatId/commands", cmdHandler.GetCommands)
			authed.PUT("/bots/:id/chats/:chatId/commands", cmdHandler.UpdateCommands)
			authed.POST("/bots/:id/chats/:chatId/commands/sync", cmdHandler.SyncCommands)
			authed.GET("/bots/:id/chats/:chatId/button-panel", cmdHandler.GetButtonPanel)
			authed.PUT("/bots/:id/chats/:chatId/button-panel", cmdHandler.UpdateButtonPanel)
			authed.GET("/bots/:id/chats/:chatId/interaction", interactionHandler.Get)
			authed.PUT("/bots/:id/chats/:chatId/interaction", interactionHandler.Save)
			authed.POST("/bots/:id/chats/:chatId/interaction/validate", interactionHandler.Validate)
			authed.POST("/bots/:id/chats/:chatId/interaction/publish", interactionHandler.Publish)
			authed.GET("/bots/:id/chats/:chatId/interaction/versions", interactionHandler.Versions)
			authed.POST("/bots/:id/chats/:chatId/interaction/rollback", interactionHandler.Rollback)

			// Command Instances (命令多实例配置, Request 4 方案A)
			instHandler := handlers.NewInstanceHandler(registry)
			authed.GET("/bots/:id/chats/:chatId/command-instances", instHandler.GetInstances)
			authed.GET("/bots/:id/chats/:chatId/deliveries", instHandler.Deliveries)
			authed.POST("/bots/:id/chats/:chatId/deliveries/:deliveryId/retry", instHandler.RetryDelivery)
			authed.POST("/bots/:id/chats/:chatId/command-instances", instHandler.CreateInstance)
			authed.PUT("/bots/:id/chats/:chatId/command-instances/:instanceId", instHandler.UpdateInstance)
			authed.DELETE("/bots/:id/chats/:chatId/command-instances/:instanceId", instHandler.DeleteInstance)

			// Rules (规则引擎)
			ruleHandler := handlers.NewRuleHandler()
			automationHandler := handlers.NewAutomationHandler()
			collaborationHandler := handlers.NewCollaborationHandler()
			marketplaceHandler := handlers.NewMarketplaceHandler()
			commerceHandler := handlers.NewCommerceHandler()
			twoWayHandler := &handlers.TwoWayHandler{}
			authed.GET("/rules", ruleHandler.ListRules)
			authed.POST("/rules", ruleHandler.CreateRule)
			authed.PUT("/rules/:id", ruleHandler.UpdateRule)
			authed.DELETE("/rules/:id", ruleHandler.DeleteRule)
			authed.POST("/rules/:id/toggle", ruleHandler.ToggleRule)
			authed.GET("/rules/:id/logs", ruleHandler.GetRuleLogs)
			authed.POST("/automations/:id/drafts", automationHandler.CreateDraft)
			authed.GET("/automations/:id/versions", automationHandler.ListVersions)
			authed.POST("/automations/:id/versions/:version/publish", automationHandler.Publish)
			authed.POST("/automations/:id/versions/:version/rollback", automationHandler.Rollback)
			authed.GET("/workspace/variables", automationHandler.ListVariables)
			authed.PUT("/workspace/variables/:key", automationHandler.PutVariable)
			authed.PUT("/workspace/credentials/:name", automationHandler.PutCredential)
			authed.GET("/workspace/credentials", automationHandler.ListCredentials)
			authed.GET("/credentials", automationHandler.ListCredentials)
			authed.POST("/credentials", automationHandler.CreateCredential)
			authed.DELETE("/credentials/:id", automationHandler.DeleteCredential)
			authed.GET("/automation-templates", automationHandler.ListTemplates)
			authed.POST("/automation-templates", automationHandler.CreateTemplate)
			authed.POST("/automation-templates/:id/instantiate", automationHandler.InstantiateTemplate)
			authed.POST("/automations/analyze", automationHandler.Analyze)
			authed.POST("/automations/simulate", automationHandler.Simulate)
			authed.GET("/automation-subflows", automationHandler.ListSubflows)
			authed.POST("/automation-subflows", automationHandler.CreateSubflow)
			authed.GET("/automation-event-samples", automationHandler.ListEventSamples)
			authed.POST("/automation-event-samples", automationHandler.CreateEventSample)
			authed.POST("/automation-debug-sessions", automationHandler.CreateDebugSession)
			authed.POST("/automation-debug-sessions/:id/step", automationHandler.StepDebugSession)
			authed.POST("/automation-debug-sessions/:id/continue", automationHandler.ContinueDebugSession)
			authed.POST("/automations/regression", automationHandler.Regression)
			authed.POST("/automations/assist", automationHandler.StudioAssist)
			authed.GET("/ops/alerts", automationHandler.ListAlerts)
			authed.GET("/workspace/usage-summary", automationHandler.UsageSummary)
			authed.POST("/workspace/invites", collaborationHandler.CreateInvite)
			authed.GET("/workspace/invites", collaborationHandler.ListInvites)
			authed.DELETE("/workspace/invites/:id", collaborationHandler.RevokeInvite)
			authed.POST("/workspace/invites/accept", collaborationHandler.AcceptInvite)
			authed.GET("/automations/:id/comments", collaborationHandler.ListComments)
			authed.POST("/automations/:id/comments", collaborationHandler.CreateComment)
			authed.POST("/automations/:id/approvals", collaborationHandler.RequestApproval)
			authed.PUT("/automation-approvals/:approvalId", collaborationHandler.ReviewApproval)
			authed.GET("/automation-approvals", collaborationHandler.ListApprovals)
			authed.POST("/automations/:id/lock", collaborationHandler.AcquireDraftLock)
			authed.DELETE("/automations/:id/lock", collaborationHandler.ReleaseDraftLock)
			authed.GET("/automations/:id/editors", collaborationHandler.OnlineEditors)
			authed.GET("/notifications", collaborationHandler.Notifications)
			authed.PUT("/notifications/:id/read", collaborationHandler.ReadNotification)
			authed.GET("/workspace/activity", collaborationHandler.Activity)
			authed.PUT("/ops/alerts/:id", collaborationHandler.UpdateAlert)
			authed.PUT("/ops/alerts/:id/mute", collaborationHandler.MuteAlert)
			authed.POST("/ops/alert-channels", collaborationHandler.CreateAlertChannel)
			authed.POST("/ops/alerts", collaborationHandler.CreateAlert)
			authed.POST("/marketplace/packages", marketplaceHandler.Submit)
			authed.GET("/marketplace/packages", marketplaceHandler.Catalog)
			authed.POST("/marketplace/packages/:id/install", marketplaceHandler.Install)
			authed.GET("/marketplace/packages/:id/upgrade-preview", marketplaceHandler.UpgradePreview)
			authed.PUT("/marketplace/packages/:id/rating", marketplaceHandler.Rate)
			authed.POST("/marketplace/packages/:id/sales", marketplaceHandler.RecordSale)
			authed.GET("/marketplace/earnings", marketplaceHandler.Earnings)
			authed.GET("/bots/:id/chats/:chatId/commerce/store", commerceHandler.Store)
			authed.PUT("/bots/:id/chats/:chatId/commerce/store", commerceHandler.UpdateStore)
			authed.GET("/bots/:id/chats/:chatId/commerce/categories", commerceHandler.Categories)
			authed.POST("/bots/:id/chats/:chatId/commerce/categories", commerceHandler.CreateCategory)
			authed.GET("/bots/:id/chats/:chatId/commerce/products", commerceHandler.Products)
			authed.POST("/bots/:id/chats/:chatId/commerce/products", commerceHandler.CreateProduct)
			authed.PUT("/bots/:id/chats/:chatId/commerce/products/:productId/status", commerceHandler.UpdateProductStatus)
			authed.POST("/bots/:id/chats/:chatId/commerce/products/:productId/inventory", commerceHandler.AddInventory)
			authed.GET("/bots/:id/chats/:chatId/commerce/orders", commerceHandler.Orders)
			authed.POST("/bots/:id/chats/:chatId/commerce/orders/:orderId/reopen-delivery", commerceHandler.ReopenDelivery)
			authed.GET("/bots/:id/two-way-inbox", twoWayHandler.Get)
			authed.PUT("/bots/:id/two-way-inbox", twoWayHandler.Update)
			authed.GET("/bots/:id/two-way-inbox/conversations", twoWayHandler.Conversations)
			authed.POST("/bots/:id/two-way-inbox/blocked", twoWayHandler.Block)
			authed.DELETE("/bots/:id/two-way-inbox/blocked/:userId", twoWayHandler.Unblock)
			authed.PUT("/marketplace/packages/:id/review", marketplaceHandler.Review)
			authed.POST("/marketplace/packages/:id/revoke", marketplaceHandler.Revoke)
			authed.GET("/marketplace/packages/review", marketplaceHandler.ListReview)

			// API Keys
			apiKeyHandler := handlers.NewAPIKeyHandler()
			authed.GET("/api-keys", apiKeyHandler.ListKeys)
			authed.GET("/api-keys/permissions", apiKeyHandler.ListPermissions)
			authed.POST("/api-keys", apiKeyHandler.CreateKey)
			authed.DELETE("/api-keys/:id", apiKeyHandler.DeleteKey)
			authed.POST("/api-keys/:id/toggle", apiKeyHandler.ToggleKey)

			// Event Subscriptions（R7 事件订阅管理）
			subHandler := handlers.NewSubscriptionHandler()
			authed.GET("/subscriptions", subHandler.ListSubscriptions)
			authed.POST("/subscriptions", subHandler.CreateSubscription)
			authed.PUT("/subscriptions/:id", subHandler.UpdateSubscription)
			authed.DELETE("/subscriptions/:id", subHandler.DeleteSubscription)
			authed.POST("/subscriptions/:id/test", subHandler.TestSubscription)

			// Profile（用户中心）
			profileHandler := handlers.NewProfileHandler()
			authed.PUT("/profile/password", profileHandler.ChangePassword)
			authed.PUT("/profile", profileHandler.UpdateProfile)
			authed.GET("/profile/usage", profileHandler.GetUsage)
			authed.GET("/profile/orders", planHandler.GetOrders)
			authed.POST("/orders", planHandler.CreateOrder)
			authed.GET("/billing", planHandler.BillingOverview)
			authed.POST("/billing/subscription/cancel", planHandler.CancelSubscription)
		}

		// Plans（无需认证 ?
		api.GET("/plans", planHandler.GetPlans)
		api.GET("/payment/configs", planHandler.GetPaymentConfigs)
		api.POST("/payment/callback/:channel", planHandler.PaymentCallback)
		api.POST("/commerce/payment/callback/stripe", handlers.NewCommerceHandler().StripeCallback)

		// Public API（API Key 鉴权，R7 开放 API）
		publicHandler := handlers.NewPublicAPIHandler(registry)
		openRuleHandler := handlers.NewRuleHandler()
		openSubHandler := handlers.NewSubscriptionHandler()
		public := api.Group("/public")
		{
			public.GET("/bots", handlers.APIKeyAuthMiddleware("read:bots"), publicHandler.ListBots)
			public.GET("/bots/:id/chats", handlers.APIKeyAuthMiddleware("read:bots"), publicHandler.ListBotChats)
			public.GET("/skills", handlers.APIKeyAuthMiddleware("read:skills"), publicHandler.ListSkills)
			// R7 新增端点
			public.GET("/groups", handlers.APIKeyAuthMiddleware("read:groups"), publicHandler.ListGroups)
			public.GET("/rules", handlers.APIKeyAuthMiddleware("read:rules"), openRuleHandler.ListRules)
			public.POST("/rules", handlers.APIKeyAuthMiddleware("write:rules"), openRuleHandler.CreateRule)
			public.POST("/rules/:id/toggle", handlers.APIKeyAuthMiddleware("write:rules"), openRuleHandler.ToggleRule)
			public.DELETE("/rules/:id", handlers.APIKeyAuthMiddleware("write:rules"), openRuleHandler.DeleteRule)
			public.POST("/messages", handlers.APIKeyAuthMiddleware("write:messages"), publicHandler.SendMessage)
			public.GET("/subscriptions", handlers.APIKeyAuthMiddleware("read:subscriptions"), openSubHandler.ListSubscriptions)
			public.POST("/subscriptions", handlers.APIKeyAuthMiddleware("write:subscriptions"), openSubHandler.CreateSubscription)
			public.PUT("/subscriptions/:id", handlers.APIKeyAuthMiddleware("write:subscriptions"), openSubHandler.UpdateSubscription)
			public.DELETE("/subscriptions/:id", handlers.APIKeyAuthMiddleware("write:subscriptions"), openSubHandler.DeleteSubscription)
		}

		// Admin（管理后 ?  ? 需 ? AuthMiddleware + AdminMiddleware ?
		admin := api.Group("/admin")
		admin.Use(middleware.AuthMiddleware(), middleware.AdminMiddleware(), handlers.AuditMiddleware())
		{
			adminHandler := handlers.NewAdminHandler(engine, registry)
			admin.GET("/nodes", nodeHandler.List)
			admin.POST("/nodes", nodeHandler.Create)
			admin.GET("/nodes/:id", nodeHandler.Get)
			admin.PUT("/nodes/:id", nodeHandler.Update)
			admin.DELETE("/nodes/:id", nodeHandler.Delete)
			admin.GET("/nodes/:id/bots", nodeHandler.Bots)
			admin.POST("/nodes/:id/token/rotate", nodeHandler.RotateToken)
			admin.GET("/tasks/dead", nodeHandler.DeadTasks)
			admin.POST("/tasks/:id/replay", nodeHandler.ReplayTask)
			admin.POST("/bots/:botId/migrate", nodeHandler.MigrateBot)
			admin.GET("/migrations/:id", nodeHandler.Migration)
			admin.POST("/nodes/:id/set-default", nodeHandler.SetDefault)
			admin.POST("/node-order", nodeHandler.Reorder)
			admin.GET("/wireguard", nodeHandler.WireGuard)
			admin.GET("/nodes/:id/wireguard", nodeHandler.NodeWireGuard)
			admin.POST("/nodes/:id/wireguard", nodeHandler.AddWireGuardPeer)
			admin.DELETE("/nodes/:id/wireguard", nodeHandler.RemoveWireGuardPeer)
			admin.GET("/monitor/alerts", nodeHandler.MonitorAlerts)
			admin.POST("/monitor/test", nodeHandler.TestMonitorAlert)
			admin.GET("/users", adminHandler.GetUsers)
			admin.DELETE("/users/:id", adminHandler.DeleteUser)
			admin.PUT("/users/:id/role", adminHandler.UpdateUserRole)
			admin.PUT("/users/:id/plan", adminHandler.UpdateUserPlan)
			admin.GET("/bots", adminHandler.GetAllBots)
			admin.GET("/stats", adminHandler.GetStats)
			admin.GET("/health", adminHandler.GetHealth)
			admin.GET("/audit-logs", adminHandler.GetAuditLogs)
			admin.GET("/settings", adminHandler.GetSettings)
			admin.PUT("/settings", adminHandler.UpdateSettings)
			admin.GET("/skills", adminHandler.GetSkills)
			admin.PUT("/skills/:id", adminHandler.UpdateSkill)
			admin.PUT("/skills/:id/i18n", adminHandler.UpdateSkillI18n)
			admin.PUT("/skills/:id/commands/:cmd", adminHandler.UpdateSkillCommand)
			admin.PUT("/plan-features", planHandler.UpdatePlanFeatures)
			admin.PUT("/plan-prices", planHandler.UpdatePlanPrices)
			admin.GET("/payment/configs", planHandler.GetPaymentConfigs)
			admin.PUT("/payment/configs", planHandler.UpdatePaymentConfig)
			admin.GET("/orders", planHandler.GetOrders)
		}

		// Webhook（Telegram 回调，无需认证 ?
		api.POST("/webhook/:botId", botHandler.Webhook)
	}

	// 启动 HTTP 服务（支持优雅关闭）
	port := cfg.Port
	bindAddress := strings.TrimSpace(os.Getenv("TBH_BIND_ADDRESS"))
	if bindAddress == "" {
		bindAddress = "127.0.0.1"
	}
	srv := &http.Server{Addr: bindAddress + ":" + port, Handler: r}
	log.Printf("🚀 服务启动中 :%s", port)
	log.Printf("📊 API 地址: http://localhost:%s/api", port)
	log.Printf("💡 健康检查: http://localhost:%s/health", port)

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("❌ HTTP 服务异常退出: %v", err)
		}
	}()

	// 优雅关闭：捕获 SIGINT/SIGTERM，先停 worker 子进程再关 HTTP 服务
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("🛑 收到关闭信号，开始优雅关闭...")

	// 先停掉所有 bot worker 子进程（SIGTERM + 等待退出），避免被直接 SIGKILL 导致消息丢失
	engine.StopAll()

	// 关闭 HTTP 服务（最多等待 15s 让在途请求完成）
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("⚠️ HTTP 服务关闭出错: %v", err)
	}
	log.Println("✅ 服务已停止")
}
