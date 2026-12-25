package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/opsalerts"
	"github.com/telegrambothub/backend/internal/outbox"
	"github.com/telegrambothub/backend/internal/skills"
	"golang.org/x/crypto/bcrypt"
	telebot "gopkg.in/telebot.v3"
)

type menuRecorder struct {
	last botengine.IPCSyncCommandsRequest
}

func (m *menuRecorder) IPCSyncCommands(_ string, req botengine.IPCSyncCommandsRequest) (*botengine.IPCSyncCommandsResponse, error) {
	m.last = req
	return &botengine.IPCSyncCommandsResponse{Success: true, Version: req.Version, Checksum: req.Checksum}, nil
}

func TestManualDeliveryEndToEnd(t *testing.T) {
	dsn, addr := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || addr == "" {
		t.Skip("requires isolated PostgreSQL and Redis")
	}
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	check(err)
	schema := "delivery_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	defer db.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := db.Exec(ctx, sql, args...)
		check(err)
	}
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	files, err := filepath.Glob("../../migrations/[0-9]*.sql")
	check(err)
	for _, file := range files {
		data, err := os.ReadFile(file)
		check(err)
		exec(string(data))
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()
	check(rdb.Ping(ctx).Err())
	oldDB, oldRedis := database.Pool, database.Redis
	database.Pool, database.Redis = db, rdb
	defer func() { database.Pool, database.Redis = oldDB, oldRedis }()
	middleware.InitJWT(uuid.NewString())
	user, bot := uuid.NewString(), uuid.NewString()
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	check(err)
	exec("INSERT INTO users(id,email,name,password_hash,plan) VALUES($1,'retry@example.invalid','fixture',$2,'free')", user, string(hash))
	exec("INSERT INTO tenants(id,name,plan) VALUES($1,'fixture','pro')", user)
	exec("INSERT INTO workspace_members(tenant_id,user_id,role) VALUES($1,$1,'owner')", user)
	exec("INSERT INTO bots(id,tenant_id,user_id,token_enc) VALUES($1,$2,$2,'fixture')", bot, user)
	exec("INSERT INTO chats(bot_id,id) VALUES($1,-123),($1,-124)", bot)
	exec("INSERT INTO skill_instances(bot_id,chat_id,skill_id,enabled) VALUES($1,-123,'scheduled-messages',true)", bot)
	exec(`INSERT INTO command_instances(id,bot_id,chat_id,skill_id,command,config,next_run)
		VALUES('once',$1,-123,'scheduled-messages','sched_send','{"text":"retry fixture","time_type":"once"}',100)`, bot)

	var calls atomic.Int32
	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/botfixture/sendMessage" {
			t.Errorf("unexpected Telegram method: %s", req.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) <= 5 {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"ok":false,"error_code":400,"description":"Bad Request: fixture"}`)
			return
		}
		fmt.Fprint(w, `{"ok":true,"result":{"message_id":42,"chat":{"id":-123,"type":"group"}}}`)
	}))
	defer tg.Close()
	tb, err := telebot.NewBot(telebot.Settings{Offline: true, URL: tg.URL, Token: "fixture"})
	check(err)
	registry := skills.NewRegistry()
	schedule := &skills.ScheduledMessages{}
	check(registry.Register(schedule))
	inst := &botengine.Instance{ID: bot, Bot: tb, Registry: registry}
	tick := func() {
		schedule.TickSendDue(bot, db, rdb, tb, func(string, string, string) {}, inst.ScheduledSkillConfig)
	}
	for n := 1; n <= 5; n++ {
		tick()
		tick()
		if int(calls.Load()) != n {
			t.Fatalf("attempt %d: got %d sends", n, calls.Load())
		}
		exec("UPDATE skill_deliveries SET next_attempt=now()")
	}
	router := gin.New()
	router.POST("/api/auth/login", NewAuthHandler().Login)
	h := NewInstanceHandler(registry)
	path := "/api/bots/:id/chats/:chatId/deliveries"
	router.GET(path, middleware.AuthMiddleware(), h.Deliveries)
	router.POST(path+"/:deliveryId/retry", middleware.AuthMiddleware(), h.RetryDelivery)
	var cookie *http.Cookie
	request := func(method, path, body string, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d", method, path, w.Code, want)
		}
		if cookies := w.Result().Cookies(); len(cookies) > 0 {
			cookie = cookies[0]
		}
		return w.Body.Bytes()
	}
	base := "/api/bots/" + bot + "/chats/-123/deliveries"
	request("GET", base, "", 401)
	request("POST", "/api/auth/login", `{"email":"retry@example.invalid","password":"test-password"}`, 200)
	var records []struct {
		ID, State string
		Attempts  int
	}
	check(json.Unmarshal(request("GET", base, "", 200), &records))
	if len(records) != 1 || records[0].State != "failed" || records[0].Attempts != 5 {
		t.Fatalf("failed records: %+v", records)
	}
	retry := base + "/" + records[0].ID + "/retry"
	request("POST", strings.Replace(retry, "-123", "-124", 1), "", 409)
	exec("UPDATE workspace_members SET role='viewer'")
	request("POST", retry, "", 403)
	exec("UPDATE workspace_members SET role='operator'")
	request("POST", retry, "", 200)
	request("POST", retry, "", 409)
	tick()
	tick()
	request("POST", retry, "", 409)
	if calls.Load() != 6 || string(request("GET", base, "", 200)) != "[]" {
		t.Fatal("manual delivery was duplicated or not cleared")
	}
	var complete bool
	check(db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM skill_deliveries WHERE state='sent')
		AND NOT EXISTS(SELECT FROM command_instances)
		AND (SELECT count(*) FROM audit_logs WHERE action='skill.delivery.retry')=1`).Scan(&complete))
	if !complete {
		t.Fatal("missing receipt, cleanup or audit log")
	}
	t.Run("skill lifecycle preserves published menus", func(t *testing.T) {
		check(registry.Register(&skills.Checkin{}))
		skillHandler := NewSkillHandler(registry)
		scope := "/api/bots/:id/chats/:chatId/skills/:skillId"
		router.GET(scope+"/impact", middleware.AuthMiddleware(), skillHandler.Impact)
		router.POST(scope+"/toggle", middleware.AuthMiddleware(), skillHandler.ToggleSkill)
		prefix := "/api/bots/" + bot + "/chats/-123/skills/checkin"
		exec(`INSERT INTO interaction_versions(tenant_id,bot_id,chat_id,config,checksum,version,status)
			VALUES($1,$2,-123,'{"commands":[{"name":"checkin","enabled":true,"menu_only":true,"scope":{"visible":true,"in_menu":true}},{"name":"checkin_reset","enabled":true,"menu_only":true,"scope":{"visible":true,"in_menu":true}}],"menus":[{"title":"Main","buttons":[{"text":"Sign","behavior":{"type":"command","command":{"command_name":"checkin"}}}]}]}','test',3,'published')`, user, bot)
		if !strings.Contains(string(request("GET", prefix+"/impact", "", 200)), "Main / Sign") {
			t.Fatal("missing impact")
		}
		recorder := &menuRecorder{}
		ih := InteractionHandler{engine: recorder, registry: registry}
		commands := CommandHandler{engine: recorder, registry: registry}
		router.POST("/api/bots/:id/chats/:chatId/commands/sync", middleware.AuthMiddleware(), commands.SyncCommands)
		syncToggle := func(t *testing.T, chat string, enabled bool, index int) botengine.IPCSyncCommandsRequest {
			t.Helper()
			path := "/api/bots/" + bot + "/chats/" + chat
			request("POST", path+"/skills/checkin/toggle", fmt.Sprintf(`{"enabled":%t,"config":{"marker":%d}}`, enabled, index), 200)
			var event outbox.Event
			check(db.QueryRow(ctx, `SELECT kind,payload FROM outbox_events WHERE kind='skill.commands.sync' AND payload->>'chat_id'=$1 ORDER BY created_at DESC LIMIT 1`, chat).Scan(&event.Kind, &event.Payload))
			recorder.last = botengine.IPCSyncCommandsRequest{}
			check(ih.HandleOutbox(ctx, event))
			automatic := recorder.last
			recorder.last = botengine.IPCSyncCommandsRequest{}
			request("POST", path+"/commands/sync", "", 200)
			if !reflect.DeepEqual(automatic, recorder.last) {
				t.Fatalf("outbox=%+v manual=%+v", automatic, recorder.last)
			}
			return automatic
		}
		t.Run("new chat without command settings", func(t *testing.T) {
			for index, enabled := range []bool{true, false} {
				got := syncToggle(t, "-124", enabled, index)
				var users, admins []string
				if enabled {
					users = []string{"checkin", "checkin_me", "checkin_rank"}
					admins = append(users, "checkin_reset")
				}
				if got.ChatID != -124 || got.Version != 0 || !slices.Equal(menuNames(got.UserCmds), users) || !slices.Equal(menuNames(got.AdminCmds), admins) {
					t.Fatalf("missing new chat sync enabled=%t: %+v", enabled, got)
				}
			}
		})
		for index, enabled := range []bool{true, false, true} {
			got := syncToggle(t, "-123", enabled, index)
			users := []string{"sched_list", "sched_status"}
			admins := []string{"sched_add", "sched_remove", "sched_send"}
			if enabled {
				users = append([]string{"checkin", "checkin_me", "checkin_rank"}, users...)
				admins = append([]string{"checkin_reset"}, admins...)
			}
			if got.ChatID != -123 || got.Version != 3 || got.Checksum != "test" || !slices.Equal(menuNames(got.UserCmds), users) || !slices.Equal(menuNames(got.AdminCmds), append(users, admins...)) {
				t.Fatalf("wrong scopes: %+v", got)
			}
		}
		var marker string
		check(db.QueryRow(ctx, `SELECT config->>'marker' FROM skill_instances WHERE skill_id='checkin' AND chat_id=-123`).Scan(&marker))
		if marker != "0" {
			t.Fatal("skill config was reset")
		}
	})
	t.Run("health detects drift and fences manual repair", func(t *testing.T) {
		router.GET("/api/ops/health", middleware.AuthMiddleware(), FleetHealth)
		router.GET("/api/ops/online", middleware.AuthMiddleware(), OnlineCount)
		router.POST("/api/bots/:id/chats/:chatId/health/repair", middleware.AuthMiddleware(), RepairMenu)
		exec(`UPDATE bots SET status='active',node_id='local' WHERE id=$1`, bot)
		exec(`INSERT INTO bot_runtime_leases(bot_id,node_id,owner_id,expires_at,worker_seen_at) VALUES($1,'local','w',now()+interval '1 minute',now())`, bot)
		mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/botfixture/getWebhookInfo":
				fmt.Fprint(w, `{"ok":true,"result":{"url":"","pending_update_count":3}}`)
			case "/botfixture/getMyCommands":
				fmt.Fprint(w, `{"ok":true,"result":[]}`)
			default:
				t.Error("unexpected write")
			}
		}))
		defer mock.Close()
		worker, err := telebot.NewBot(telebot.Settings{Offline: true, URL: mock.URL, Token: "fixture"})
		check(err)
		probeConfiguration(&botengine.Instance{ID: bot, Bot: worker, Registry: registry}, "w")
		health := string(request("GET", "/api/ops/health", "", 200))
		if !strings.Contains(health, "drift") || !strings.Contains(health, `"pending_updates":3`) {
			t.Fatal(health)
		}
		if !strings.Contains(string(request("GET", "/api/ops/online", "", 200)), `"online":1`) {
			t.Fatal("missing live worker")
		}
		path := "/api/bots/" + bot + "/chats/-123/health/repair"
		exec("UPDATE workspace_members SET can_publish=false")
		request("POST", path, "", 403)
		exec("UPDATE workspace_members SET can_publish=true")
		request("POST", path, "", 200)
		request("POST", path, "", 409)
		router.POST("/api/bots/:id/chats/:chatId/health/auto", middleware.AuthMiddleware(), SetAutoRepair)
		request("POST", strings.TrimSuffix(path, "repair")+"auto", `{"enabled":true}`, 200)
		exec(`UPDATE interaction_versions SET deployment_status='applied';UPDATE outbox_events SET status='succeeded'`)
		for i := 0; i < 3; i++ {
			probeConfiguration(&botengine.Instance{ID: bot, Bot: worker, Registry: registry}, "w")
		}
		var count int
		check(db.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE status='pending' AND idempotency_key LIKE 'health:%'`).Scan(&count))
		if count != 1 {
			t.Fatal("auto repair count", count)
		}
		exec("UPDATE bot_runtime_leases SET worker_seen_at=now()-interval '1 minute'")
		if !strings.Contains(string(request("GET", "/api/ops/online", "", 200)), `"online":0`) {
			t.Fatal("stale worker counted")
		}
	})
	t.Run("task center recovers interrupted deliveries without exposing payloads", func(t *testing.T) {
		router.GET("/api/ops/tasks", middleware.AuthMiddleware(), ListTasks)
		router.POST("/api/ops/tasks/:source/:id/retry", middleware.AuthMiddleware(), RetryTask)
		middleware.InitEncryption(uuid.NewString())
		var hits atomic.Int32
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hits.Add(1) == 1 {
				w.WriteHeader(503)
			}
		}))
		defer target.Close()
		enc, err := middleware.EncryptToken(fmt.Sprintf(`{"url":"%s/private"}`, target.URL))
		check(err)
		exec("INSERT INTO alert_channels(tenant_id,name,kind,config_enc) VALUES($1,'test','webhook',$2)", user, enc)
		id, err := opsalerts.Raise(ctx, db, user, "warning", "test", "secret title", []byte("{}"), "fixture")
		check(err)
		var d string
		check(db.QueryRow(ctx, "UPDATE alert_deliveries SET status='running',attempts=1,available_at=now()-interval '1 minute',max_attempts=2 WHERE alert_id=$1 RETURNING id", id).Scan(&d))
		check(opsalerts.DeliverOne(ctx, db))
		exec("INSERT INTO tenants(id,name,plan) VALUES($1,'elsewhere','pro')", id)
		exec("INSERT INTO alert_deliveries(id,tenant_id,status) VALUES($1,$1,'dead')", id)
		body := string(request("GET", "/api/ops/tasks?source=alert&state=failed", "", 200))
		if !strings.Contains(body, d) || strings.Contains(body, id) || strings.Contains(body, "secret") || strings.Contains(body, "private") {
			t.Fatal(body)
		}
		exec("UPDATE workspace_members SET role='owner'")
		retry := "/api/ops/tasks/alert/"
		request("POST", retry+id+"/retry", "", 409)
		exec("UPDATE workspace_members SET role='viewer'")
		request("POST", retry+d+"/retry", "", 403)
		exec("UPDATE workspace_members SET role='owner'")
		request("POST", retry+d+"/retry", "", 202)
		request("POST", retry+d+"/retry", "", 409)
		errors := make(chan error, 2)
		for i := 0; i < 2; i++ {
			go func() { errors <- opsalerts.DeliverOne(ctx, db) }()
		}
		check(<-errors)
		check(<-errors)
		var state string
		check(db.QueryRow(ctx, "SELECT status FROM alert_deliveries WHERE id=$1", d).Scan(&state))
		if state != "delivered" || hits.Load() != 2 {
			t.Fatal(state, hits.Load())
		}
		_, err = opsalerts.Raise(ctx, db, user, "warning", "test", "secret title", []byte("{}"), "fixture")
		check(err)
		exec("UPDATE ops_alerts SET status='resolved'")
		check(opsalerts.DeliverOne(ctx, db))
		if hits.Load() != 2 {
			t.Fatal("sent resolved alert")
		}
		request("GET", "/api/ops/tasks", "", 200)
	})
	t.Run("scheduler reserves capacity and fails back on timeout", func(t *testing.T) {
		exec(`INSERT INTO nodes(id,name,status,capacity,lease_expires_at,region,labels) VALUES('remote','remote','online',1,now()+interval '1 minute','hk','{"tier":"pro"}')`)
		exec(`UPDATE nodes SET status='draining' WHERE id='local'`)
		h := NewNodeHandler(nil)
		router.POST("/migrate/:botId", h.MigrateBot)
		tx, err := db.Begin(ctx)
		check(err)
		_, _, err = selectNode(ctx, tx, "", "", "", nil)
		check(tx.Rollback(ctx))
		if err == nil {
			t.Fatal("accepted unready node for new bot")
		}
		request("POST", "/migrate/"+bot, `{"node_id":"remote"}`, 409)
		exec(`UPDATE nodes SET token_hash=$1 WHERE id='remote'`, nodeTokenHash("test"))
		router.POST("/agent/:id", func(c *gin.Context) { c.Request.Header.Set("X-Node-Token", c.Query("fixture")); h.Heartbeat(c) })
		request("POST", "/agent/remote?fixture=bad", `{"agent_ready":true}`, 401)
		request("POST", "/agent/remote?fixture=test", `{"agent_ready":true}`, 200)
		router.GET("/nodes/:id", h.Get)
		if !strings.Contains(string(request("GET", "/nodes/remote", "", 200)), `"schedulable":true`) {
			t.Fatal("idle node not ready")
		}
		request("POST", "/migrate/"+bot, `{"region":"missing"}`, 409)
		request("POST", "/migrate/"+bot, `{"region":"hk","required_labels":{"tier":"pro"}}`, 202)
		other := uuid.NewString()
		exec(`INSERT INTO bots(id,tenant_id,user_id,token_enc,status) VALUES($1,$2,$2,'other','active')`, other, user)
		request("POST", "/migrate/"+other, `{"node_id":"remote"}`, 409)
		exec(`UPDATE node_migrations SET expires_at=now()-interval '1 second'`)
		h.sweepExpiredMigrations(ctx)
		h.recoverAssignments(ctx)
		var status, source string
		check(db.QueryRow(ctx, `SELECT m.status,b.node_id FROM node_migrations m JOIN bots b ON b.id=m.bot_id WHERE b.id=$1`, bot).Scan(&status, &source))
		if status != "failed" || source != "local" {
			t.Fatal(status, source)
		}
		check(db.QueryRow(ctx, `SELECT status FROM node_migrations WHERE bot_id=$1`, other).Scan(&status))
		if status != "starting_target" {
			t.Fatal(status)
		}
	})
}
