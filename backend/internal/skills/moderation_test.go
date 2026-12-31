package skills

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

func testRedis(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not configured")
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { rdb.Close() })
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Fatal(err)
	}
	return rdb
}

func TestCaptchaPassKeepsSessionWhenFollowUpCannotBeQueued(t *testing.T) {
	rdb := testRedis(t)
	botID := strconv.FormatInt(time.Now().UnixNano(), 36)
	chat := &telebot.Chat{ID: -82001, Type: telebot.ChatSuperGroup, Title: "fixture"}
	user := &telebot.User{ID: 82002}
	key := captchaKey(botID, chat.ID, user.ID)
	defer rdb.Del(context.Background(), key)
	session := captchaSession{Mode: "text", MessageID: 0, WelcomeSkillEnabled: true}
	d := joinDeadline{Chat: chat.ID, User: user.ID, CaptchaMessage: session.MessageID}
	if err := (&Captcha{}).saveSession(rdb, botID, d, session, 60); err != nil {
		t.Fatal(err)
	}
	ctx := SkillContext{BotID: botID, ChatID: chat.ID, Redis: rdb, Config: map[string]interface{}{"welcome_after": false}, Logger: func(string, string, string) {}}
	var attempts int
	ctx.EmitRequired = func(string, *telebot.User) error {
		attempts++
		if attempts == 1 {
			return errors.New("queue unavailable")
		}
		return nil
	}
	if err := (&Captcha{}).passCaptcha(ctx, chat, user, key, session); err == nil {
		t.Fatal("expected follow-up enqueue failure")
	}
	if exists, err := rdb.Exists(context.Background(), key).Result(); err != nil || exists != 1 {
		t.Fatalf("failed enqueue consumed the verification session: exists=%d err=%v", exists, err)
	}
	if err := (&Captcha{}).passCaptcha(ctx, chat, user, key, session); err != nil {
		t.Fatalf("retry after queue recovery: %v", err)
	}
	if exists, err := rdb.Exists(context.Background(), key).Result(); err != nil || exists != 0 {
		t.Fatalf("successful enqueue did not consume the session: exists=%d err=%v", exists, err)
	}
}

func TestAITriggerAndHistory(t *testing.T) {
	for _, tt := range []struct{ text, want string }{{"@other hello", ""}, {"@mybot hello", "hello"}, {"/ai hello", "hello"}, {"/ai@MyBot hi", "hi"}, {"/ai@other hi", ""}, {"/ai_prompt example", ""}} {
		msg := &telebot.Message{Text: tt.text, Sender: &telebot.User{ID: 12}, Entities: []telebot.MessageEntity{{Type: telebot.EntityMention, Length: 6}}}
		if got := aiQuestion(msg, "mybot"); got != tt.want {
			t.Errorf("%s: got %q", tt.text, got)
		}
	}
	ctx := SkillContext{BotID: "abc", ChatID: -1}
	if aiHistoryKey(ctx, 1) == aiHistoryKey(ctx, 2) {
		t.Fatal("members share history")
	}
	b, err := json.Marshal(chatCompletionRequest{Temperature: 0})
	var data map[string]any
	if err != nil || json.Unmarshal(b, &data) != nil || data["temperature"] != float64(0) {
		t.Fatal("zero temperature omitted")
	}
}

func TestHeatmapUsesConfiguredHours(t *testing.T) {
	db := testRedis(t)
	ctx := context.Background()
	prefix := "fixture:" + strconv.FormatInt(time.Now().UnixNano(), 36)
	yesterday := prefix + ":hours:day:2026-06-01"
	today := prefix + ":hours:day:2026-06-02"
	defer db.Del(ctx, yesterday, today)
	db.ZAdd(ctx, yesterday, redis.Z{Score: 2, Member: "23"}, redis.Z{Score: 7, Member: "0"})
	db.ZAdd(ctx, today, redis.Z{Score: 3, Member: "0"})
	for _, tt := range []struct {
		hours             int
		midnight, evening float64
	}{{1, 3, 0}, {2, 3, 2}, {24, 3, 2}, {25, 10, 2}} {
		got, err := heatmap(ctx, db, prefix, time.Date(2026, 6, 2, 0, 10, 0, 0, time.UTC), tt.hours)
		if err != nil || got[0] != tt.midnight || got[23] != tt.evening {
			t.Fatalf("%d: %v, %v", tt.hours, got, err)
		}
	}
}

