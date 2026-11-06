package commerce

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/middleware"
)

type Service struct{ DB *pgxpool.Pool }

type Product struct {
	ID, Category, Name, Description, Currency string
	Price                                     float64
	Stock                                     int
}

type Order struct {
	ID, Number, ProductName, Currency, Status, DeliveryStatus, CheckoutURL string
	Amount                                                                 float64
	CreatedAt                                                              time.Time
}

func (s Service) Products(ctx context.Context, botID string, chatID int64) ([]Product, error) {
	rows, err := s.DB.Query(ctx, `SELECT p.id,COALESCE(c.name,''),p.name,p.description,p.price::float8,p.currency,
		COUNT(i.id) FILTER (WHERE i.status='available') FROM commerce_products p
		JOIN commerce_stores st ON st.id=p.store_id
		LEFT JOIN commerce_categories c ON c.id=p.category_id AND c.enabled
		LEFT JOIN commerce_inventory_items i ON i.product_id=p.id
		WHERE st.bot_id=$1 AND st.chat_id=$2 AND st.enabled AND p.status='published'
		GROUP BY p.id,c.name,c.sort_order ORDER BY c.sort_order,p.created_at`, botID, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Product{}
	for rows.Next() {
		var p Product
		if rows.Scan(&p.ID, &p.Category, &p.Name, &p.Description, &p.Price, &p.Currency, &p.Stock) == nil {
			items = append(items, p)
		}
	}
	return items, rows.Err()
}

func (s Service) CreateOrder(ctx context.Context, botID string, chatID, telegramUserID int64, username, productID string) (Order, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback(ctx)
	var o Order
	var tenantID, storeID string
	var limit int
	err = tx.QueryRow(ctx, `SELECT p.tenant_id,p.store_id,p.name,p.price::float8,p.currency,p.per_user_limit
		FROM commerce_products p JOIN commerce_stores s ON s.id=p.store_id
		WHERE p.id=$1 AND s.bot_id=$2 AND s.chat_id=$3 AND s.enabled AND p.status='published' FOR UPDATE`, productID, botID, chatID).
		Scan(&tenantID, &storeID, &o.ProductName, &o.Amount, &o.Currency, &limit)
	if err != nil {
		return Order{}, fmt.Errorf("商品不存在或未上架")
	}
	var stock int
	if err = tx.QueryRow(ctx, `SELECT COUNT(*) FROM commerce_inventory_items WHERE tenant_id=$1 AND product_id=$2 AND status='available'`, tenantID, productID).Scan(&stock); err != nil || stock == 0 {
		return Order{}, fmt.Errorf("商品库存不足")
	}
	if limit > 0 {
		var bought int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM commerce_orders WHERE tenant_id=$1 AND product_id=$2 AND telegram_user_id=$3 AND status IN ('paid','completed')`, tenantID, productID, telegramUserID).Scan(&bought)
		if bought >= limit {
			return Order{}, fmt.Errorf("已达到限购数量")
		}
	}
	o.ID = uuid.NewString()
	o.Number = "TBH-" + time.Now().UTC().Format("20060102") + "-" + strings.ToUpper(strings.ReplaceAll(o.ID[:8], "-", ""))
	o.Status = "pending"
	o.DeliveryStatus = "pending"
	o.CreatedAt = time.Now()
	_, err = tx.Exec(ctx, `INSERT INTO commerce_orders(id,order_number,tenant_id,store_id,product_id,bot_id,chat_id,telegram_user_id,telegram_username,product_name,amount,currency)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, o.ID, o.Number, tenantID, storeID, productID, botID, chatID, telegramUserID, username, o.ProductName, o.Amount, o.Currency)
	if err != nil {
		return Order{}, err
	}
	return o, tx.Commit(ctx)
}

func (s Service) SetCheckout(ctx context.Context, orderID, sessionID, url string) error {
	_, err := s.DB.Exec(ctx, `UPDATE commerce_orders SET provider_session_id=$2,checkout_url=$3,updated_at=NOW() WHERE id=$1 AND status='pending'`, orderID, sessionID, url)
	return err
}

func (s Service) CreateStripeCheckout(ctx context.Context, order Order) (string, error) {
	var raw []byte
	if err := s.DB.QueryRow(ctx, `SELECT config FROM payment_configs WHERE channel='stripe' AND enabled=TRUE`).Scan(&raw); err != nil {
		return "", fmt.Errorf("Stripe 支付未启用")
	}
	var cfg map[string]interface{}
	if json.Unmarshal(raw, &cfg) != nil {
		return "", fmt.Errorf("Stripe 配置无效")
	}
	key, _ := cfg["secret_key"].(string)
	if key == "" {
		key, _ = cfg["api_key"].(string)
	}
	success, _ := cfg["success_url"].(string)
	cancel, _ := cfg["cancel_url"].(string)
	if key == "" || success == "" || cancel == "" {
		return "", fmt.Errorf("Stripe 配置不完整")
	}
	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", success)
	form.Set("cancel_url", cancel)
	form.Set("client_reference_id", order.ID)
	form.Set("metadata[commerce_order_id]", order.ID)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", strings.ToLower(order.Currency))
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(int64(order.Amount*100+0.5), 10))
	form.Set("line_items[0][price_data][product_data][name]", order.ProductName)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.stripe.com/v1/checkout/sessions", strings.NewReader(form.Encode()))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct{ ID, URL string }
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil || resp.StatusCode/100 != 2 || out.ID == "" || out.URL == "" {
		return "", fmt.Errorf("Stripe 收银台创建失败")
	}
	if err = s.SetCheckout(ctx, order.ID, out.ID, out.URL); err != nil {
		return "", err
	}
	return out.URL, nil
}

