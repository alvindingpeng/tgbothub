package skills

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

func TestLotteryConcurrentJoinAndDraw(t *testing.T) {
	db := testRedis(t)
	s := Lottery{}
	ctx := SkillContext{Redis: db, BotID: strconv.FormatInt(time.Now().UnixNano(), 36), ChatID: -1, Config: map[string]any{"max_participants": 12}}
	key := s.redisKey(ctx.BotID, ctx.ChatID)
	bg := context.Background()
	defer db.Del(bg, key, key+":last")
	lot := &lotteryData{ID: "first", MessageID: 10, Prize: "fixture"}
	if err := s.create(ctx, lot); err != nil {
		t.Fatal(err)
	}
	if s.create(ctx, lot) == nil {
		t.Fatal("concurrent create replaced existing round")
	}
	if _, err := s.join(ctx, 9, &telebot.User{ID: 1}); !errors.Is(err, redis.Nil) {
		t.Fatal("stale button accepted")
	}
	results := make(chan error, 24)
	for i := range 24 {
		go func() { _, err := s.join(ctx, 10, &telebot.User{ID: int64(i%12 + 1)}); results <- err }()
	}
	joins := 0
	for range 24 {
		err := <-results
		if err == nil {
			joins++
		} else if !errors.Is(err, errAlreadyJoined) {
			t.Error(err)
		}
	}
	if joins != 12 {
		t.Fatalf("joins=%d", joins)
	}
	if _, err := s.join(ctx, 10, &telebot.User{ID: 99}); !errors.Is(err, errFull) {
		t.Fatal("capacity not enforced")
	}
	if _, err := s.finish(ctx, true, false); !errors.Is(err, redis.Nil) {
		t.Fatal("manual draw fired early")
	}
	if err := s.change(ctx, func(l *lotteryData) (bool, string, error) { l.DrawAt = 1; return false, "", nil }); err != nil {
		t.Fatal(err)
	}
	for i := range 12 {
		go func() { _, err := s.finish(ctx, i%2 == 0, false); results <- err }()
	}
	draws := 0
	for range 12 {
		err := <-results
		if err == nil {
			draws++
		} else if !errors.Is(err, redis.Nil) {
			t.Error(err)
		}
	}
	if draws != 1 || db.TTL(bg, key+":last").Val() <= 0 || db.Exists(bg, key).Val() != 0 {
		t.Fatal("draw not finalized exactly once")
	}
}
