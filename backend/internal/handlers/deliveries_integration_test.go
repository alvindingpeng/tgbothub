package handlers

import (
	"context"
	"crypto/sha256"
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
	t.Run("new owners can orchestrate skills", func(t *testing.T) {
		exec("UPDATE system_settings SET value='true' WHERE key='registration_enabled'")
		router.POST("/register", NewAuthHandler().Register)
		router.POST("/workspaces", middleware.AuthMiddleware(), (&WorkspaceHandler{}).Create)
		request("POST", "/register", fmt.Sprintf(`{"email":"owner@example.invalid","name":"Owner","password":"%s"}`, uuid.NewString()), 201)
		request("POST", "/workspaces", `{"name":"Studio team"}`, 201)
		var count int
		check(db.QueryRow(ctx, "SELECT count(*) FROM workspace_members w JOIN users u ON w.user_id=u.id WHERE u.email='owner@example.invalid' AND w.role='owner' AND w.can_edit AND w.can_publish").Scan(&count))
		if count != 2 {
			t.Fatalf("owner workspaces with edit and publish: %d", count)
		}
	})
	request("POST", "/api/auth/login", `{"email":"retry@example.invalid","password":"test-password"}`, 200)
	t.Run("automation review and replay", func(t *testing.T) {
		exec("UPDATE workspace_members SET can_edit=true,can_publish=true WHERE tenant_id=$1", user)
		a := NewAutomationHandler()
		h := NewRuleHandler()
		team := NewCollaborationHandler()
		g := router.Group("/flow", middleware.AuthMiddleware())
		g.POST("/create", h.CreateRule)
		g.GET("/rules", h.ListRules)
		g.PUT("/:id", h.UpdateRule)
		g.GET("/:id/versions", a.ListVersions)
		g.GET("/tasks", ListTasks)
		g.POST("/:id/toggle", h.ToggleRule)
		g.POST("/:id/draft", a.CreateDraft)
		g.POST("/:id/submit", team.RequestApproval)
		g.PUT("/review/:approvalId", team.ReviewApproval)
		g.POST("/:id/publish/:version", a.Publish)
		g.POST("/:id/rollback/:version", a.Rollback)
		g.GET("/runs/:id", AutomationRun)
		g.POST("/tasks/:source/:id", RetryTask)
		def := fmt.Sprintf(`{"name":"scheduled","bot_id":"%s","chat_id":-123,"trigger":{"type":"scheduled","config":{"interval":"1h"}},"actions":[{"type":"send_to_chat","config":{"text":"example"}}]}`, bot)
		request("POST", "/flow/create", strings.ReplaceAll(def, `"chat_id":-123,`, ""), 422)
		for _, cfg := range []string{`"interval":"0s"`, `"mode":"daily","at":"25:00"`, `"mode":"daily","at":"12:00","tz":"bad/zone"`, `"mode":1,"interval":"1h"`} {
			request("POST", "/flow/create", strings.Replace(def, `"interval":"1h"`,cfg,1),422)
		}
		request("POST", "/flow/create",strings.Replace(def, "send_to_chat", "ban",1),422)
		var r struct {
			ID      string
			Enabled bool
		}
		check(json.Unmarshal(request("POST", "/flow/create", def, 201), &r))
		if r.Enabled || r.ID == "" {
			t.Fatal("new draft must not run")
		}
		p := "/flow/" + r.ID
		request("POST", p+"/toggle", `{"enabled":true}`, 409)
		request("POST", p+"/toggle", `{}`, 400)
		request("POST", p+"/publish/1", "", 409)
		request("POST", p+"/rollback/1", "", 409)
		request("POST", p+"/submit", `{"version":9}`, 409)
		approve := func(v int) {
			body := fmt.Sprintf(`{"version":%d}`, v)
			var ticket struct{ ID string }
			check(json.Unmarshal(request("POST", p+"/submit", body, 201), &ticket))
			if !strings.Contains(string(request("GET", "/flow/rules", "", 200)), `"has_pending":true`) || !strings.Contains(string(request("GET", p+"/versions", "", 200)), ticket.ID) {
				t.Fatal("pending approval missing from rule or version")
			}
			if v == 1 {
				request("PUT", "/flow/review/"+ticket.ID, `{"status":"rejected","reason":" "}`, 400)
				request("PUT", "/flow/review/"+ticket.ID, `{"status":"rejected","reason":"check"}`, 200)
				if !strings.Contains(string(request("GET", p+"/versions", "", 200)), `"rejection_reason":"check"`) {
					t.Fatal("rejection lost")
				}
				request("POST", p+"/submit", body, 201)
			}
			request("PUT", "/flow/review/"+ticket.ID, `{"status":"approved"}`, 200)
			request("POST", fmt.Sprintf("%s/publish/%d", p, v), "", 200)
		}
		approve(1)
		run := uuid.NewString()
		exec(`INSERT INTO automation_runs(id,rule_id,tenant_id,version,bot_id,chat_id,trigger_type,status,error,due_at) VALUES($1,$2,$3,1,$4,-123,'scheduled','failed','delivery_unknown',now())`, run, r.ID, user, bot)
		exec(`INSERT INTO automation_run_steps(run_id,node_id,position,action_type,status,input) VALUES($1,'action-0',0,'send_to_chat','unknown','{"text":"private payload"}')`, run)
		if result := string(request("GET", "/flow/runs/"+run, "", 200)); !strings.Contains(result, "action-0") || strings.Contains(result, "private payload") {
			t.Fatal("missing or unsafe run details")
		}
		if !strings.Contains(string(request("GET", "/flow/tasks?source=automation&state=failed", "", 200)), "unknown") {
			t.Fatal("uncertain delivery missing from task list")
		}
		retry := "/flow/tasks/automation/" + run
		exec("UPDATE workspace_members SET can_publish=false WHERE tenant_id=$1", user)
		request("POST", retry+"?confirm_not_received=true", "", 403)
		exec("UPDATE workspace_members SET can_publish=true WHERE tenant_id=$1", user)
		request("POST", retry, "", 409)
		request("POST", retry+"?confirm_not_received=true", "", 202)
		request("POST", retry+"?confirm_not_received=true", "", 409)
		request("POST", p+"/draft", `{"definition":`+def+`}`, 201)
		approve(2)
		request("POST", p+"/publish/1", "", 409)
		request("POST", p+"/rollback/1", "", 200)
		exec("UPDATE automation_runs SET status='dead' WHERE id=$1", run)
		request("POST", retry, "", 409)
		request("PUT", p, `{"enabled":true}`, 400)
		request("PUT", p, `{"name":"new draft"}`, 201)
		request("PUT", p, `{"trigger":{"type":"message"},"actions":[{"type":"reply","config":{"text":"welcome"}}]}`, 201)
		var revisions []struct{ Definition automationDefinition }
		check(json.Unmarshal(request("GET", p+"/versions", "", 200), &revisions))
		if len(revisions) != 5 || revisions[1].Definition.Name != "new draft" || revisions[1].Definition.Trigger.Config["interval"] != "1h" || len(revisions[0].Definition.Trigger.Config) != 0 {
			t.Fatal("partial edit lost omitted fields or merged obsolete config")
		}
		if strings.Contains(string(request("GET", "/flow/rules", "", 200)), "new draft") {
			t.Fatal("partial update changed published rule")
		}
	})
	t.Run("API keys can only create a scoped inactive draft",func(t *testing.T){
		h:=NewRuleHandler()
		router.POST("/open/rules",APIKeyAuthMiddleware("write:rules"),h.CreateRule)
		router.POST("/open/rules/:id/toggle",APIKeyAuthMiddleware("write:rules"),h.ToggleRule)
		for _,scope:=range []string{"read:rules","write:rules"} {
			key:=uuid.NewString()
			exec(`INSERT INTO api_keys(tenant_id,name,key_hash,key_prefix,permissions) VALUES ($1,'test',$2,'test',$3)`,user,fmt.Sprintf("%x",sha256.Sum256([]byte(key))),[]string{scope})
			post:=func(path,body string,want int) []byte {
				req:=httptest.NewRequest("POST",path,strings.NewReader(body))
				req.Header.Set("X-API-Key",key)
				w:=httptest.NewRecorder()
				router.ServeHTTP(w,req)
				if w.Code!=want {t.Fatalf("%s %s: %d want %d",scope,path,w.Code,want)}
				return w.Body.Bytes()
			}
			const body=`{"name":"api","enabled":true,"trigger":{"type":"message"},"actions":[{"type":"delete_message"}]}`
			if scope=="read:rules" {post("/open/rules",body,403);continue}
			var draft struct{ID string;Enabled bool}
			check(json.Unmarshal(post("/open/rules",body,201),&draft))
			if draft.Enabled || draft.ID=="" {t.Fatal("API key activated draft")}
			post("/open/rules/"+draft.ID+"/toggle",`{"enabled":true}`,409)
		}
	})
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
		router.POST(scope+"/impact", middleware.AuthMiddleware(), skillHandler.Impact)
		router.POST(scope+"/toggle", middleware.AuthMiddleware(), skillHandler.ToggleSkill)
		router.PUT(scope+"/config", middleware.AuthMiddleware(), skillHandler.UpdateConfig)
		router.GET(scope+"/versions", middleware.AuthMiddleware(), skillHandler.Versions)
		router.POST(scope+"/templates", middleware.AuthMiddleware(), skillHandler.Versions)
		router.DELETE(scope+"/templates/:template", middleware.AuthMiddleware(), skillHandler.Versions)
		router.POST(scope+"/batch", middleware.AuthMiddleware(), skillHandler.Batch)
		router.POST(scope+"/simulate", middleware.AuthMiddleware(), skillHandler.Simulate)
		prefix := "/api/bots/" + bot + "/chats/-123/skills/checkin"
		exec(`INSERT INTO interaction_versions(tenant_id,bot_id,chat_id,config,checksum,version,status)
			VALUES($1,$2,-123,'{"commands":[{"name":"checkin","enabled":true,"menu_only":true,"scope":{"visible":true,"in_menu":true}},{"name":"checkin_reset","enabled":true,"menu_only":true,"scope":{"visible":true,"in_menu":true}}],"menus":[{"title":"Main","buttons":[{"text":"Sign","behavior":{"type":"command","command":{"command_name":"checkin"}}}]}]}','test',3,'published')`, user, bot)
		if !strings.Contains(string(request("GET", prefix+"/impact", "", 200)), "Main / Sign") {
			t.Fatal("missing impact")
		}
		request("POST", prefix+"/toggle", `{"enabled":true,"config":{"unexpected":1}}`, 400)
		check(registry.Register(&skills.Rules{}))
		rules := strings.TrimSuffix(prefix, "checkin") + "rules"
		skillHandler.rights = func(context.Context, string, int64) (telegramRights, bool) {
			return telegramRights{Status: "member"}, true
		}
		preview := string(request("POST", rules+"/impact", `{"force_accept":true,"link_warn_system":true}`, 200))
		if !strings.Contains(preview, "skill:warn-system") || !strings.Contains(preview, "can_restrict_members") {
			t.Fatal(preview)
		}
		request("POST", rules+"/toggle", `{"enabled":true,"config":{"force_accept":true}}`, 422)
		var exists bool
		check(db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM skill_instances WHERE bot_id=$1 AND skill_id='rules')", bot).Scan(&exists))
		if exists {
			t.Fatal("failed preflight mutated skills")
		}
		skillHandler.rights = func(context.Context, string, int64) (telegramRights, bool) {
			return telegramRights{Status: "administrator", Restrict: true}, true
		}
		request("POST", rules+"/toggle", `{"enabled":true,"config":{"force_accept":true}}`, 200)
		skillHandler.rights = func(context.Context, string, int64) (telegramRights, bool) { return telegramRights{}, false }
		request("PUT", rules+"/config", `{"force_accept":true}`, 422)
		request("POST", rules+"/toggle", `{"enabled":false}`, 200)
		request("POST", rules+"/toggle", `{"enabled":true,"config":{"force_accept":false}}`, 422)
		recorder := &menuRecorder{}
		ih := InteractionHandler{engine: recorder, registry: registry}
		commands := CommandHandler{engine: recorder, registry: registry}
		router.POST("/api/bots/:id/chats/:chatId/commands/sync", middleware.AuthMiddleware(), commands.SyncCommands)
		syncToggle := func(t *testing.T, chat string, enabled bool, index int) botengine.IPCSyncCommandsRequest {
			t.Helper()
			path := "/api/bots/" + bot + "/chats/" + chat
			request("POST", path+"/skills/checkin/toggle", fmt.Sprintf(`{"enabled":%t,"config":{"streak_bonus":%d}}`, enabled, index), 200)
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
		t.Run("command menu and button obey the draft policy", func(t *testing.T) {
			exec("UPDATE workspace_members SET can_publish=true WHERE tenant_id=$1", user)
			router.POST("/api/bots/:id/chats/:chatId/validate", middleware.AuthMiddleware(), ih.Validate)
			router.POST("/api/bots/:id/chats/:chatId/publish", middleware.AuthMiddleware(), ih.Publish)
			path := "/api/bots/" + bot + "/chats/-123"
			action := `[{"type":"call_skill","config":{"command":"checkin_rank"}}]`
			draft := fmt.Sprintf(`{"commands":[{"name":"top","enabled":true,"actions":%[1]s},{"name":"checkin_rank","enabled":true,"menu_only":true}],"menus":[{"title":"Rank","enabled":true,"on_enter":%[1]s,"buttons":[{"text":"Top","enabled":true,"behavior":{"type":"run_actions","run_actions":{"actions":%[1]s}}}]}]}`, action)
			if out := request("POST", path+"/validate", draft, 200); !strings.Contains(string(out), `"ok":true`) {
				t.Fatal(string(out))
			}
			restricted := strings.Replace(draft, `"menu_only":true`, `"menu_only":true,"scope":{"visibility":"admin"}`, 1)
			out := string(request("POST", path+"/publish", `{"config":`+restricted+"}", 422))
			for _, p := range []string{"commands[0].actions", "menus[0].on_enter", "menus[0].buttons[0].behavior.run_actions.actions"} {
				if !strings.Contains(out, p) {
					t.Fatalf("missing %s: %s", p, out)
				}
			}
		})
		request("PUT", prefix+"/config", `{"rank_size":-1}`, 400)
		var marker string
		check(db.QueryRow(ctx, `SELECT config->>'streak_bonus' FROM skill_instances WHERE skill_id='checkin' AND chat_id=-123`).Scan(&marker))
		if marker != "0" {
			t.Fatal("skill config was reset")
		}
	})
	t.Run("regression requires real samples and a successful candidate", func(t *testing.T) {
		exec("UPDATE workspace_members SET can_edit=true WHERE tenant_id=$1", user)
		sample := uuid.NewString()
		exec("INSERT INTO automation_event_samples(id,tenant_id,name,payload) VALUES($1,$2,'sample','{}')", sample, user)
		router.POST("/regression", middleware.AuthMiddleware(), NewAutomationHandler().Regression)
		regress := func(id, a, b string, want int) string {
			return string(request("POST", "/regression", fmt.Sprintf(`{"sample_ids":["%s"],"baseline":%s,"candidate":%s}`, id, a, b), want))
		}
		valid := fmt.Sprintf(`{"bot_id":"%s","chat_id":-123,"trigger":{"type":"message"},"actions":[{"type":"call_skill","config":{"command":"checkin_rank"}}]}`, bot)
		invalid := strings.Replace(valid, "checkin_rank", "lottery_status", 1)
		if out := regress(sample, valid, valid, 200); !strings.Contains(out, `"passed":true`) {
			t.Fatal(out)
		}
		if out := regress(sample, valid, invalid, 200); !strings.Contains(out, `"changed":1`) {
			t.Fatal(out)
		}
		if out := regress(sample, invalid, invalid, 200); !strings.Contains(out, `"passed":false`) {
			t.Errorf("failed candidate passed: %s", out)
		}
		regress(uuid.NewString(), valid, valid, 422)
	})
	t.Run("skill version lifecycle and atomic batch", func(t *testing.T) {
		prefix := "/api/bots/" + bot + "/chats/-123/skills/checkin"
		for _, p := range []string{"down/045_skill_config_versions.down.sql", "045_skill_config_versions.sql"} {
			data, e := os.ReadFile("../../migrations/" + p)
			check(e)
			exec(string(data))
		}
		other, foreignTemplate := uuid.NewString(), uuid.NewString()
		exec("INSERT INTO tenants(id,name,plan) VALUES($1,'other','free')", other)
		exec("INSERT INTO skill_templates(id,tenant_id,skill_id,name,config) VALUES($1,$2,'checkin','other-template','{}')", foreignTemplate, other)
		if strings.Contains(string(request("GET", prefix+"/versions", "", 200)), "other-template") {
			t.Fatal("cross-tenant template exposed")
		}
		request("DELETE", prefix+"/templates/"+foreignTemplate, "", 404)
		payload := map[string]any{"chat_ids": []int64{-123, -124}, "config": map[string]int{"rank_size": 8}}
		batch := func(want int) []byte {
			body, _ := json.Marshal(payload)
			return request("POST", prefix+"/batch", string(body), want)
		}
		var preview struct{ Revisions map[string]string }
		check(json.Unmarshal(batch(200), &preview))
		if len(preview.Revisions) != 2 {
			t.Fatal("missing dry run targets")
		}
		var count int
		check(db.QueryRow(ctx, "SELECT count(*) FROM skill_instances WHERE config ? 'rank_size'").Scan(&count))
		if count != 0 {
			t.Fatal("dry run wrote configuration")
		}
		payload["revisions"] = preview.Revisions
		batch(200)
		batch(409)
		check(db.QueryRow(ctx, "SELECT count(*) FROM skill_instances WHERE skill_id='checkin' AND config->>'rank_size'='8'").Scan(&count))
		if count != 2 {
			t.Fatal("incomplete batch")
		}
		payload["chat_ids"] = []int64{-123, -98765}
		batch(404)
		var versions []struct{ Config map[string]any }
		check(json.Unmarshal(request("GET", prefix+"/versions", "", 200), &versions))
		if len(versions) != 2 {
			t.Fatal("missing version")
		}
		old, _ := json.Marshal(versions[1].Config)
		request("PUT", prefix+"/config", string(old), 200)
		check(db.QueryRow(ctx, "SELECT count(*) FROM skill_instances WHERE skill_id='checkin' AND chat_id=-123 AND config->>'streak_bonus'='0' AND enabled").Scan(&count))
		if count != 1 {
			t.Fatal("rollback failed")
		}
	})
	t.Run("command writes use the original chat and reject a stale snapshot", func(t *testing.T) {
		exec(`INSERT INTO skill_instances(bot_id,chat_id,skill_id,config,enabled) VALUES($1,-123,'rules','{}',true),($1,-124,'rules','{}',true) ON CONFLICT (bot_id,chat_id,skill_id) DO UPDATE SET config='{}',enabled=true`, bot)
		sc := skills.SkillContext{BotID: bot, ChatID: -123, DB: db, Bot: tb}
		check(db.QueryRow(ctx, "SELECT config,xmin::text FROM skill_instances WHERE bot_id=$1 AND chat_id=-123 AND skill_id='rules'", bot).Scan(&sc.Config, &sc.ConfigRevision))
		for _, cmd := range (&skills.Rules{}).Commands() {
			if cmd.Name != "rules_timeout" {
				continue
			}
			for _, value := range []string{"9", "15"} {
				c := tb.NewContext(telebot.Update{Message: &telebot.Message{Chat: &telebot.Chat{ID: -123}, Text: "/rules_timeout " + value}})
				c.Set("skill_ctx", sc)
				check(cmd.Handler(c))
			}
		}
		var matches int
		check(db.QueryRow(ctx, `SELECT count(*) FROM skill_instances WHERE bot_id=$1 AND skill_id='rules' AND ((chat_id=-123 AND config->>'accept_timeout'='9') OR (chat_id=-124 AND config='{}'))`, bot).Scan(&matches))
		if matches != 2 {
			t.Fatal("command overwrote a new revision or another group")
		}
	})
	t.Run("credential migration and rotation", func(t *testing.T) {
		middleware.InitEncryption(strings.Repeat("x", 32))
		check(registry.Register(&skills.AIAssistant{}))
		exec(`INSERT INTO skill_instances(bot_id,chat_id,skill_id,config,enabled) VALUES($1,-124,'ai-assistant','{"api_key":"legacy-fixture","model":"gpt-4o-mini"}',false)`, bot)
		for _, expected := range []int{1, 0} {
			n, err := registry.BackfillSecrets(ctx, db)
			check(err)
			if n != expected {
				t.Fatalf("migrated %d", n)
			}
		}
		prefix := "/api/bots/" + bot + "/chats/-124/skills"
		router.GET("/api/bots/:id/chats/:chatId/skills", middleware.AuthMiddleware(), NewSkillHandler(registry).GetInstances)
		read := func(want string) {
			var key string
			check(db.QueryRow(ctx, `SELECT config->>'api_key' FROM skill_instances WHERE skill_id='ai-assistant' AND bot_id=$1`, bot).Scan(&key))
			plain, e := middleware.DecryptToken(strings.TrimPrefix(key, "tbh:enc:v1:"))
			check(e)
			list := string(request("GET", prefix, "", 200))
			if plain != want || strings.Contains(list, key) || strings.Contains(list, want) || !strings.Contains(list, `"has_secret":{"api_key":true}`) {
				t.Fatal("credential storage or redaction failed")
			}
		}
		read("legacy-fixture")
		trial := prefix + "/ai-assistant/simulate"
		request("POST", trial, `{"text":"/ai hi","config":{"unexpected":true}}`, 400)
		result := string(request("POST", trial, `{"text":"/ai hi","config":{"api_key":"trial-fixture"}}`, 200))
		if !strings.Contains(result, `"outputs":["hi"]`) || strings.Contains(result, "fixture") {
			t.Fatal("invalid trial result or exposed secret")
		}
		read("legacy-fixture")
		path := prefix + "/ai-assistant/config"
		request("PUT", path, `{"api_key":"","model":"gpt-4o-mini"}`, 200)
		read("legacy-fixture")
		request("PUT", path, `{"api_base":"https://other.invalid"}`, 400)
		request("PUT", path, `{"api_key":"replacement-fixture"}`, 200)
		read("replacement-fixture")
		base := prefix + "/ai-assistant"
		var saved struct{ ID string }
		check(json.Unmarshal(request("POST", base+"/templates", `{"name":"fixture","config":{"api_key":"must-not-store"}}`, 201), &saved))
		versions := string(request("GET", base+"/versions", "", 200))
		if strings.Contains(versions, "api_key") || strings.Contains(versions, "must-not-store") {
			t.Fatal("credential in history")
		}
		var leaks int
		check(db.QueryRow(ctx, "SELECT count(*) FROM skill_config_versions WHERE config ? 'api_key'").Scan(&leaks))
		if leaks != 0 {
			t.Fatal("credential stored in history")
		}
		request("DELETE", base+"/templates/"+saved.ID, "", 204)
		request("DELETE", base+"/templates/"+saved.ID, "", 404)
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
	t.Run("worker dispatch moderates before replies and acknowledges each callback once", func(t *testing.T) {
		var replies, deletes, answers atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/botfixture/getChatMemberCount":
				fmt.Fprint(w, `{"ok":true,"result":2}`)
				return
			case "/botfixture/deleteMessage":
				deletes.Add(1)
			case "/botfixture/answerCallbackQuery":
				answers.Add(1)
			case "/botfixture/sendMessage":
				replies.Add(1)
				fmt.Fprint(w, `{"ok":true,"result":{"message_id":11}}`)
				return
			default:
				t.Errorf("unexpected command %s", r.URL.Path)
			}
			fmt.Fprint(w, `{"ok":true,"result":true}`)
		}))
		defer srv.Close()
		workerBot, e := telebot.NewBot(telebot.Settings{Synchronous: true, Offline: true, URL: srv.URL, Token: "fixture"})
		check(e)
		workerBot.Me = &telebot.User{ID: 1000, Username: "fixture"}
		reg := skills.NewRegistry()
		for _, s := range []skills.Skill{&skills.TypeLocks{}, &skills.AutoReply{}, &skills.Lottery{}} {
			check(reg.Register(s))
		}
		worker := &botengine.Instance{ID: bot, TenantID: user, Registry: reg, Bot: workerBot}
		worker.RegisterHandlers()
		exec(`INSERT INTO chats(bot_id,id) VALUES($1,-555)`, bot)
		exec(`INSERT INTO skill_instances(bot_id,chat_id,skill_id,enabled,config) VALUES
            ($1,-555,'type-locks',true,'{"lock_text":true,"admin_exempt":false,"delete_delay":0}'),
            ($1,-555,'auto-reply',true,'{"rules":[{"keyword":"hello","replies":["ignored"]}]}')`, bot)
		msg := &telebot.Message{ID: 801, Chat: &telebot.Chat{ID: -555, Type: telebot.ChatSuperGroup}, Sender: &telebot.User{ID: 99}, Text: "hello"}
		cb := &telebot.Callback{ID: "callback1", Data: "lottery_join", Message: msg, Sender: msg.Sender}
		for range 2 {
			check(worker.Dispatch(telebot.Update{Message: msg}))
			check(worker.Dispatch(telebot.Update{Callback: cb}))
		}
		var blocked, other int
		check(db.QueryRow(ctx, `SELECT count(*) filter(where action='deleted'),count(*) filter(where action!='deleted') FROM message_logs WHERE bot_id=$1 AND chat_id=-555`, bot).Scan(&blocked, &other))
		if deletes.Load() != 1 || replies.Load() != 1 || answers.Load() != 1 || blocked != 1 || other != 0 {
			t.Fatalf("delete=%d send=%d answer=%d blocked=%d other=%d", deletes.Load(), replies.Load(), answers.Load(), blocked, other)
		}
		for _, command := range []string{"/ping", "/typelocks_unlockall"} {
			msg.ID++
			msg.Text = command
			check(worker.Dispatch(telebot.Update{Message: msg}))
		}
		if deletes.Load() != 3 || replies.Load() != 3 {
			t.Fatalf("registered commands bypassed moderation: deletes=%d replies=%d", deletes.Load(), replies.Load())
		}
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