func TestConcurrentWarningsAndRemoval(t *testing.T) {
	db := testRedis(t)
	ctx := SkillContext{BotID: strconv.FormatInt(time.Now().UnixNano(), 36), ChatID: -42, Redis: db}
	defer db.Del(context.Background(), warnHashKey(ctx.BotID, ctx.ChatID))
	s := &WarnSystem{}
	done := make(chan error, 32)
	for range 32 {
		go func() { _, _, err := s.addWarn(ctx, 9, "test"); done <- err }()
	}
	for range 32 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if rec := s.getWarnRecord(ctx, 9); rec.Count != 32 || len(rec.Reasons) != 32 {
		t.Fatalf("lost updates: %d", rec.Count)
	}
	for range 32 {
		go func() { _, err := s.removeWarn(ctx, 9); done <- err }()
	}
	for range 32 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if rec := s.getWarnRecord(ctx, 9); rec.Count != 0 || len(rec.Reasons) != 0 {
		t.Fatalf("lost removals: %d", rec.Count)
	}
}

func TestPendingCaptchaGatesCommandsAndButtons(t *testing.T) {
	db := testRedis(t)
	bot := strconv.FormatInt(time.Now().UnixNano(), 36)
	key := captchaKey(bot, -1, 9)
	defer db.Del(context.Background(), key, "join:deadlines:"+bot)
	if err := (&Captcha{}).saveSession(db, bot, joinDeadline{Chat: -1, User: 9, CaptchaMessage: 7}, captchaSession{Mode: "text", MessageID: 7}, 30); err != nil {
		t.Fatal(err)
	}
	msg := &telebot.Message{Chat: &telebot.Chat{ID: -1}, Sender: &telebot.User{ID: 9}, Text: "/buy item"}
	for _, data := range []string{"", "studio:main:buy", "menu_cmd:buy", "lottery_join", "captcha_verify", "rules_accept:x"} {
		u := telebot.Update{Message: msg}
		if data != "" {
			u = telebot.Update{Callback: &telebot.Callback{Data: data, Sender: msg.Sender, Message: msg}}
		}
		want := data != "captcha_verify" && data != "rules_accept:x"
		if got, e := PendingCaptcha(db, bot, u); e != nil || got != want {
			t.Errorf("%s: %v %v", data, got, e)
		}
	}
}

func TestWarnNotificationPreference(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}))
	defer srv.Close()
	bot, err := telebot.NewBot(telebot.Settings{URL: srv.URL, Token: "test", Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		ctx := SkillContext{Bot: bot, Config: map[string]any{"notify_user": enabled}}
		(&WarnSystem{}).notify(ctx, &telebot.Chat{ID: -1}, &telebot.User{ID: 1}, "fixture")
		want := int32(1)
		if enabled {
			want++
		}
		if calls.Swap(0) != want {
			t.Fatalf("notify_user=%t was ignored", enabled)
		}
	}
}

