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
	"github.com/telegrambothub/backend/internal/taskqueue"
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
	exec("INSERT INTO chats(bot_id,id,title,type) VALUES($1,-123,'Main Group','supergroup'),($1,-124,'Other Group','group'),($1,-125,'Preserved Group','supergroup')", bot)
	exec(`INSERT INTO skill_instances(bot_id,chat_id,skill_id,enabled,config) VALUES ($1,-123,'rules',true,'{"rules_text":"group rules","force_accept":true}'),($1,-123,'checkin',true,'{}'),($1,-123,'lottery',true,'{}')`, bot)
	exec(`INSERT INTO skill_instances(bot_id,chat_id,skill_id,enabled,config) VALUES ($1,-125,'welcome',true,'{"welcome_text":"Welcome to {chat_title}"}')`, bot)
	exec(`INSERT INTO rules(tenant_id,bot_id,chat_id,name,trigger,conditions,actions) VALUES ($1,$2,-123,'rank','{"type":"skill.rules.accepted"}','[{"field":"user_id","operator":"equals","value":"42"}]','[{"type":"call_skill","config":{"command":"checkin_rank"},"on_error":"stop"}]')`, tenant, bot)
	exec(`INSERT INTO rules(tenant_id,name,trigger) VALUES($1,'different workspace','{"type":"skill.rules.accepted"}')`, uuid.NewString())
	rules, err := ruleengine.LoadRules(ctx, db, bot, chat)
	check(err)
	if len(rules) != 1 {
		t.Fatalf("want one tenant-scoped rule, got %d", len(rules))
	}
	var sends, onboardingSends atomic.Int32
	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "sendMessage") {
			var body struct{ Text string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if strings.Contains(body.Text, "还没有人签到") || body.Text == "group rules" || strings.Contains(body.Text, "当前没有进行中的抽奖") || strings.Contains(body.Text, "Weekly poll") || body.Text == "parallel event" || body.Text == "TBH-ORDER-42 · fixture product · 5.00 USD · alice" {
				sends.Add(1)
			}
			if body.Text == "Welcome to Preserved Group" {
				onboardingSends.Add(1)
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
	check(inst.Registry.Register(&skills.Welcome{}))
	identityEvent := SkillEvent{BotID: bot, EventID: "registered-chat-identity", Trigger: "skill.rules.accepted", ChatID: -125, MessageID: 31, Actor: telebot.User{ID: 43}}
	check(inst.ProcessSkillEvent(ctx, identityEvent))
	var title, chatType string
	check(db.QueryRow(ctx, `SELECT title,type FROM chats WHERE bot_id=$1 AND id=-125`, bot).Scan(&title, &chatType))
	if title != "Preserved Group" || chatType != "supergroup" || onboardingSends.Load() != 1 {
		t.Fatalf("post-verification onboarding lost group identity: title=%q type=%q sends=%d", title, chatType, onboardingSends.Load())
	}
	skills.EnsureChatRegistered(bot, &telebot.Chat{ID: -125}, nil)
	check(db.QueryRow(ctx, `SELECT title,type FROM chats WHERE bot_id=$1 AND id=-125`, bot).Scan(&title, &chatType))
	if title != "Preserved Group" || chatType != "supergroup" {
		t.Fatalf("incomplete synthetic chat overwrote registered identity: title=%q type=%q", title, chatType)
	}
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
	exec(`CREATE FUNCTION fail_skill_event_insert() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.kind='skill_event' THEN RAISE EXCEPTION 'fixture queue unavailable'; END IF; RETURN NEW; END $$`)
	exec(`CREATE TRIGGER fail_skill_event_insert BEFORE INSERT ON worker_tasks FOR EACH ROW EXECUTE FUNCTION fail_skill_event_insert()`)
	if err := inst.Dispatch(telebot.Update{ID: 701, Callback: cb}); err == nil {
		t.Fatal("expected callback to report a failed follow-up enqueue")
	}
	if value, err := rdb.Get(ctx, key).Result(); err != nil || value != "once" {
		t.Fatalf("queue failure consumed the rules confirmation: value=%q err=%v", value, err)
	}
	exec(`DROP TRIGGER fail_skill_event_insert ON worker_tasks`)
	exec(`DROP FUNCTION fail_skill_event_insert()`)
	if err := inst.Dispatch(telebot.Update{ID: 701, Callback: cb}); err != nil {
		t.Fatalf("confirmation retry after queue recovery: %v", err)
	}
	inst.Dispatch(telebot.Update{ID: 701, Callback: cb})
	stale := *cb
	stale.ID, stale.Data = "ack-stale", "rules_accept:-123:42:old-token"
	stale.Message = &telebot.Message{ID: 19, Chat: cb.Message.Chat, Sender: cb.Message.Sender}
	if err := inst.Dispatch(telebot.Update{ID: 702, Callback: &stale}); err != nil {
		t.Fatalf("stale confirmation callback: %v", err)
	}
	var pending int
	check(db.QueryRow(ctx, "SELECT count(*) FROM worker_tasks WHERE kind='skill_event' AND status='pending'").Scan(&pending))
	if pending != 1 || sends.Load() != 0 {
		t.Fatalf("expected one durable skill event before delivery; queued=%d sends=%d", pending, sends.Load())
	}
	task, err := taskqueue.Claim(ctx, db, bot, "test-worker")
	check(err)
	if task == nil || task.Kind != "skill_event" {
		t.Fatalf("expected skill event task, got %+v", task)
	}
	var skillEvent SkillEvent
	check(json.Unmarshal(task.Payload, &skillEvent))
	check(inst.ProcessSkillEvent(ctx, skillEvent))
	if !taskqueue.Complete(ctx, db, task) {
		t.Fatal("skill event task completion was not confirmed")
	}
	check(taskqueue.EnqueueOnce(ctx, db, bot, "skill_event", skillEvent.EventID, task.Payload))
	var events int
	check(db.QueryRow(ctx, "SELECT count(*) FROM worker_tasks WHERE kind='skill_event'").Scan(&events))
	if events != 1 {
		t.Fatalf("completed skill event was enqueued %d times", events)
	}
	check(inst.ProcessSkillEvent(ctx, skillEvent))
	if sends.Load() != 1 {
		t.Fatalf("replayed skill event sent %d automation messages", sends.Load())
	}
	var eventRuns, eventCharges int
	check(db.QueryRow(ctx, "SELECT count(*) FROM automation_runs WHERE source_event_id=$1", skillEvent.EventID).Scan(&eventRuns))
	check(db.QueryRow(ctx, `SELECT count(*) FROM usage_events u JOIN automation_runs r ON u.source_id=r.id::text WHERE r.source_event_id=$1`, skillEvent.EventID).Scan(&eventCharges))
	if eventRuns != 1 || eventCharges != 1 {
		t.Fatalf("duplicate event side effects: runs=%d charges=%d", eventRuns, eventCharges)
	}
	beforeInactive := sends.Load()
	exec("UPDATE rules SET enabled=false WHERE id=$1", rule.ID)
	inactiveEvent := skillEvent
	inactiveEvent.EventID += ":disabled"
	check(inst.ProcessSkillEvent(ctx, inactiveEvent))
	exec("UPDATE rules SET enabled=true WHERE id=$1", rule.ID)
	if sends.Load() != beforeInactive {
		t.Fatal("disabled rule executed a queued skill event")
	}
	var logged int
	check(db.QueryRow(ctx, "SELECT count(*) FROM rule_logs WHERE rule_id=$1", rule.ID).Scan(&logged))
	if logged != 1 {
		t.Fatalf("replayed skill event logged %d times", logged)
	}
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
	t.Run("retry only unconfirmed steps after restart", func(t *testing.T) {
		exec(`INSERT INTO rules(tenant_id,bot_id,chat_id,name,trigger,actions) VALUES($1,$2,-123,'daily',
		'{"type":"scheduled","config":{"interval":"1h"}}','[{"type":"call_skill","config":{"command":"rules"}},{"type":"call_skill","config":{"command":"poll_list"}}]')`, tenant, bot)
		tick := func() {
			skills.NewRuleEngine(db, rdb, tb).TickScheduledRules(ctx, bot, func(_, _, err string) { t.Error(err) })
		}
		tick()
		tick()
		if sends.Load() != 5 {
			t.Fatalf("first step was sent %d times", sends.Load()-4)
		}
		var queued int
		check(db.QueryRow(ctx, "SELECT count(*) FROM automation_runs WHERE trigger_type='scheduled' AND status='queued'").Scan(&queued))
		if queued != 1 {
			t.Fatal("failed schedule was not queued for retry")
		}
		exec("UPDATE automation_runs SET next_attempt=now() WHERE trigger_type='scheduled'")
		check(rdb.Set(ctx, pollKey, `[{"question":"Weekly poll"}]`, time.Minute).Err())
		tick()
		tick()
		var steps, charges int
		check(db.QueryRow(ctx, `SELECT (SELECT count(*) FROM automation_run_steps WHERE run_id=r.id AND status='succeeded'),
		(SELECT count(*) FROM usage_events WHERE source_id=r.id::text) FROM automation_runs r WHERE trigger_type='scheduled' AND status='succeeded' AND attempt=2`).Scan(&steps, &charges))
		if sends.Load() != 6 || steps != 2 || charges != 1 {
			t.Fatalf("sends=%d steps=%d charges=%d", sends.Load(), steps, charges)
		}
	})
	t.Run("lost receipt is quarantined", func(t *testing.T) {
		exec("UPDATE rule_schedule_state SET last_run=now()-interval '2 hours'")
		probe := skills.NewRuleEngine(db, rdb, tb)
		called := 0
		probe.SendSkill = func(string, *telebot.Chat, string, map[string]any) error { called++; return context.DeadlineExceeded }
		for n := 0; n < 2; n++ {
			probe.TickScheduledRules(ctx, bot, func(_, _, msg string) { t.Error(msg) })
		}
		var unknown int
		if err := db.QueryRow(ctx, "SELECT count(*) FROM automation_runs WHERE status='failed' AND error='delivery_unknown'").Scan(&unknown); err != nil || unknown != 1 || called != 1 {
			t.Fatalf("unknown=%d calls=%d err=%v", unknown, called, err)
		}
	})
	t.Run("crash after an unknown receipt never replays automatically", func(t *testing.T) {
		exec(`UPDATE automation_runs SET status='running',finished_at=NULL,error=NULL,touched_at=now()-interval '11 minutes'
		WHERE error='delivery_unknown'`)
		before := sends.Load()
		engine.TickScheduledRules(ctx, bot, func(_, _, msg string) { t.Error(msg) })
		var unknown int
		check(db.QueryRow(ctx, `SELECT count(*) FROM automation_runs WHERE status='failed' AND error='delivery_unknown' AND finished_at IS NOT NULL`).Scan(&unknown))
		if sends.Load() != before || unknown != 1 {
			t.Fatal("crash replayed an uncertain delivery")
		}
	})
	t.Run("concurrent schedule ticks claim one time slot", func(t *testing.T) {
		exec("UPDATE rule_schedule_state SET last_run=now()-interval '2 hours'")
		before := sends.Load()
		done := make(chan struct{}, 12)
		for n := 0; n < cap(done); n++ {
			go func() {
				engine.TickScheduledRules(ctx, bot, func(_, _, msg string) { t.Error(msg) })
				done <- struct{}{}
			}()
		}
		for n := 0; n < cap(done); n++ {
			<-done
		}
		if sends.Load()-before != 2 {
			t.Fatalf("two steps sent %d times", sends.Load()-before)
		}
	})
	t.Run("superseded run stops before its next side effect", func(t *testing.T) {
		exec("UPDATE rule_schedule_state SET last_run=now()-interval '2 hours'")
		probe := skills.NewRuleEngine(db, rdb, tb)
		calls := 0
		probe.SendSkill = func(string, *telebot.Chat, string, map[string]any) error {
			calls++
			exec("UPDATE rules SET published_version=2,updated_at=now() WHERE name='daily'")
			return nil
		}
		probe.TickScheduledRules(ctx, bot, func(_, _, msg string) { t.Error(msg) })
		if calls != 1 {
			t.Fatalf("sent %d actions after version changed", calls)
		}
	})
	t.Run("recover pre-send crash with a bounded attempt budget", func(t *testing.T) {
		exec(`INSERT INTO automation_runs(tenant_id,rule_id,version,bot_id,chat_id,trigger_type,status,attempt,due_at,touched_at)
		 SELECT tenant_id,id,published_version,bot_id,chat_id,'scheduled','running',n,now()-n*interval '1 hour',now()-interval '11 minutes'
		 FROM rules CROSS JOIN unnest(ARRAY[1,5]) n WHERE name='daily'`)
		before := sends.Load()
		engine.TickScheduledRules(ctx, bot, func(_, _, msg string) { t.Error(msg) })
		var dead int
		check(db.QueryRow(ctx, `SELECT count(*) FROM automation_runs WHERE status='dead' AND attempt=5 AND finished_at IS NOT NULL`).Scan(&dead))
		if dead != 1 || sends.Load()-before != 2 {
			t.Fatalf("dead=%d, sends=%d", dead, sends.Load()-before)
		}
	})
	t.Run("last quota shared between workers", func(t *testing.T) {
		exec(`UPDATE plan_features SET feature_value=(SELECT (count(*)+1)::text FROM usage_events WHERE tenant_id=$1 AND metric='automation_execution') WHERE plan='pro' AND feature_key='monthly_executions'`, tenant)
		results := make(chan string, 12)
		for i := 0; i < cap(results); i++ {
			go func() { results <- strings.Join(engine.ExecuteScheduled(ctx, rule), ";") }()
		}
		ok := 0
		for i := 0; i < cap(results); i++ {
			r := <-results
			if strings.Contains(r, "✅") {
				ok++
			} else if r != "quota exceeded" {
				t.Error(r)
			}
		}
		if ok != 1 {
			t.Fatalf("executions allowed: %d", ok)
		}
	})
	t.Run("concurrent delivery of one skill event is idempotent", func(t *testing.T) {
		exec("UPDATE rules SET enabled=false WHERE id=$1", rule.ID)
		exec(`INSERT INTO rules(tenant_id,bot_id,chat_id,name,trigger,actions) VALUES($1,$2,-123,'parallel event','{"type":"skill.rules.accepted"}','[{"type":"send_to_chat","config":{"text":"parallel event"}}]')`, tenant, bot)
		exec("UPDATE plan_features SET feature_value='-1' WHERE plan='pro' AND feature_key='monthly_executions'")
		event := skillEvent
		event.EventID += ":parallel"
		before := sends.Load()
		done := make(chan error, 12)
		for range cap(done) {
			go func() { done <- inst.ProcessSkillEvent(ctx, event) }()
		}
		for range cap(done) {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
		var count int
		check(db.QueryRow(ctx, "SELECT count(*) FROM automation_runs WHERE source_event_id=$1", event.EventID).Scan(&count))
		if sends.Load()-before != 1 || count != 1 {
			t.Fatalf("one event ran more than once: messages=%d runs=%d", sends.Load()-before, count)
		}
	})
	t.Run("paid commerce event resolves safe order templates once", func(t *testing.T) {
		exec(`INSERT INTO skill_instances(bot_id,chat_id,skill_id,enabled,config) VALUES($1,-123,'commerce',true,'{}') ON CONFLICT(bot_id,chat_id,skill_id) DO UPDATE SET enabled=true`, bot)
		exec(`INSERT INTO rules(tenant_id,bot_id,chat_id,name,trigger,actions) VALUES($1,$2,-123,'paid order','{"type":"skill.commerce.paid"}','[{"type":"reply","config":{"text":"{{event.order_number}} · {{event.product_name}} · {{event.amount}} {{event.currency}} · {{event.username}}"}}]')`, tenant, bot)
		event := SkillEvent{BotID: bot, EventID: "commerce:paid:order-42", Trigger: "skill.commerce.paid", ChatID: chat, Actor: telebot.User{ID: 42, Username: "alice"}, Values: map[string]interface{}{"order_number": "TBH-ORDER-42", "product_name": "fixture product", "amount": "5.00", "currency": "USD"}}
		before := sends.Load()
		check(inst.ProcessSkillEvent(ctx, event))
		check(inst.ProcessSkillEvent(ctx, event))
		var runs int
		check(db.QueryRow(ctx, "SELECT count(*) FROM automation_runs WHERE source_event_id=$1", event.EventID).Scan(&runs))
		if sends.Load()-before != 1 || runs != 1 {
			t.Fatalf("event replay was not deduplicated: sends=%d runs=%d", sends.Load()-before, runs)
		}
		event.EventID += ":old"
		exec(`INSERT INTO automation_runs(tenant_id,rule_id,version,bot_id,chat_id,trigger_type,status,error,source_event_id)
		 SELECT tenant_id,id,1,bot_id,chat_id,'skill.commerce.paid','failed','action_failed',$1 FROM rules WHERE name='paid order'`, event.EventID)
		exec("UPDATE rules SET published_version=2 WHERE name='paid order'")
		check(inst.ProcessSkillEvent(ctx, event))
		if sends.Load()-before != 1 {
			t.Fatal("stale event replayed on a different version")
		}
	})
}
