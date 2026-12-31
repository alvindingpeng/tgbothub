package outbox

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "outbox_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, fmt.Sprintf(`CREATE SCHEMA %s`, schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, fmt.Sprintf(`DROP SCHEMA %s CASCADE`, schema))
		admin.Close()
	})
	config, _ := pgxpool.ParseConfig(url)
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	_, err = pool.Exec(ctx, `CREATE TABLE outbox_events(
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id UUID NOT NULL,kind TEXT NOT NULL,
		idempotency_key TEXT NOT NULL UNIQUE,payload JSONB NOT NULL,status TEXT NOT NULL DEFAULT 'pending',
		attempts INT NOT NULL DEFAULT 0,max_attempts INT NOT NULL DEFAULT 8,available_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		locked_at TIMESTAMPTZ,locked_by TEXT,lease_token BIGINT NOT NULL DEFAULT 0,last_error TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestEnqueueIsIdempotent(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err = Enqueue(ctx, tx, uuid.NewString(), "test", "same-key", map[string]int{"value": 1}); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM outbox_events WHERE idempotency_key='same-key'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
}

func TestEnqueueRevivesDeadEventButKeepsSucceededEventIdempotent(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	tenant := uuid.NewString()
	for _, key := range []string{"dead", "succeeded"} {
		_, err := pool.Exec(ctx, `INSERT INTO outbox_events(tenant_id,kind,idempotency_key,payload,status,attempts,last_error)
			VALUES($1,'test',$2,'{}',$3,8,'old failure')`, tenant, key, map[string]string{"dead": "dead", "succeeded": "succeeded"}[key])
		if err != nil {
			t.Fatal(err)
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err = Enqueue(ctx, tx, tenant, "test", key, map[string]int{"value": 2}); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var deadStatus, deadError, succeededStatus string
	var deadAttempts, succeededAttempts int
	if err := pool.QueryRow(ctx, `SELECT status,attempts,last_error FROM outbox_events WHERE idempotency_key='dead'`).Scan(&deadStatus, &deadAttempts, &deadError); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT status,attempts FROM outbox_events WHERE idempotency_key='succeeded'`).Scan(&succeededStatus, &succeededAttempts); err != nil {
		t.Fatal(err)
	}
	if deadStatus != "pending" || deadAttempts != 0 || deadError != "" {
		t.Fatalf("dead event was not cleanly revived: status=%q attempts=%d error=%q", deadStatus, deadAttempts, deadError)
	}
	if succeededStatus != "succeeded" || succeededAttempts != 8 {
		t.Fatalf("successful event was unexpectedly replayed: status=%q attempts=%d", succeededStatus, succeededAttempts)
	}
}

func TestConcurrentDeliveryClaimsOnce(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `INSERT INTO outbox_events(tenant_id,kind,idempotency_key,payload) VALUES($1,'test','once','{}')`, uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	handler := func(context.Context, Event) error { calls.Add(1); return nil }
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); deliverOne(ctx, pool, handler) }()
	}
	wg.Wait()
	if got := calls.Load(); got != 1 {
		t.Fatalf("handler called %d times", got)
	}
}

func TestStaleDeliveryCannotOverwriteCurrentLease(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `INSERT INTO outbox_events(tenant_id,kind,idempotency_key,payload) VALUES($1,'test','fenced','{}')`, uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		deliverOne(ctx, pool, func(context.Context, Event) error {
			close(started)
			<-release
			return fmt.Errorf("late failure")
		})
	}()
	<-started
	if _, err := pool.Exec(ctx, `UPDATE outbox_events SET locked_at=NOW()-INTERVAL '3 minutes' WHERE idempotency_key='fenced'`); err != nil {
		t.Fatal(err)
	}
	deliverOne(ctx, pool, func(context.Context, Event) error { return nil })
	close(release)
	<-firstDone
	var status, lastError string
	if err := pool.QueryRow(ctx, `SELECT status,last_error FROM outbox_events WHERE idempotency_key='fenced'`).Scan(&status, &lastError); err != nil {
		t.Fatal(err)
	}
	if status != "succeeded" || lastError != "" {
		t.Fatalf("stale worker overwrote current lease: status=%q last_error=%q", status, lastError)
	}
}

func TestExpiredDeliveryAtAttemptLimitIsDeadLettered(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `INSERT INTO outbox_events(tenant_id,kind,idempotency_key,payload,status,attempts,max_attempts,locked_at)
		VALUES($1,'test','expired-at-limit','{}','running',2,2,NOW()-INTERVAL '3 minutes')`, uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	deliverOne(ctx, pool, func(context.Context, Event) error {
		calls.Add(1)
		return nil
	})
	var status string
	var attempts int
	if err := pool.QueryRow(ctx, `SELECT status,attempts FROM outbox_events WHERE idempotency_key='expired-at-limit'`).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "dead" || attempts != 2 || calls.Load() != 0 {
		t.Fatalf("expired final attempt was retried: status=%q attempts=%d handler_calls=%d", status, attempts, calls.Load())
	}
}