func TestRestartRecoversOnlyOutstandingChallenges(t *testing.T) {
	db := testRedis(t)
	bot := strconv.FormatInt(time.Now().UnixNano(), 36)
	c := context.Background()
	var kicks atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bottest/unbanChatMember" {
			kicks.Add(1)
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	defer srv.Close()
	tb, err := telebot.NewBot(telebot.Settings{URL: srv.URL, Token: "test", Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	index := "join:deadlines:" + bot
	defer db.Del(c, index)
	for _, id := range []int64{1, 2, 3, 4} {
		d := joinDeadline{Chat: -1, User: id, RulesToken: "initial"}
		key := rulesPendingKey(bot, -1, id)
		defer db.Del(c, key)
		if err := d.save(db, bot, key, d.RulesToken, -time.Second); err != nil {
			t.Fatal(err)
		}
		if id == 2 {
			db.Del(c, key)
		}
		if id == 3 {
			db.Set(c, key, "rejoined", time.Minute)
		}
	}
	d := joinDeadline{Chat: -1, User: 5, CaptchaMessage: 55}
	if err := (&Captcha{}).saveSession(db, bot, d, captchaSession{MessageID: 55}, -1); err != nil {
		t.Fatal(err)
	}
	ctx := SkillContext{Redis: db, Bot: tb, BotID: bot, Logger: func(string, string, string) {}, LiveConfig: func(skill string, chat int64) (map[string]any, bool) {
		return map[string]any{"force_accept": true}, true
	}}
	recoverJoinDeadlines(ctx)
	recoverJoinDeadlines(ctx)
	if kicks.Load() != 3 || db.ZCard(c, index).Val() != 0 || db.Get(c, rulesPendingKey(bot, -1, 3)).Val() != "rejoined" {
		t.Fatalf("invalid recovery: kicks=%d", kicks.Load())
	}
}

func TestJoinDeadlineRetriesTelegramFailure(t *testing.T) {
	db := testRedis(t)
	c := context.Background()
	bot := strconv.FormatInt(time.Now().UnixNano(), 36)
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bottest/unbanChatMember" && attempts.Add(1) <= 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	defer srv.Close()
	tb, err := telebot.NewBot(telebot.Settings{URL: srv.URL, Token: "test", Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx := SkillContext{Redis: db, Bot: tb, BotID: bot, Logger: func(string, string, string) {}, LiveConfig: func(string, int64) (map[string]any, bool) {
		return map[string]any{"force_accept": true}, true
	}}
	index := "join:deadlines:" + bot
	defer db.Del(c, index, rulesPendingKey(bot, -1, 1), captchaKey(bot, -1, 2))
	d := joinDeadline{Chat: -1, User: 1, RulesToken: "timeout"}
	if err := d.save(db, bot, rulesPendingKey(bot, -1, 1), d.RulesToken, -time.Second); err != nil {
		t.Fatal(err)
	}
	d = joinDeadline{Chat: -1, User: 2, CaptchaMessage: 42}
	if err := (&Captcha{}).saveSession(db, bot, d, captchaSession{MessageID: 42}, -1); err != nil {
		t.Fatal(err)
	}
	for idx, pending := range []int64{2, 0, 0} {
		recoverJoinDeadlines(ctx)
		if got := db.ZCard(c, index).Val(); got != pending {
			t.Fatalf("recovery %d pending=%d want %d", idx, got, pending)
		}
	}
	if attempts.Load() != 4 {
		t.Fatalf("expected both penalties to retry once: attempts=%d", attempts.Load())
	}
}

func TestCaptchaClaimSingleWinner(t *testing.T) {
	db := testRedis(t)
	bot := strconv.FormatInt(time.Now().UnixNano(), 36)
	key := captchaKey(bot, -1, 15)
	defer db.Del(context.Background(), key, "join:deadlines:"+bot)
	if err := (&Captcha{}).saveSession(db, bot, joinDeadline{Chat: -1, User: 15, CaptchaMessage: 42}, captchaSession{MessageID: 42, Attempts: 3}, 30); err != nil {
		t.Fatal(err)
	}
	if ttl := db.TTL(context.Background(), key).Val(); ttl <= 30*time.Second {
		t.Fatal("key expires before timeout handler")
	}
	for _, tc := range []struct {
		id     int
		finish bool
		want   int
	}{{41, true, -1}, {42, false, 2}, {42, false, 1}} {
		if n, err := captchaAttempt(db, key, tc.id, tc.finish); err != nil || n != tc.want {
			t.Fatalf("claim %d: %d, %v", tc.id, n, err)
		}
	}
	results := make(chan int, 10)
	for i := range 10 {
		go func() {
			n, err := captchaAttempt(db, key, 42, i%2 == 0)
			if err != nil {
				t.Error(err)
			}
			results <- n
		}()
	}
	wins := 0
	for range 10 {
		if <-results == 0 {
			wins++
		}
	}
	if wins != 1 || IsCaptchaCallback("lottery_join") || IsCaptchaCallback("rules_accept:123") {
		t.Fatalf("captcha claims=%d", wins)
	}
}

func TestRepeatCountsDistinctMessages(t *testing.T) {
	rdb := testRedis(t)
	bot := strconv.FormatInt(time.Now().UnixNano(), 36)
	s := AntiSpam{}
	msg := &telebot.Message{Chat: &telebot.Chat{ID: -42}, Sender: &telebot.User{ID: 5}}
	for _, tt := range []struct {
		id   int
		text string
		want bool
	}{
		{1, "same", false}, {1, "same", false}, {2, "different", false}, {3, "same", false}, {4, "same", true}, {4, "same", false},
	} {
		msg.ID, msg.Text = tt.id, tt.text
		if got := s.checkRepeat(rdb, bot, msg, 3, 10); got != tt.want {
			t.Errorf("message %d: got %v", tt.id, got)
		}
	}
}
