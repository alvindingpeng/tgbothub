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
	"github.com/telegrambothub/backend/internal/taskqueue"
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

// Lock orders before inventory, in the same order as payment fulfillment.
func (s Service) ReleaseReservations(ctx context.Context, botID string, chatID int64) error {
	_, err := s.DB.Exec(ctx, `WITH released AS (
		UPDATE commerce_orders SET status='expired',delivery_status='pending',updated_at=NOW()
		WHERE bot_id=$1 AND chat_id=$2 AND status='pending'
			AND expires_at<=NOW() RETURNING id
	)
	UPDATE commerce_inventory_items SET status='available',order_id=NULL
	WHERE status='reserved' AND order_id IN (SELECT id FROM released)`, botID, chatID)
	return err
}

func (s Service) Products(ctx context.Context, botID string, chatID int64) ([]Product, error) {
	if err := s.ReleaseReservations(ctx, botID, chatID); err != nil {
		return nil, err
	}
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

func (s Service) CreateOrder(ctx context.Context, botID string, chatID, telegramUserID int64, username, productID, requestID string) (Order, error) {
	if requestID == "" {
		return Order{}, fmt.Errorf("缺少下单消息标识")
	}
	if err := s.ReleaseReservations(ctx, botID, chatID); err != nil {
		return Order{}, err
	}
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
		WHERE p.id=$1 AND s.bot_id=$2 AND s.chat_id=$3 AND s.enabled AND p.status='published' FOR UPDATE OF p`, productID, botID, chatID).
		Scan(&tenantID, &storeID, &o.ProductName, &o.Amount, &o.Currency, &limit)
	if err != nil {
		return Order{}, fmt.Errorf("商品不存在或未上架")
	}
	// The product lock serializes concurrent retries before quota and inventory checks.
	var prior Order
	err = tx.QueryRow(ctx, `SELECT id,order_number,product_name,amount::float8,currency,status,delivery_status,COALESCE(checkout_url,''),created_at FROM commerce_orders
        WHERE bot_id=$1 AND chat_id=$2 AND telegram_user_id=$3 AND telegram_request_id=$4 AND product_id=$5`, botID, chatID, telegramUserID, requestID, productID).
		Scan(&prior.ID, &prior.Number, &prior.ProductName, &prior.Amount, &prior.Currency, &prior.Status, &prior.DeliveryStatus, &prior.CheckoutURL, &prior.CreatedAt)
	if err == nil {
		if prior.Status != "pending" {
			return Order{}, fmt.Errorf("订单已处理，请查看 /orders")
		}
		return prior, nil
	}
	if err != pgx.ErrNoRows {
		return Order{}, err
	}
	if limit > 0 {
		var bought int
		if err = tx.QueryRow(ctx, `SELECT COUNT(*) FROM commerce_orders WHERE tenant_id=$1 AND product_id=$2 AND telegram_user_id=$3 AND status IN ('pending','paid_pending_stock','paid','completed')`, tenantID, productID, telegramUserID).Scan(&bought); err != nil {
			return Order{}, err
		}
		if bought >= limit {
			return Order{}, fmt.Errorf("已达到限购数量")
		}
	}
	var inventoryID string
	err = tx.QueryRow(ctx, `SELECT id FROM commerce_inventory_items WHERE tenant_id=$1 AND product_id=$2 AND status='available'
		ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`, tenantID, productID).Scan(&inventoryID)
	if err == pgx.ErrNoRows {
		return Order{}, fmt.Errorf("商品库存不足")
	}
	if err != nil {
		return Order{}, err
	}
	o.ID = uuid.NewString()
	o.Number = "TBH-" + time.Now().UTC().Format("20060102") + "-" + strings.ToUpper(strings.ReplaceAll(o.ID[:8], "-", ""))
	o.Status = "pending"
	o.DeliveryStatus = "reserved"
	o.CreatedAt = time.Now()
	_, err = tx.Exec(ctx, `INSERT INTO commerce_orders(id,order_number,tenant_id,store_id,product_id,bot_id,chat_id,telegram_user_id,telegram_username,product_name,amount,currency,delivery_status,telegram_request_id)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'reserved',$13)`, o.ID, o.Number, tenantID, storeID, productID, botID, chatID, telegramUserID, username, o.ProductName, o.Amount, o.Currency, requestID)
	if err != nil {
		return Order{}, err
	}
	tag, err := tx.Exec(ctx, `UPDATE commerce_inventory_items SET status='reserved',order_id=$2 WHERE id=$1 AND status='available'`, inventoryID, o.ID)
	if err != nil {
		return Order{}, err
	}
	if tag.RowsAffected() != 1 {
		return Order{}, fmt.Errorf("商品库存预留失败")
	}
	return o, tx.Commit(ctx)
}

func (s Service) SetCheckout(ctx context.Context, orderID, sessionID, url string) error {
	tag, err := s.DB.Exec(ctx, `UPDATE commerce_orders SET provider_session_id=$2,checkout_url=$3,updated_at=NOW() WHERE id=$1 AND status='pending' AND expires_at>NOW()`, orderID, sessionID, url)
	if err == nil && tag.RowsAffected() != 1 {
		return fmt.Errorf("订单已失效")
	}
	return err
}

func (s Service) CreateStripeCheckout(ctx context.Context, order Order) (string, error) {
	if order.CheckoutURL != "" {
		return order.CheckoutURL, nil
	}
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
	ctx, cancelRequest := context.WithTimeout(ctx, 15*time.Second)
	defer cancelRequest()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.stripe.com/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Idempotency-Key", "commerce:"+order.ID)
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
	var tenantID, productID, botID, username, orderNumber, productName, status, orderCurrency string
	var chatID, telegramUserID int64
	var expected int64
	err = tx.QueryRow(ctx, `SELECT tenant_id,product_id,bot_id,chat_id,telegram_user_id,telegram_username,order_number,product_name,status,currency,ROUND(amount*100)::bigint FROM commerce_orders WHERE id=$1 AND channel=$2 FOR UPDATE`, orderID, channel).Scan(&tenantID, &productID, &botID, &chatID, &telegramUserID, &username, &orderNumber, &productName, &status, &orderCurrency, &expected)
	if err != nil {
		return "", fmt.Errorf("商城订单不存在")
	}
	if status == "completed" || status == "paid" {
		return "", tx.Commit(ctx)
	}
	if status != "pending" && status != "expired" && status != "paid_pending_stock" {
		return "", fmt.Errorf("商城订单状态不可支付")
	}
	if expected != amountCents {
		return "", fmt.Errorf("商城订单金额不匹配")
	}
	if !strings.EqualFold(orderCurrency, currency) {
		return "", fmt.Errorf("商城订单币种不匹配")
	}
	// Payment is independent of fulfillment. Restocking an already paid order must not emit a new event.
	if status != "paid_pending_stock" {
		eventID := "commerce:paid:" + orderID
		payload, err := json.Marshal(map[string]any{
			"bot_id": botID, "event_id": eventID, "trigger": "skill.commerce.paid", "chat_id": chatID,
			"actor":  map[string]any{"id": telegramUserID, "username": username},
			"values": map[string]any{"order_number": orderNumber, "product_name": productName, "amount": fmt.Sprintf("%d.%02d", expected/100, expected%100), "currency": orderCurrency},
		})
		if err != nil {
			return "", err
		}
		if err = taskqueue.EnqueueOnceTx(ctx, tx, botID, "skill_event", eventID, payload); err != nil {
			return "", err
		}
	}
	var inventoryID string
	err = tx.QueryRow(ctx, `SELECT id FROM commerce_inventory_items WHERE order_id=$1 AND tenant_id=$2 AND product_id=$3 AND status='reserved' FOR UPDATE`, orderID, tenantID, productID).Scan(&inventoryID)
	if err == pgx.ErrNoRows {
		err = tx.QueryRow(ctx, `SELECT id FROM commerce_inventory_items WHERE tenant_id=$1 AND product_id=$2 AND status='available' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`, tenantID, productID).Scan(&inventoryID)
	}
	if err == pgx.ErrNoRows {
		if _, err = tx.Exec(ctx, `UPDATE commerce_orders SET status='paid_pending_stock',delivery_status='pending',paid_at=COALESCE(paid_at,NOW()),provider_transaction_id=NULLIF($2,''),updated_at=NOW() WHERE id=$1`, orderID, transactionID); err != nil {
			return "", err
		}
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
	if _, err = tx.Exec(ctx, `UPDATE commerce_orders SET status='completed',delivery_status='delivered',paid_at=COALESCE(paid_at,NOW()),provider_transaction_id=NULLIF($2,''),updated_at=NOW() WHERE id=$1`, orderID, transactionID); err != nil {
		return "", err
	}
	return code, tx.Commit(ctx)
}

func (s Service) Orders(ctx context.Context, botID string, telegramUserID int64) ([]Order, error) {
	rows, err := s.DB.Query(ctx, `SELECT id,order_number,product_name,amount::float8,currency,
		CASE WHEN status='pending' AND expires_at<=NOW() THEN 'expired' ELSE status END,
		CASE WHEN status='pending' AND expires_at<=NOW() THEN 'pending' ELSE delivery_status END,
		COALESCE(checkout_url,''),created_at FROM commerce_orders WHERE bot_id=$1 AND telegram_user_id=$2 ORDER BY created_at DESC LIMIT 10`, botID, telegramUserID)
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

func (s Service) Redeem(ctx context.Context, botID string, telegramUserID int64, code string, deliver func(string) error) error {
	if deliver == nil {
		return fmt.Errorf("提货回复不可用")
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var pickupID, orderID, cipher string
	err = tx.QueryRow(ctx, `SELECT pc.id,o.id,i.secret_ciphertext FROM commerce_pickup_codes pc JOIN commerce_orders o ON o.id=pc.order_id JOIN commerce_inventory_items i ON i.order_id=o.id WHERE pc.code_hash=$1 AND o.bot_id=$2 AND o.telegram_user_id=$3 AND pc.claimed_at IS NULL AND pc.expires_at>NOW() AND o.status='completed' AND i.status='delivered' FOR UPDATE OF pc`, hashCode(code), botID, telegramUserID).Scan(&pickupID, &orderID, &cipher)
	if err != nil {
		return fmt.Errorf("提货码无效、已使用或已过期")
	}
	secret, err := middleware.DecryptToken(cipher)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE commerce_pickup_codes SET claimed_at=NOW(),delivery_attempts=delivery_attempts+1,delivery_last_error='' WHERE id=$1`, pickupID)
	if err == nil {
		_, err = tx.Exec(ctx, `UPDATE commerce_orders SET delivery_status='sending',updated_at=NOW() WHERE id=$1`, orderID)
	}
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if err = deliver(secret); err != nil {
		_, _ = s.DB.Exec(ctx, `UPDATE commerce_orders SET delivery_status='unknown',updated_at=NOW() WHERE id=$1 AND delivery_status='sending'`, orderID)
		_, _ = s.DB.Exec(ctx, `UPDATE commerce_pickup_codes SET delivery_last_error='Telegram delivery was not confirmed' WHERE id=$1`, pickupID)
		return fmt.Errorf("商品发送结果待核验，请联系商城管理员恢复")
	}
	if _, err = s.DB.Exec(ctx, `UPDATE commerce_orders SET delivery_status='claimed',updated_at=NOW() WHERE id=$1 AND delivery_status='sending'`, orderID); err != nil {
		return fmt.Errorf("商品已发送但状态待核验，请联系商城管理员恢复")
	}
	return nil
}

