// Package skillmetrics batches anonymous worker counters across all nodes.
package skillmetrics

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const redisKey = "tbh:metrics:skills:v1"

var bounds = [...]time.Duration{50 * time.Millisecond, 250 * time.Millisecond, time.Second, 5 * time.Second, 15 * time.Second, 60 * time.Second}
var mu sync.Mutex
var pending = map[string]int64{}

func Observe(id, kind string, elapsed time.Duration, failed bool) {
	// id and kind are registry IDs and fixed entry points, never Telegram input.
	prefix := id + ":" + kind + ":"
	mu.Lock()
	defer mu.Unlock()
	pending[prefix+"count"]++
	if failed {
		pending[prefix+"errors"]++
	}
	pending[prefix+"us"] += elapsed.Microseconds()
	for i, d := range bounds {
		if elapsed <= d {
			pending[prefix+strconv.Itoa(i)]++
			break
		}
	}
}

func Flush(db *redis.Client) {
	if db == nil {
		return
	}
	mu.Lock()
	batch := pending
	pending = map[string]int64{}
	mu.Unlock()
	if len(batch) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// Best effort only. Never replay an ambiguous increment after a timeout.
	if err := flush(ctx, db, redisKey, batch); err != nil {
		log.Print("skill metrics unavailable")
	}
}

func flush(ctx context.Context, db *redis.Client, key string, batch map[string]int64) error {
	p := db.TxPipeline()
	for field, v := range batch {
		p.HIncrBy(ctx, key, field, v)
	}
	_, err := p.Exec(ctx)
	return err
}

func Write(ctx context.Context, b *strings.Builder, db *redis.Client) {
	if db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	values, err := db.HGetAll(ctx, redisKey).Result()
	if err != nil {
		b.WriteString("tbh_skill_metrics_up 0\n")
		return
	}
	b.WriteString("tbh_skill_metrics_up 1\n")
	render(b, values)
}

func render(b *strings.Builder, values map[string]string) {
	b.WriteString("# TYPE tbh_skill_duration_seconds histogram\n")
	for field := range values {
		prefix, ok := strings.CutSuffix(field, "count")
		if !ok {
			continue
		}
		parts := strings.Split(prefix, ":")
		if len(parts) != 3 || parts[2] != "" {
			continue
		}
		labels := fmt.Sprintf("skill=%q,kind=%q", parts[0], parts[1])
		get := func(f string) uint64 { n, _ := strconv.ParseUint(values[prefix+f], 10, 64); return n }
		count := get("count")
		fmt.Fprintf(b, "tbh_skill_invocations_total{%s} %d\ntbh_skill_errors_total{%s} %d\n", labels, count, labels, get("errors"))
		var cumulative uint64
		for i, d := range bounds {
			cumulative += get(strconv.Itoa(i))
			fmt.Fprintf(b, "tbh_skill_duration_seconds_bucket{%s,le=\"%g\"} %d\n", labels, d.Seconds(), cumulative)
		}
		fmt.Fprintf(b, "tbh_skill_duration_seconds_bucket{%s,le=\"+Inf\"} %d\ntbh_skill_duration_seconds_sum{%s} %.6f\ntbh_skill_duration_seconds_count{%s} %d\n", labels, count, labels, float64(get("us"))/1e6, labels, count)
	}
}
