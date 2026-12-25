package botengine

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/ruleengine"
	"github.com/telegrambothub/backend/internal/skills"
	telebot "gopkg.in/telebot.v3"
)

func TestSkillOrchestration(t *testing.T) {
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
	schema := "orch_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	defer db.Close()
	exec := func(q string, args ...any) { t.Helper(); _, err := db.Exec(ctx, q, args...); check(err) }
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	files, err := filepath.Glob("../../migrations/[0-9]*.sql")
	check(err)
	for _, path := range files {
		raw, err := os.ReadFile(path)
		check(err)
		exec(string(raw))
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()
	oldPool, oldRedis := database.Pool, database.Redis
	database.Pool, database.Redis = db, rdb
	defer func() { database.Pool, database.Redis = oldPool, oldRedis }()
	tenant, bot, chat := uuid.NewString(), uuid.NewString(), int64(-123)
	exec("INSERT INTO users(id,email,name,password_hash) VALUES($1,'orch@example.invalid','fixture','fixture')", tenant)
	exec("INSERT INTO tenants(id,name,plan) VALUES($1,'fixture','pro')", tenant)
	exec("INSERT INTO bots(id,tenant_id,user_id,token_enc) VALUES($1,$2,$2,'fixture')", bot, tenant)
	exec("INSERT INTO chats(bot_id,id,type) VALUES($1,-123,'supergroup'),($1,-124,'group')", bot)
	exec(`INSERT INTO skill_instances(bot_id,chat_id,skill_id,enabled,config) VALUES ($1,-123,'rules',true,'{"rules_text":"group rules","force_accept":true}'),($1,-123,'checkin',true,'{}'),($1,-123,'lottery',true,'{}')`, bot)
	exec(`INSERT INTO rules(tenant_id,bot_id,chat_id,name,trigger,conditions,actions) VALUES ($1,$2,-123,'rank','{"type":"skill.rules.accepted"}','[{"field":"user_id","operator":"equals","value":"42"}]','[{"type":"call_skill","config":{"command":"checkin_rank"},"on_error":"stop"}]')`, tenant, bot)
	exec(`INSERT INTO rules(tenant_id,name,trigger) VALUES($1,'different workspace','{"type":"skill.rules.accepted"}')`, uuid.NewString())
	rules, err := ruleengine.LoadRules(ctx, db, bot, chat)
	check(err)
	if len(rules) != 1 {
		t.Fatalf("want one tenant-scoped rule, got %d", len(rules))
	}
	var sends atomic.Int32
	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "sendMessage") {
			var body struct{ Text string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if strings.Contains(body.Text, "还没有人签到") || body.Text == "group rules" || strings.Contains(body.Text, "当前没有进行中的抽奖") || strings.Contains(body.Text, "Weekly poll") {
				sends.Add(1)
			}
			fmt.Fprint(w, `{"ok":true,"result":{"message_id":42,"chat":{"id":-123,"type":"supergroup"}}}`)
		} else {
			fmt.Fprint(w, `{"ok":true,"result":true}`)
		}
	}))
	defer tg.Close()
	tb, err := telebot.NewBot(telebot.Settings{Offline: true, URL: tg.URL, Token: "fixture"})
	check(err)
	inst := &Instance{ID: bot, TenantID: tenant, Bot: tb, Registry: skills.NewRegistry()}
	check(inst.Registry.Register(&skills.Rules{}))
	engine := skills.NewRuleEngine(db, rdb, tb)
	rule := rules[0]
	event := map[string]any{"user_id": 42, "chat_id": -124}
	ok, steps := engine.PlanRule(ctx, rule, event)
	if !ok || len(steps) != 1 || steps[0].Status != "planned" || sends.Load() != 0 {
		t.Fatalf("dry run: %+v", steps)
	}
	var usage int
	check(db.QueryRow(ctx, "SELECT count(*) FROM usage_events").Scan(&usage))
	if usage != 0 {
		t.Fatal("dry run billed usage")
	}
	t.Run("bindings cannot be borrowed from a sample or another group", func(t *testing.T) {
		unbound := rule
		unbound.Trigger.Type = ruleengine.TriggerMessage
		unbound.ChatID = nil
		_, plan := engine.PlanRule(ctx, unbound, map[string]any{"user_id": 42, "chat_id": chat})
		if len(plan) != 1 || plan[0].Status != "failed" {
			t.Errorf("sample supplied scope: %+v", plan)
		}
		wrong := int64(-124)
		unbound.ChatID = &wrong
		actual := engine.ExecuteActions(ctx, unbound, &telebot.Message{Chat: &telebot.Chat{ID: chat}})
		if len(actual) != 1 || !strings.Contains(actual[0], "❌") || sends.Load() != 0 {
			t.Fatalf("scope mismatch: %v", actual)
		}
	})
	t.Run("disabled event source blocks the debugger", func(t *testing.T) {
		exec("UPDATE skill_instances SET enabled=false WHERE skill_id='rules'")
		defer exec("UPDATE skill_instances SET enabled=true WHERE skill_id='rules'")
		_, plan := engine.PlanRule(ctx, rule, event)
		if len(plan) != 1 || plan[0].NodeID != "trigger" || plan[0].Status != "failed" {
			t.Errorf("inactive trigger: %+v", plan)
		}
	})
	key := "rules:accept:" + bot + ":-123:42"
	check(rdb.Set(ctx, key, "once", time.Minute).Err())
	cb := &telebot.Callback{ID: "ack", Data: "rules_accept:-123:42:once", Message: &telebot.Message{ID: 18, Chat: &telebot.Chat{ID: chat, Type: telebot.ChatSuperGroup}, Sender: &telebot.User{ID: 99}}, Sender: &telebot.User{ID: 42}}
	inst.processCallback(cb)
	inst.processCallback(cb)
	var result string
	check(db.QueryRow(ctx, "SELECT action_taken FROM rule_logs WHERE user_id=42 AND detail='' ").Scan(&result))
	if sends.Load() != 1 || !strings.Contains(result, "✅ call_skill: /checkin_rank") {
		t.Fatalf("sends=%d log=%s", sends.Load(), result)
	}
	msg := &telebot.Message{ID: 19, Chat: cb.Message.Chat, Sender: cb.Sender}
	blocked := func() {
		t.Helper()
		_, steps := engine.PlanRule(ctx, rule, event)
		result := engine.ExecuteActions(ctx, rule, msg)
		if len(steps) != 1 || steps[0].Status != "failed" || len(result) != 1 || !strings.Contains(result[0], "❌ call_skill[action-0]") || sends.Load() != 1 {
			t.Fatalf("expected denied, steps=%+v result=%v sends=%d", steps, result, sends.Load())
		}
	}
	exec("UPDATE skill_instances SET enabled=false WHERE skill_id='checkin'")
	blocked()
	exec("UPDATE skill_instances SET enabled=true")
	exec("INSERT INTO command_settings(bot_id,chat_id,skill_id,command_name,admin_only) VALUES($1,-123,'checkin','checkin_rank',true)", bot)
	blocked()
	exec("UPDATE command_settings SET admin_only=false,visible=false")
	blocked()
	exec("UPDATE command_settings SET visible=true")
	exec("INSERT INTO system_settings(key,value) VALUES('skill_min_plan.checkin','enterprise') ON CONFLICT(key) DO UPDATE SET value='enterprise'")
	blocked()
	exec("UPDATE system_settings SET value='free' WHERE key='skill_min_plan.checkin'")
	exec(`INSERT INTO interaction_versions(tenant_id,bot_id,chat_id,version,status,config,checksum,created_by) VALUES($1,$2,-123,1,'published','{"commands":[{"name":"checkin_rank","enabled":true,"menu_only":true,"scope":{"visibility":"whitelist"}},{"name":"guide","enabled":true,"actions":[{"type":"call_skill","config":{"command":"rules"}}]}]}','test',$1)`, tenant, bot)
	blocked()
	rule.TenantID = uuid.NewString()
	_, steps = engine.PlanRule(ctx, rule, event)
	if steps[0].Status != "failed" || steps[0].NodeID != "trigger" || !strings.Contains(steps[0].Error, "enable rules") {
		t.Fatalf("tenant: %+v", steps)
	}
	rule.TenantID = tenant
	other := int64(-124)
	rule.ChatID = &other
	_, steps = engine.PlanRule(ctx, rule, event)
	if steps[0].Status != "failed" || steps[0].NodeID != "trigger" || !strings.Contains(steps[0].Error, "enable rules") {
		t.Fatalf("group: %+v", steps)
	}
	msg.Text = "/guide"
	if !inst.executeStudioCommand(msg) || sends.Load() != 2 {
		t.Fatal("Studio did not send rules")
	}
	rule.ChatID = &chat
	rule.Trigger.Type = ruleengine.TriggerScheduled
	rule.Actions[0].Config["command"] = "lottery_status"
	if out := engine.ExecuteScheduled(ctx, rule); sends.Load() != 3 {
		t.Fatalf("scheduled: %v", out)
	}
	exec("INSERT INTO skill_instances(bot_id,chat_id,skill_id,enabled,config) VALUES ($1,-123,'polls',true,'{}')", bot)
	rule.Actions[0].Config["command"] = "poll_list"
	pollKey := "polls:" + bot + ":-123"
	check(rdb.Set(ctx, pollKey, `[{"question":"Weekly poll"}]`, time.Minute).Err())
	if out := engine.ExecuteScheduled(ctx, rule); sends.Load() != 4 {
		t.Fatalf("poll: %v", out)
	}
	check(rdb.Set(ctx, pollKey, "invalid", time.Minute).Err())
	if out := engine.ExecuteScheduled(ctx, rule); sends.Load() != 4 || !strings.Contains(out[0], "delivery failed") {
		t.Fatalf("invalid poll: %v", out)
	}
	var success, failed int
	check(db.QueryRow(ctx, "SELECT count(*) FILTER(WHERE action='orchestration_sent'),count(*) FILTER(WHERE action='orchestration_failed') FROM message_logs WHERE bot_id=$1 AND chat_id=-123 AND text='' AND username=''", bot).Scan(&success, &failed))
	if success != 4 || failed != 6 {
		t.Fatalf("receipt counts: %d/%d", success, failed)
	}
}
