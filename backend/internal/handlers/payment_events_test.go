package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/database"
)

func TestPaymentEventClaimRetriesFailuresAndDeduplicates(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "payment_events_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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
	for _, table := range []string{"payment_events", "commerce_payment_events"} {
		_, err = db.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),provider TEXT NOT NULL,event_id TEXT NOT NULL,event_type TEXT NOT NULL,
			payload_sha256 TEXT NOT NULL,status TEXT NOT NULL DEFAULT 'received',error TEXT NOT NULL DEFAULT '',
			order_id UUID,received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),processed_at TIMESTAMPTZ,
			UNIQUE(provider,event_id))`, table))
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, table := range []string{"payment_events", "commerce_payment_events"} {
		take := func() (paymentClaim, bool, error) { return claimPaymentEvent(ctx, db, table, "evt-1", "paid", "hash") }
		claim, duplicate, err := take()
		if err != nil || duplicate || claim.id == "" {
			t.Fatalf("initial claim: %v %v", duplicate, err)
		}
		if _, duplicate, err := take(); duplicate || err == nil {
			t.Fatal("in progress callback was acknowledged")
		}
		if err := claim.finish(ctx, db, "failed", "", "temporary failure"); err != nil {
			t.Fatal(err)
		}
		retry, duplicate, err := take()
		if err != nil || duplicate {
			t.Fatalf("failed event not retried: %v %v", duplicate, err)
		}
		if _, err := db.Exec(ctx, "UPDATE "+table+" SET received_at=$1", time.Now().Add(-6*time.Minute)); err != nil {
			t.Fatal(err)
		}
		current, duplicate, err := take()
		if err != nil || duplicate {
			t.Fatalf("stale event not recovered: %v %v", duplicate, err)
		}
		if err := retry.finish(ctx, db, "failed", "", "late"); err == nil {
			t.Fatal("stale completion accepted")
		}
		if err := current.finish(ctx, db, "processed", "", ""); err != nil {
			t.Fatal(err)
		}
		if _, duplicate, err := take(); !duplicate || err != nil {
			t.Fatalf("completed event was reclaimed: %v %v", duplicate, err)
		}
	}
}

func TestStripeCallbackRetryFulfillsOnce(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	check(err)
	schema := "stripe_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	defer db.Close()
	exec := func(q string, args ...any) { t.Helper(); _, err := db.Exec(ctx, q, args...); check(err) }
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	files, err := filepath.Glob("../../migrations/[0-9]*.sql")
	check(err)
	for _, file := range files {
		data, err := os.ReadFile(file)
		check(err)
		exec(string(data))
	}
	prev := database.Pool
	database.Pool = db
	defer func() { database.Pool = prev }()
	user, order, secret := uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec("INSERT INTO users(id,email,password_hash,plan) VALUES($1,'test@example.invalid','fixture','free')", user)
	exec("INSERT INTO tenants(id,name,plan) VALUES($1,'test','free')", user)
	exec("INSERT INTO payment_configs(channel,enabled,config) VALUES('stripe',true,jsonb_build_object('webhook_secret',$1::text))", secret)
	router := gin.New()
	router.POST("/payment/:channel", NewPlanHandler().PaymentCallback)
	router.POST("/shop", NewCommerceHandler().StripeCallback)
	post := func(path, body string, expected int) {
		t.Helper()
		ts := time.Now().Unix()
		mac := hmac.New(sha256.New, []byte(secret))
		fmt.Fprintf(mac, "%d.%s", ts, body)
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Stripe-Signature", fmt.Sprintf("t=%d,v1=%x", ts, mac.Sum(nil)))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != expected {
			t.Fatalf("%s: status=%d body=%s", path, w.Code, w.Body.String())
		}
	}
	body := fmt.Sprintf(`{"id":"evt-plan","type":"checkout.session.completed","data":{"object":{"payment_status":"paid","amount_total":2990,"currency":"cny","metadata":{"order_id":"%s"}}}}`, order)
	post("/payment/stripe", body, 500)
	exec("INSERT INTO orders(id,user_id,tenant_id,plan,amount,currency,channel) VALUES($1,$2,$2,'pro',29.90,'CNY','stripe')", order, user)
	post("/payment/stripe", body, 200)
	post("/payment/stripe", body, 200)
	var count int
	check(db.QueryRow(ctx, "SELECT count(*) FROM invoices i JOIN payment_events e ON e.order_id=i.order_id WHERE e.status='processed' AND e.event_id='evt-plan' AND i.status='paid'").Scan(&count))
	if count != 1 {
		t.Fatalf("paid invoices: %d", count)
	}
	shop := strings.ReplaceAll(strings.ReplaceAll(body, "evt-plan", "evt-shop"), "order_id", "commerce_order_id")
	post("/shop", shop, 500)
	post("/payment/stripe", shop, 500)
	var status string
	check(db.QueryRow(ctx, "SELECT status FROM commerce_payment_events WHERE event_id='evt-shop'").Scan(&status))
	if status != "failed" {
		t.Fatal(status)
	}
	exec("DROP TABLE payment_events")
	post("/payment/stripe", body, 500)
}