func (s Service) ReopenDelivery(ctx context.Context, tenantID, botID string, chatID int64, orderID string) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var status string
	var stale bool
	err = tx.QueryRow(ctx, `SELECT delivery_status,updated_at<NOW()-INTERVAL '2 minutes' FROM commerce_orders WHERE id=$1 AND tenant_id=$2 AND bot_id=$3 AND chat_id=$4 AND status='completed' FOR UPDATE`, orderID, tenantID, botID, chatID).Scan(&status, &stale)
	if err != nil {
		return fmt.Errorf("订单不存在或不可恢复")
	}
	if status != "sending" && status != "unknown" && status != "failed" {
		return fmt.Errorf("订单当前无需恢复")
	}
	if status == "sending" && !stale {
		return fmt.Errorf("发送仍在处理，请稍后刷新订单")
	}
	tag, err := tx.Exec(ctx, `UPDATE commerce_pickup_codes SET claimed_at=NULL,expires_at=GREATEST(expires_at,NOW()+INTERVAL '30 days'),delivery_last_error='' WHERE order_id=$1 AND claimed_at IS NOT NULL`, orderID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("订单提货码不可恢复")
	}
	if _, err = tx.Exec(ctx, `UPDATE commerce_orders SET delivery_status='pending',updated_at=NOW() WHERE id=$1`, orderID); err != nil {
		return err
	}
	return tx.Commit(ctx)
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
