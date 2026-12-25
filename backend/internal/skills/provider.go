package skills

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/telegrambothub/backend/internal/skillmetrics"
)

const maxProviderBody = 4 << 20

var errCircuitOpen = errors.New("外部服务暂不可用，请稍后重试")

// One worker per bot. Keep outages scoped to a skill and provider, not other bots.
type providerCircuit struct {
	failures int
	until    time.Time
}

var providers = struct {
	sync.Mutex
	states map[string]providerCircuit
}{states: make(map[string]providerCircuit)}

func allowProvider(key string, now time.Time) bool {
	providers.Lock()
	defer providers.Unlock()
	state := providers.states[key]
	if now.Before(state.until) {
		return false
	}
	if !state.until.IsZero() {
		// Permit one probe after the cooldown.
		state.until = now.Add(90 * time.Second)
		providers.states[key] = state
	}
	return true
}

func recordProvider(key string, failed bool, now time.Time) {
	providers.Lock()
	defer providers.Unlock()
	if !failed {
		delete(providers.states, key)
		return
	}
	state, ok := providers.states[key]
	if !ok && len(providers.states) >= 512 {
		for k, v := range providers.states {
			if !now.Before(v.until) {
				delete(providers.states, k)
			}
		}
		if len(providers.states) >= 512 {
			return
		}
	}
	state.failures++
	if state.failures >= 3 {
		state.until = now.Add(30 * time.Second)
	}
	providers.states[key] = state
}

func providerRequest(skill string, req *http.Request, timeout time.Duration) (result []byte, err error) {
	start := time.Now()
	defer func() { skillmetrics.Observe(skill, "provider", time.Since(start), err != nil) }()
	if req.Header.Get("Authorization") != "" && !credentialEndpoint(req.URL) {
		return nil, errors.New("不支持的凭据服务地址")
	}
	key := skill + ":" + req.URL.Host
	if !allowProvider(key, time.Now()) {
		return nil, errCircuitOpen
	}
	ctx, cancel := context.WithTimeout(req.Context(), timeout)
	defer cancel()
	client := http.DefaultClient
	if req.Method != http.MethodGet {
		client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	// Retry only transient read-only failures, within the original deadline.
	for attempt := 0; ; attempt++ {
		body, retry, err := providerAttempt(client, req.WithContext(ctx))
		if !retry || req.Method != http.MethodGet || attempt > 0 || ctx.Err() != nil {
			if req.Context().Err() == nil {
				recordProvider(key, retry, time.Now())
			}
			return body, err
		}
		select {
		case <-ctx.Done():
			if req.Context().Err() == nil {
				recordProvider(key, true, time.Now())
			}
			return nil, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func providerAttempt(client *http.Client, req *http.Request) ([]byte, bool, error) {
	resp, err := client.Do(req)
	if err != nil {
		return nil, true, errors.New("外部服务请求失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode >= 500 && resp.Header.Get("Retry-After") == "", fmt.Errorf("外部服务返回 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxProviderBody+1))
	if err != nil {
		return nil, true, errors.New("读取外部服务响应失败")
	}
	if len(data) > maxProviderBody {
		return nil, false, errors.New("外部服务响应过大")
	}
	return data, false, nil
}
