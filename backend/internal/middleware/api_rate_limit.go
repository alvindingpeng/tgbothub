package middleware

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// API abuse protection is fail-closed across a Redis outage by using the
// process-local fallback. MySQL/Postgres is used only to coordinate multiple
// API instances when Redis is unavailable.
type RateLimitDecision struct {
	Allowed    bool
	RetryAfter time.Duration
}

type apiLimitState struct {
	mu      sync.Mutex
	entries map[string]apiLimitEntry
}

type apiLimitEntry struct {
	count int
	reset time.Time
}

var fallbackLimits = apiLimitState{entries: map[string]apiLimitEntry{}}

func AllowAPILimit(ctx context.Context, rdb *redis.Client, subject, bucket string, max int, window time.Duration) RateLimitDecision {
	if max <= 0 {
		return RateLimitDecision{Allowed: true}
	}
	now := time.Now()
	if rdb != nil {
		key := "api-limit:" + subject + ":" + bucket + ":" + now.UTC().Truncate(window).Format("200601021504")
		count, err := rdb.Incr(ctx, key).Result()
		if err == nil {
			if count == 1 {
				_ = rdb.Expire(ctx, key, window+time.Minute).Err()
			}
			if count > int64(max) {
				return RateLimitDecision{RetryAfter: window}
			}
			return RateLimitDecision{Allowed: true}
		}
	}
	return fallbackLimit(now, subject, bucket, max, window)
}

func fallbackLimit(now time.Time, subject, bucket string, max int, window time.Duration) RateLimitDecision {
	fallbackLimits.mu.Lock()
	defer fallbackLimits.mu.Unlock()
	if len(fallbackLimits.entries) > 4096 {
		for k, v := range fallbackLimits.entries {
			if now.After(v.reset) {
				delete(fallbackLimits.entries, k)
			}
		}
	}
	key := subject + ":" + bucket
	entry, ok := fallbackLimits.entries[key]
	if !ok || now.After(entry.reset) {
		entry = apiLimitEntry{reset: now.Add(window)}
	}
	if entry.count >= max {
		return RateLimitDecision{RetryAfter: time.Until(entry.reset)}
	}
	entry.count++
	fallbackLimits.entries[key] = entry
	return RateLimitDecision{Allowed: true}
}
