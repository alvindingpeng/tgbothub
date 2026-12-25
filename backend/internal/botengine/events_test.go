package botengine

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

func TestStudioScopeHonorsExplicitRestrictions(t *testing.T) {
	msg := &telebot.Message{Chat: &telebot.Chat{Type: telebot.ChatSuperGroup}, Sender: &telebot.User{ID: 42}}
	for raw, want := range map[string]bool{
		`{}`:                                   true,
		`{"visible":false}`:                    false,
		`{"visible":false,"visibility":"all"}`: false,
		`{"visibility":"unknown"}`:             false,
		`{"visibility":"whitelist","whitelist_user_ids":[42]}`: true,
		`{"visibility":"whitelist","whitelist_user_ids":[12]}`: false,
		`{"chat_types":["private"]}`:                           false,
		`{"chat_types":["supergroup"]}`:                        true,
	} {
		var scope studioCommandScope
		if err := json.Unmarshal([]byte(raw), &scope); err != nil {
			t.Fatal(err)
		}
		if studioCommandAllowed(nil, msg, scope) != want {
			t.Errorf("scope %s: want %t", raw, want)
		}
	}
}

func TestJoinSnapshotIsPerMember(t *testing.T) {
	m := &telebot.Message{UsersJoined: []telebot.User{{ID: 1}, {ID: 2}}}
	m.UserJoined = &m.UsersJoined[0]
	first := joinSnapshot(m)
	m.UserJoined = &m.UsersJoined[1]
	second := joinSnapshot(m)
	if first.UserJoined.ID != 1 || len(first.UsersJoined) != 1 || first.UsersJoined[0].ID != 1 || len(second.UsersJoined) != 1 || second.UsersJoined[0].ID != 2 {
		t.Fatal("join handler reused the entire batch")
	}
}

func TestInstanceEventAdmissionIsBounded(t *testing.T) {
	i := &Instance{ID: "fixture"}
	release := make(chan struct{})
	var done sync.WaitGroup
	for range 32 {
		done.Add(1)
		if !i.startEvent(func() { defer done.Done(); <-release }) {
			t.Fatal("event capacity exhausted early")
		}
	}
	accepted := make(chan bool, 1)
	queued := make(chan struct{})
	go func() { accepted <- i.startEvent(func() { close(queued) }) }()
	select {
	case <-accepted:
		t.Fatal("event admission did not apply backpressure")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	finished := make(chan struct{})
	go func() { done.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("admitted events did not release their capacity")
	}
	select {
	case ok := <-accepted:
		if !ok {
			t.Fatal("queued event was not admitted")
		}
	case <-time.After(time.Second):
		t.Fatal("queued event did not resume")
	}
	select {
	case <-queued:
	case <-time.After(time.Second):
		t.Fatal("queued event did not run")
	}
}

func TestMessageDedupScopesGroupMembers(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("need TEST_REDIS_ADDR")
	}
	db := redis.NewClient(&redis.Options{Addr: addr})
	defer db.Close()
	bot := time.Now().Format("150405.000000000")
	m := &telebot.Message{ID: 45, Chat: &telebot.Chat{ID: -1}}
	for _, user := range []int64{0, 3, 4} {
		if user > 0 {
			m.UserJoined = &telebot.User{ID: user}
		}
		if release, err := claimUpdate(context.Background(), db, bot, telebot.Update{Message: m}); err != nil || release == nil {
			t.Fatalf("first claim: %v", err)
		}
		if release, err := claimUpdate(context.Background(), db, bot, telebot.Update{Message: m}); err != nil || release != nil {
			t.Fatalf("duplicate or missing user=%d", user)
		}
	}
	if release, err := claimUpdate(context.Background(), db, bot+"2", telebot.Update{Message: m}); err != nil || release == nil {
		t.Fatal("other bot was blocked")
	}
}

func TestTelegramCallbackDedup(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not configured")
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()
	key := "telegram:callback:fixture:" + time.Now().Format("150405.000000000")
	defer rdb.Del(context.Background(), key)
	id := strings.TrimPrefix(key, "telegram:callback:fixture:")
	update := telebot.Update{Callback: &telebot.Callback{ID: id}}
	if release, err := claimUpdate(context.Background(), rdb, "fixture", update); release == nil || err != nil {
		t.Fatal("first callback claim failed")
	}
	if release, err := claimUpdate(context.Background(), rdb, "fixture", update); release != nil || err != nil {
		t.Fatal("duplicate callback was admitted")
	}
}

func TestDedupUnavailableIsNotAcknowledged(t *testing.T) {
	db := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	db.Close()
	for _, u := range []telebot.Update{{Message: &telebot.Message{ID: 2, Chat: &telebot.Chat{ID: -1}}}, {Callback: &telebot.Callback{ID: "callback"}}} {
		if release, err := claimUpdate(context.Background(), db, "fixture", u); release != nil || err == nil {
			t.Fatal("dedup failure acknowledged as duplicate")
		}
	}
}

func TestDispatchPanicDoesNotAcknowledgeRetry(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("need TEST_REDIS_ADDR")
	}
	old := database.Redis
	database.Redis = redis.NewClient(&redis.Options{Addr: addr})
	defer func() { database.Redis.Close(); database.Redis = old }()
	inst := &Instance{ID: time.Now().Format("150405.000000000")} // nil Bot forces a panic after admission
	update := telebot.Update{Callback: &telebot.Callback{ID: "retry"}}
	for range 2 {
		if err := inst.Dispatch(update); err == nil || err.Error() != "worker event panic" {
			t.Fatalf("failed dispatch treated as success: %v", err)
		}
	}
}
