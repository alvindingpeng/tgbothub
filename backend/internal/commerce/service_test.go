package commerce

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/taskqueue"
)

func TestPickupCodeFormatAndHashNormalization(t *testing.T) {
	code, err := newPickupCode()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^TBH-[0-9A-F]{5}-[0-9A-F]{5}-[0-9A-F]{5}-[0-9A-F]{5}$`).MatchString(code) {
		t.Fatalf("unexpected pickup code format: %s", code)
	}
	if hashCode(code) != hashCode("  "+code+"  ") || hashCode(code) != hashCode(stringLower(code)) {
		t.Fatal("pickup code hashing must ignore case and surrounding whitespace")
	}
}

func stringLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

func TestCommerceReservationsAndRedeemRetry(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "commerce_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	if _, err := db.Exec(ctx, `CREATE TABLE users(id uuid PRIMARY KEY,email text,password_hash text,name text);
		CREATE TABLE tenants(id uuid PRIMARY KEY,name text,plan text);
		CREATE TABLE bots(id uuid PRIMARY KEY,user_id uuid,tenant_id uuid,token_enc text);
		CREATE TABLE chats(bot_id uuid,id bigint,PRIMARY KEY(bot_id,id))`); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"034_commerce_skill.sql", "046_commerce_order_requests.sql", "down/046_commerce_order_requests.down.sql", "046_commerce_order_requests.sql"} {
		migration, err := os.ReadFile("../../migrations/" + path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, string(migration)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(ctx, `CREATE TABLE worker_tasks(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid,bot_id uuid,kind text,payload jsonb,idempotency_key text NOT NULL DEFAULT '',status text NOT NULL DEFAULT 'pending',created_at timestamptz NOT NULL DEFAULT now());
		CREATE TABLE automation_runs(rule_id uuid);`); err != nil {
		t.Fatal(err)
	}
	legacyTenant, legacyBot := uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO worker_tasks(tenant_id,bot_id,kind,payload,idempotency_key,status,created_at)
		VALUES($1,$2,'skill_event','{}','legacy-event','succeeded',now()-interval '1 minute'),($1,$2,'skill_event','{}','legacy-event','pending',now())`, legacyTenant, legacyBot); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../migrations/049_skill_event_deduplication.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	var historyRows, retainedKeys int
	if err := db.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE idempotency_key='legacy-event') FROM worker_tasks WHERE bot_id=$1`, legacyBot).Scan(&historyRows, &retainedKeys); err != nil || historyRows != 2 || retainedKeys != 1 {
		t.Fatalf("dedup migration should preserve task history with one retained key: rows=%d keys=%d err=%v", historyRows, retainedKeys, err)
	}
	down, err := os.ReadFile("../../migrations/down/049_skill_event_deduplication.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, string(down)); err != nil {
		t.Fatalf("migration down 049: %v", err)
	}
	if _, err := db.Exec(ctx, string(migration)); err != nil {
		t.Fatalf("migration up 049 after down: %v", err)
	}
	deliveryMigration, err := os.ReadFile("../../migrations/050_commerce_delivery_recovery.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, string(deliveryMigration)); err != nil {
		t.Fatal(err)
	}
	deliveryDown, err := os.ReadFile("../../migrations/down/050_commerce_delivery_recovery.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, string(deliveryDown)); err != nil {
		t.Fatalf("migration down 050: %v", err)
	}
	if _, err := db.Exec(ctx, string(deliveryMigration)); err != nil {
		t.Fatalf("migration up 050 after down: %v", err)
	}
	middleware.InitEncryption(strings.Repeat("commerce-test-key-", 2))

	tenantID, botID, storeID, productID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO users(id,email,password_hash,name) VALUES($1,$2,'fixture','fixture')`, tenantID, tenantID+"@example.invalid"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO tenants(id,name,plan) VALUES($1,'fixture','pro')`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO bots(id,tenant_id,user_id,token_enc) VALUES($1,$2,$2,'fixture')`, botID, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO chats(bot_id,id) VALUES($1,-1001)`, botID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO commerce_stores(id,tenant_id,bot_id,chat_id) VALUES($1,$2,$3,-1001)`, storeID, tenantID, botID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO commerce_products(id,tenant_id,store_id,name,price,currency,status,per_user_limit) VALUES($1,$2,$3,'fixture',5,'USD','published',1)`, productID, tenantID, storeID); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-one", "secret-two"} {
		cipher, err := middleware.EncryptToken(secret)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO commerce_inventory_items(tenant_id,product_id,secret_ciphertext) VALUES($1,$2,$3)`, tenantID, productID, cipher); err != nil {
			t.Fatal(err)
		}
	}

	svc := Service{DB: db}
	order, err := svc.CreateOrder(ctx, botID, -1001, 5001, "first", productID, "message:1")
	if err != nil {
		t.Fatal(err)
	}
	retried, err := svc.CreateOrder(ctx, botID, -1001, 5001, "first", productID, "message:1")
	if err != nil || retried.ID != order.ID {
		t.Fatalf("retry did not reuse order: %v", err)
	}
	var status, orderID string
	if err := db.QueryRow(ctx, `SELECT status,order_id FROM commerce_inventory_items WHERE order_id=$1`, order.ID).Scan(&status, &orderID); err != nil || status != "reserved" || orderID != order.ID {
		t.Fatalf("inventory was not reserved for order: status=%s order=%s err=%v", status, orderID, err)
	}
	if _, err := svc.CreateOrder(ctx, botID, -1001, 5001, "first", productID, "message:2"); err == nil || !strings.Contains(err.Error(), "限购") {
		t.Fatalf("second pending order should be blocked by per-user limit, got %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE commerce_orders SET expires_at=NOW()-INTERVAL '1 minute' WHERE id=$1`, order.ID); err != nil {
		t.Fatal(err)
	}
	if products, err := svc.Products(ctx, botID, -1001); err != nil || len(products) != 1 || products[0].Stock != 2 {
		t.Fatalf("expired stock not restored: %v %v", products, err)
	}
	replacement, err := svc.CreateOrder(ctx, botID, -1001, 5002, "second", productID, "message:3")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT status FROM commerce_orders WHERE id=$1`, order.ID).Scan(&status); err != nil || status != "expired" {
		t.Fatalf("expired order not released: status=%s err=%v", status, err)
	}
	if _, err := svc.MarkPaid(ctx, order.ID, "stripe", "old-payment", 500, "USD"); err != nil {
		t.Fatal(err)
	}
	if code, err := svc.MarkPaid(ctx, order.ID, "stripe", "old-payment", 500, "USD"); err != nil || code != "" {
		t.Fatalf("duplicate callback must be a no-op: %v", err)
	}
	if err := taskqueue.EnqueueOnce(ctx, db, botID, "skill_event", "commerce:paid:"+order.ID, []byte(`{"retry":true}`)); err != nil {
		t.Fatal(err)
	}
	var payload []byte
	if err := db.QueryRow(ctx, `SELECT payload FROM worker_tasks WHERE kind='skill_event' AND bot_id=$1`, botID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var event map[string]interface{}
	if err := json.Unmarshal(payload, &event); err != nil {
		t.Fatal(err)
	}
	values, _ := event["values"].(map[string]interface{})
	if values["order_number"] != order.Number || values["amount"] != "5.00" || strings.Contains(string(payload), "old-payment") || strings.Contains(string(payload), "secret-one") || strings.Contains(string(payload), "pickup") {
		t.Fatalf("unsafe or incomplete paid-event payload: %s", payload)
	}
	var paidEvents int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM worker_tasks WHERE kind='skill_event' AND bot_id=$1`, botID).Scan(&paidEvents); err != nil || paidEvents != 1 {
		t.Fatalf("payment callback replay queued %d paid events: %v", paidEvents, err)
	}
	if err := db.QueryRow(ctx, `SELECT status FROM commerce_orders WHERE id=$1`, order.ID).Scan(&status); err != nil || status != "completed" {
		t.Fatalf("late payment should consume remaining stock: status=%s err=%v", status, err)
	}
	pickupCode, err := svc.MarkPaid(ctx, replacement.ID, "stripe", "payment", 500, "USD")
	if err != nil || pickupCode == "" {
		t.Fatalf("reserved inventory was not delivered: %v", err)
	}
	if err := svc.Redeem(ctx, botID, 5002, pickupCode, func(string) error { return context.DeadlineExceeded }); err == nil || !strings.Contains(err.Error(), "待核验") {
		t.Fatalf("unconfirmed Telegram reply must be recorded for recovery: %v", err)
	}
	var claimed bool
	if err := db.QueryRow(ctx, `SELECT pc.claimed_at IS NOT NULL AND o.delivery_status='unknown' AND pc.delivery_attempts=1 FROM commerce_pickup_codes pc JOIN commerce_orders o ON o.id=pc.order_id WHERE pc.order_id=$1`, replacement.ID).Scan(&claimed); err != nil || !claimed {
		t.Fatalf("unconfirmed delivery state was not preserved: ok=%v err=%v", claimed, err)
	}
	if _, err := db.Exec(ctx, `UPDATE commerce_orders SET delivery_status='sending',updated_at=NOW() WHERE id=$1`, replacement.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReopenDelivery(ctx, tenantID, botID, -1001, replacement.ID); err == nil {
		t.Fatal("an in-flight delivery must not be reopened")
	}
	if _, err := db.Exec(ctx, `UPDATE commerce_orders SET updated_at=NOW()-INTERVAL '3 minutes' WHERE id=$1`, replacement.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReopenDelivery(ctx, tenantID, botID, -1001, replacement.ID); err != nil {
		t.Fatalf("manual delivery recovery failed: %v", err)
	}
	var delivered string
	if err := svc.Redeem(ctx, botID, 5002, pickupCode, func(secret string) error { delivered = secret; return nil }); err != nil {
		t.Fatal(err)
	}
	if delivered == "" {
		t.Fatal("successful pickup did not deliver product content")
	}
	var attempts int
	if err := db.QueryRow(ctx, `SELECT delivery_attempts FROM commerce_pickup_codes WHERE order_id=$1`, replacement.ID).Scan(&attempts); err != nil || attempts != 2 {
		t.Fatalf("delivery recovery did not preserve attempts: count=%d err=%v", attempts, err)
	}
	if err := svc.Redeem(ctx, botID, 5002, pickupCode, func(string) error { t.Fatal("duplicate pickup"); return nil }); err == nil {
		t.Fatal("duplicate pickup succeeded")
	}
	if _, err := svc.CreateOrder(ctx, botID, -1001, 5003, "third", productID, "message:4"); err == nil || !strings.Contains(err.Error(), "库存不足") {
		t.Fatalf("oversold: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO commerce_inventory_items(tenant_id,product_id,secret_ciphertext) VALUES($1,$2,'fixture')`, tenantID, productID); err != nil {
		t.Fatal(err)
	}
	third, err := svc.CreateOrder(ctx, botID, -1001, 5003, "third", productID, "message:5")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE commerce_orders SET expires_at=NOW()-INTERVAL '1 minute' WHERE id=$1`, third.ID); err != nil {
		t.Fatal(err)
	}
	fourth, err := svc.CreateOrder(ctx, botID, -1001, 5004, "fourth", productID, "message:6")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MarkPaid(ctx, third.ID, "stripe", "late", 500, "USD"); err != nil {
		t.Fatal(err)
	}
	var preserved bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM commerce_inventory_items WHERE order_id=$1 AND status='reserved') AND EXISTS(SELECT FROM commerce_orders WHERE id=$2 AND status='paid_pending_stock')`, fourth.ID, third.ID).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("late payment consumed another reservation: %v", err)
	}
	checkPaid := func() {
		t.Helper()
		var n int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM worker_tasks WHERE bot_id=$1 AND payload->>'event_id'=$2`, botID, "commerce:paid:"+third.ID).Scan(&n); err != nil || n != 1 {
			t.Fatalf("payment must fire exactly once, independent of restocking: %d, %v", n, err)
		}
	}
	checkPaid()
	if _, err := db.Exec(ctx, `INSERT INTO commerce_inventory_items(tenant_id,product_id,secret_ciphertext) VALUES($1,$2,'restock')`, tenantID, productID); err != nil {
		t.Fatal(err)
	}
	if code, err := svc.MarkPaid(ctx, third.ID, "stripe", "late", 500, "USD"); err != nil || code == "" {
		t.Fatalf("restocking should complete the order: %v", err)
	}
	checkPaid()
	if _, err := db.Exec(ctx, `ALTER TABLE worker_tasks ADD CONSTRAINT reject_new_tasks CHECK (false) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MarkPaid(ctx, fourth.ID, "stripe", "fourth", 500, "USD"); err == nil {
		t.Fatal("expected enqueue failure")
	}
	if err := db.QueryRow(ctx, `SELECT status FROM commerce_orders WHERE id=$1 AND NOT EXISTS (SELECT FROM commerce_pickup_codes WHERE order_id=$1)`, fourth.ID).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("failed enqueue must roll back the order and code: %s, %v", status, err)
	}
}
