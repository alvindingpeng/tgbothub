package skills

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRulesConfirmationClaimsOnlyPendingJoin(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to a test Redis instance")
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	bot := strconv.FormatInt(time.Now().UnixNano(), 36)
	key := rulesPendingKey(bot, -100, 42)
	otherBot := rulesPendingKey(bot+"-other", -100, 42)
	if err := rdb.Set(ctx, key, "current-join", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	claim := func(key, token string, want int) {
		t.Helper()
		got, err := rdb.Eval(ctx, claimRulesPending, []string{key}, token).Int()
		if err != nil || got != want {
			t.Fatalf("claim = %d, %v; want %d", got, err, want)
		}
	}
	claim(otherBot, "current-join", 0)
	claim(key, "previous-join", 0)
	claim(key, "current-join", 1) // Confirmation wins.
	claim(key, "current-join", 0) // Timeout must not punish after confirmation.
}