func (s Service) MarkPaid(ctx context.Context, orderID, channel, transactionID string, amountCents int64, currency string) (string, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var tenantID, productID, status string
	var expected int64
	err = tx.QueryRow(ctx, `SELECT tenant_id,product_id,status,ROUND(amount*100)::bigint FROM commerce_orders WHERE id=$1 AND channel=$2 FOR UPDATE`, orderID, channel).Scan(&tenantID, &productID, &status, &expected)
	if err != nil {
		return "", fmt.Errorf("商城订单不存在")
	}
	if status == "completed" || status == "paid" {
		return "", tx.Commit(ctx)
	}
	if status != "pending" && status != "paid_pending_stock" {
		return "", fmt.Errorf("商城订单状态不可支付")
	}
	if expected != amountCents {
		return "", fmt.Errorf("商城订单金额不匹配")
	}
	var orderCurrency string
	_ = tx.QueryRow(ctx, `SELECT currency FROM commerce_orders WHERE id=$1`, orderID).Scan(&orderCurrency)
	if !strings.EqualFold(orderCurrency, currency) {
		return "", fmt.Errorf("商城订单币种不匹配")
	}
	var inventoryID string
	err = tx.QueryRow(ctx, `SELECT id FROM commerce_inventory_items WHERE tenant_id=$1 AND product_id=$2 AND status='available' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`, tenantID, productID).Scan(&inventoryID)
	if err == pgx.ErrNoRows {
		_, _ = tx.Exec(ctx, `UPDATE commerce_orders SET status='paid_pending_stock',paid_at=NOW(),provider_transaction_id=NULLIF($2,''),updated_at=NOW() WHERE id=$1`, orderID, transactionID)
		return "", tx.Commit(ctx)
	}
	if err != nil {
		return "", err
	}
	code, err := newPickupCode()
	if err != nil {
		return "", err
	}
	cipher, err := middleware.EncryptToken(code)
	if err != nil {
		return "", err
	}
	hash := hashCode(code)
	if _, err = tx.Exec(ctx, `UPDATE commerce_inventory_items SET status='delivered',order_id=$2,delivered_at=NOW() WHERE id=$1`, inventoryID, orderID); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO commerce_pickup_codes(tenant_id,order_id,code_hash,code_ciphertext,expires_at) VALUES($1,$2,$3,$4,NOW()+INTERVAL '30 days')`, tenantID, orderID, hash, cipher); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `UPDATE commerce_orders SET status='completed',delivery_status='delivered',paid_at=NOW(),provider_transaction_id=NULLIF($2,''),updated_at=NOW() WHERE id=$1`, orderID, transactionID); err != nil {
		return "", err
	}
	return code, tx.Commit(ctx)
}

func (s Service) Orders(ctx context.Context, botID string, telegramUserID int64) ([]Order, error) {
	rows, err := s.DB.Query(ctx, `SELECT id,order_number,product_name,amount::float8,currency,status,delivery_status,COALESCE(checkout_url,''),created_at FROM commerce_orders WHERE bot_id=$1 AND telegram_user_id=$2 ORDER BY created_at DESC LIMIT 10`, botID, telegramUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Order{}
	for rows.Next() {
		var o Order
		if rows.Scan(&o.ID, &o.Number, &o.ProductName, &o.Amount, &o.Currency, &o.Status, &o.DeliveryStatus, &o.CheckoutURL, &o.CreatedAt) == nil {
			result = append(result, o)
		}
	}
	return result, rows.Err()
}

func (s Service) PickupCode(ctx context.Context, botID, orderID string, telegramUserID int64) (string, error) {
	var cipher string
	err := s.DB.QueryRow(ctx, `SELECT pc.code_ciphertext FROM commerce_pickup_codes pc JOIN commerce_orders o ON o.id=pc.order_id WHERE o.id=$1 AND o.bot_id=$2 AND o.telegram_user_id=$3 AND pc.claimed_at IS NULL AND pc.expires_at>NOW()`, orderID, botID, telegramUserID).Scan(&cipher)
	if err != nil {
		return "", fmt.Errorf("没有可用提货码")
	}
	return middleware.DecryptToken(cipher)
}

func (s Service) Redeem(ctx context.Context, botID string, telegramUserID int64, code string) (string, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var pickupID, orderID, cipher string
	err = tx.QueryRow(ctx, `SELECT pc.id,o.id,i.secret_ciphertext FROM commerce_pickup_codes pc JOIN commerce_orders o ON o.id=pc.order_id JOIN commerce_inventory_items i ON i.order_id=o.id WHERE pc.code_hash=$1 AND o.bot_id=$2 AND o.telegram_user_id=$3 AND pc.claimed_at IS NULL AND pc.expires_at>NOW() FOR UPDATE`, hashCode(code), botID, telegramUserID).Scan(&pickupID, &orderID, &cipher)
	if err != nil {
		return "", fmt.Errorf("提货码无效、已使用或已过期")
	}
	secret, err := middleware.DecryptToken(cipher)
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `UPDATE commerce_pickup_codes SET claimed_at=NOW() WHERE id=$1`, pickupID)
	if err == nil {
		_, err = tx.Exec(ctx, `UPDATE commerce_orders SET delivery_status='claimed',updated_at=NOW() WHERE id=$1`, orderID)
	}
	if err != nil {
		return "", err
	}
	return secret, tx.Commit(ctx)
}

func hashCode(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:])
}
func newPickupCode() (string, error) {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	raw := strings.ToUpper(hex.EncodeToString(b))
	return "TBH-" + raw[:5] + "-" + raw[5:10] + "-" + raw[10:15] + "-" + raw[15:], nil
}
