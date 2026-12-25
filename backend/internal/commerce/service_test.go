package commerce

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/middleware"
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
	if err := db.QueryRow(ctx, `SELECT status FROM commerce_orders WHERE id=$1`, order.ID).Scan(&status); err != nil || status != "completed" {
		t.Fatalf("late payment should consume remaining stock: status=%s err=%v", status, err)
	}
	pickupCode, err := svc.MarkPaid(ctx, replacement.ID, "stripe", "payment", 500, "USD")
	if err != nil || pickupCode == "" {
		t.Fatalf("reserved inventory was not delivered: %v", err)
	}
	if err := svc.Redeem(ctx, botID, 5002, pickupCode, func(string) error { return context.DeadlineExceeded }); err == nil {
		t.Fatal("failed Telegram reply must not consume the pickup code")
	}
	var claimed bool
	if err := db.QueryRow(ctx, `SELECT claimed_at IS NOT NULL FROM commerce_pickup_codes WHERE order_id=$1`, replacement.ID).Scan(&claimed); err != nil || claimed {
		t.Fatalf("pickup code was claimed despite reply failure: claimed=%v err=%v", claimed, err)
	}
	var delivered string
	if err := svc.Redeem(ctx, botID, 5002, pickupCode, func(secret string) error { delivered = secret; return nil }); err != nil {
		t.Fatal(err)
	}
	if delivered == "" {
		t.Fatal("successful pickup did not deliver product content")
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
}
