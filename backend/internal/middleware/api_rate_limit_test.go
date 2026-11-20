package middleware

import (
	"context"
	"testing"
	"time"
)

func TestFallbackAPILimitFailsClosed(t *testing.T) {
	fallbackLimits.entries = map[string]apiLimitEntry{}
	now := time.Now()
	for i := 0; i < 2; i++ {
		if !fallbackLimit(now, "tenant:test", "write", 2, time.Minute).Allowed {
			t.Fatalf("request %d unexpectedly denied", i)
		}
	}
	if fallbackLimit(now, "tenant:test", "write", 2, time.Minute).Allowed {
		t.Fatal("rate limit allowed one request over quota")
	}
}

func TestAllowAPILimitFallsBackWithoutRedis(t *testing.T) {
	fallbackLimits.entries = map[string]apiLimitEntry{}
	decision := AllowAPILimit(context.Background(), nil, "tenant:test", "read", 1, time.Minute)
	if !decision.Allowed {
		t.Fatal("first request with no Redis should be allowed")
	}
	if AllowAPILimit(context.Background(), nil, "tenant:test", "read", 1, time.Minute).Allowed {
		t.Fatal("second request with no Redis was not rate limited")
	}
}
