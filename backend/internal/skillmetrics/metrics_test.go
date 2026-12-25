package skillmetrics

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestWorkerAggregation(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR not configured")
	}
	db := redis.NewClient(&redis.Options{Addr: addr})
	defer db.Close()
	ctx := context.Background()
	key := "test:skillmetrics:" + strconv.FormatInt(time.Now().UnixNano(), 36)
	defer db.Del(ctx, key)
	for i, d := range []time.Duration{time.Millisecond, time.Second, 61 * time.Second} {
		Observe("weather", "command", d, i == 1)
		if err := flush(ctx, db, key, pending); err != nil {
			t.Fatal(err)
		}
		pending = map[string]int64{}
	}
	vals, err := db.HGetAll(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	render(&b, vals)
	for _, s := range []string{
		`tbh_skill_invocations_total{skill="weather",kind="command"} 3`,
		`tbh_skill_errors_total{skill="weather",kind="command"} 1`,
		`le="0.05"} 1`, `le="1"} 2`, `le="60"} 2`, `le="+Inf"} 3`,
		`tbh_skill_duration_seconds_sum{skill="weather",kind="command"} 62.001000`,
	} {
		if !strings.Contains(b.String(), s) {
			t.Errorf("missing %s in %s", s, b.String())
		}
	}
}
