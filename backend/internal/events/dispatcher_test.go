package events

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWebhookDeliveryFencingAndRetryLimit(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "webhook_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	_, err = db.Exec(ctx, `CREATE TABLE event_subscriptions (
		id UUID PRIMARY KEY,tenant_id UUID NOT NULL,bot_id UUID,url TEXT NOT NULL,secret TEXT NOT NULL DEFAULT '',events TEXT[] NOT NULL,
		enabled BOOLEAN NOT NULL DEFAULT TRUE,fail_count INT NOT NULL DEFAULT 0,last_pushed_at TIMESTAMPTZ,last_error TEXT NOT NULL DEFAULT '',updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
		`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `CREATE TABLE webhook_deliveries (
		id UUID PRIMARY KEY,tenant_id UUID NOT NULL,subscription_id UUID NOT NULL REFERENCES event_subscriptions(id),payload JSONB NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',attempts INT NOT NULL DEFAULT 0,max_attempts INT NOT NULL DEFAULT 8,
		available_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),locked_at TIMESTAMPTZ,lease_token BIGINT NOT NULL DEFAULT 0,
		last_error TEXT,created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`)
	if err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	var requests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch requests.Add(1) {
		case 1:
			close(started)
			<-release
			http.Error(w, "late failure", http.StatusInternalServerError)
		case 2:
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "retry failure", http.StatusInternalServerError)
		}
	}))
	defer target.Close()
	subID, tenantID, deliveryID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO event_subscriptions(id,tenant_id,url,events) VALUES($1,$2,$3,ARRAY['test'])`, subID, tenantID, target.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO webhook_deliveries(id,tenant_id,subscription_id,payload) VALUES($1,$2,$3,'{}')`, deliveryID, tenantID, subID); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); deliverOne(ctx, db) }()
	<-started
	if _, err := db.Exec(ctx, `UPDATE webhook_deliveries SET locked_at=NOW()-INTERVAL '3 minutes' WHERE id=$1`, deliveryID); err != nil {
		t.Fatal(err)
	}
	deliverOne(ctx, db)
	close(release)
	<-done
	var status, lastError string
	if err := db.QueryRow(ctx, `SELECT status,COALESCE(last_error,'') FROM webhook_deliveries WHERE id=$1`, deliveryID).Scan(&status, &lastError); err != nil {
		t.Fatal(err)
	}
	if status != "succeeded" || lastError != "" {
		t.Fatalf("stale attempt overwrote latest webhook result: status=%q last_error=%q requests=%d", status, lastError, requests.Load())
	}
	var failCount int
	if err := db.QueryRow(ctx, `SELECT fail_count FROM event_subscriptions WHERE id=$1`, subID).Scan(&failCount); err != nil {
		t.Fatal(err)
	}
	if failCount != 0 {
		t.Fatalf("stale failed attempt changed subscription fail_count to %d", failCount)
	}
	if _, err := db.Exec(ctx, `UPDATE webhook_deliveries SET status='pending',attempts=0,max_attempts=2,available_at=NOW(),last_error='' WHERE id=$1`, deliveryID); err != nil {
		t.Fatal(err)
	}
	deliverOne(ctx, db)
	if _, err := db.Exec(ctx, `UPDATE webhook_deliveries SET available_at=NOW() WHERE id=$1`, deliveryID); err != nil {
		t.Fatal(err)
	}
	deliverOne(ctx, db)
	var attempts int
	if err := db.QueryRow(ctx, `SELECT status,attempts FROM webhook_deliveries WHERE id=$1`, deliveryID).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "dead" || attempts != 2 {
		t.Fatalf("retry limit not enforced: status=%q attempts=%d", status, attempts)
	}
	if _, err := db.Exec(ctx, `UPDATE webhook_deliveries SET status='running',locked_at=NOW()-INTERVAL '3 minutes',lease_token = lease_token + 1 WHERE id=$1`, deliveryID); err != nil {
		t.Fatal(err)
	}
	requestsBeforeRecovery := requests.Load()
	deliverOne(ctx, db)
	if err := db.QueryRow(ctx, `SELECT status,attempts FROM webhook_deliveries WHERE id=$1`, deliveryID).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "dead" || attempts != 2 || requests.Load() != requestsBeforeRecovery {
		t.Fatalf("expired final attempt was retried: status=%q attempts=%d requests=%d before=%d", status, attempts, requests.Load(), requestsBeforeRecovery)
	}
}
