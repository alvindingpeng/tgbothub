package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
)

func TestBotStatsAndAPIKeyRoutes(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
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
	cfg.MaxConns = 1
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	defer db.Close()
	oldPool := database.Pool
	database.Pool = db
	defer func() { database.Pool = oldPool }()
	exec := func(query string, args ...any) { t.Helper(); _, err := db.Exec(ctx, query, args...); check(err) }
	exec(`CREATE TEMP TABLE users(id uuid PRIMARY KEY,email text,name text);
		CREATE TEMP TABLE bot_runtime_leases(bot_id uuid,node_id text,worker_seen_at timestamptz,expires_at timestamptz);
 CREATE TEMP TABLE bots(node_id text,id uuid PRIMARY KEY,user_id uuid,tenant_id uuid,username text,first_name text,status text DEFAULT 'active',created_at timestamptz DEFAULT now(),updated_at timestamptz DEFAULT now());
		CREATE TEMP TABLE chats(bot_id uuid,id bigint,title text,type text,member_count int,created_at timestamptz DEFAULT now());
		CREATE TEMP TABLE message_logs(id bigserial,bot_id uuid,chat_id bigint,created_at timestamptz DEFAULT now());
		CREATE TEMP TABLE api_keys(id uuid DEFAULT gen_random_uuid(),tenant_id uuid,key_hash text,permissions jsonb,rate_limit int DEFAULT 0,enabled boolean DEFAULT true,expires_at timestamptz,last_used_at timestamptz);
		CREATE TEMP TABLE usage_records(tenant_id uuid,metric text,value bigint,period date, UNIQUE(tenant_id,metric,period));
		CREATE TEMP TABLE rules(id uuid PRIMARY KEY,tenant_id uuid,enabled boolean,updated_at timestamptz)`)
	user, tenant, other := uuid.NewString(), uuid.NewString(), uuid.NewString()
	bot, empty, foreign, rule := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO users VALUES ($1,'bot@example.invalid','owner')`, user)
	exec(`INSERT INTO bots(id,user_id,tenant_id) VALUES($1,$2,$3),($4,$2,$3),($5,$2,$6)`, bot, user, tenant, empty, foreign, other)
	exec(`INSERT INTO chats(bot_id,id) VALUES($1,-1001),($1,-1002),($1,-1003)`, bot)
	exec(`INSERT INTO message_logs(bot_id,chat_id,created_at) VALUES($1,-1001,now()),($1,-1002,now()),($1,-1001,now()-interval '25 hours')`, bot)
	exec(`INSERT INTO bot_runtime_leases VALUES ($1,'local',now(),now()+interval '1 minute'),($2,'local',now()-interval '2 minutes',now()+interval '1 minute')`, bot, empty)
	for name, handler := range map[string]gin.HandlerFunc{"bots": NewBotHandler(nil).List, "dashboard": NewDashboardHandler(nil).BotStatus, "admin": NewAdminHandler(nil, nil).GetAllBots} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest("GET", "/", nil)
		c.Set("tenant_id", tenant)
		c.Set("workspace_role", "viewer")
		handler(c)
		var list []models.BotWithStats
		check(json.Unmarshal(recorder.Body.Bytes(), &list))
		want := 2
		if name == "admin" {
			want = 3
		}
		if len(list) != want {
			t.Fatalf("%s: expected %d bots; got %s", name, want, recorder.Body.String())
		}
		for _, b := range list {
			if b.Online != (b.ID == bot) {
				t.Errorf("%s: incorrect runtime health", name)
			}
			if b.ID == bot && (b.ChatCount != 3 || b.MsgCount != 2) || b.ID != bot && (b.ChatCount != 0 || b.MsgCount != 0) || b.ID == foreign && name != "admin" {
				t.Fatalf("%s: wrong stats for %+v", name, b)
			}
		}
	}
	exec(`INSERT INTO rules(id,tenant_id,enabled) VALUES($1,$2,true)`, rule, tenant)
	for _, scope := range []string{"read:bots", "write:rules"} {
		digest := sha256.Sum256([]byte(scope))
		exec(`INSERT INTO api_keys(tenant_id,key_hash,permissions) VALUES($1,$2,$3)`, tenant, hex.EncodeToString(digest[:]), []string{scope})
	}
	router := gin.New()
	verify := func(c *gin.Context) {
		if middleware.GetTenantID(c) != tenant || middleware.GetUserID(c) != "" || middleware.IsAdmin(c) {
			t.Error("unexpected api key identity")
		}
	}
	router.GET("/bots/:id/chats", APIKeyAuthMiddleware("read:bots"), verify, NewPublicAPIHandler(nil).ListBotChats)
	router.POST("/rules/:id/toggle", APIKeyAuthMiddleware("write:rules"), verify, NewRuleHandler().ToggleRule)
	for _, tc := range []struct {
		method, path, scope string
		status              int
	}{
		{"GET", "/bots/" + bot + "/chats", "read:bots", 200},
		{"GET", "/bots/" + foreign + "/chats", "read:bots", 403},
		{"POST", "/rules/" + rule + "/toggle", "read:bots", 403},
		{"POST", "/rules/" + rule + "/toggle", "write:rules", 200},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"enabled":false}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", tc.scope)
		req.Header.Set("X-Workspace-ID", other)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		if recorder.Code != tc.status || tc.method == http.MethodGet && tc.status == 200 && !strings.Contains(recorder.Body.String(), "-1001") {
			t.Fatalf("%s %s: got %d, %s", tc.method, tc.path, recorder.Code, recorder.Body.String())
		}
	}
}
