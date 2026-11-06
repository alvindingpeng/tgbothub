package handlers

import (
	"context"
	"crypto/hmac"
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

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/models"
)

type PlanHandler struct{}

func NewPlanHandler() *PlanHandler { return &PlanHandler{} }

// GetPlans 获取所有等级配置及功能对比
func (h *PlanHandler) GetPlans(c *gin.Context) {
	rows, err := database.Pool.Query(context.Background(),
		`SELECT plan, feature_key, feature_value FROM plan_features ORDER BY plan, feature_key`)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	plansMap := make(map[string]map[string]string)
	planOrder := []string{"free", "pro", "enterprise"}

	for _, p := range planOrder {
		plansMap[p] = make(map[string]string)
	}

	for rows.Next() {
		var plan, key, value string
		if err := rows.Scan(&plan, &key, &value); err != nil {
			continue
		}
		if _, ok := plansMap[plan]; ok {
			plansMap[plan][key] = value
		}
	}
	priceRows, err := database.Pool.Query(context.Background(), `SELECT plan,period,currency,amount::text FROM plan_prices WHERE active=TRUE ORDER BY plan,period,currency`)
	if err == nil {
		defer priceRows.Close()
		for priceRows.Next() {
			var plan, period, currency, amount string
			if priceRows.Scan(&plan, &period, &currency, &amount) == nil {
				if features, ok := plansMap[plan]; ok {
					features["price_"+period] = amount
					features["currency"] = currency
				}
			}
		}
	}

	var result []models.PlanInfo
	for _, p := range planOrder {
		result = append(result, models.PlanInfo{
			Plan:     p,
			Features: plansMap[p],
		})
	}
	c.JSON(http.StatusOK, result)
}

// UpdatePlanFeatures 管理员更新等级功能配置
func (h *PlanHandler) UpdatePlanFeatures(c *gin.Context) {
	var req struct {
		Features []models.PlanFeature `json:"features"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	for _, f := range req.Features {
		database.Pool.Exec(context.Background(),
			`INSERT INTO plan_features (plan, feature_key, feature_value)
			 VALUES ($1, $2, $3)
			 ON CONFLICT (plan, feature_key) DO UPDATE SET feature_value=$3`,
			f.Plan, f.FeatureKey, f.FeatureValue)
	}
	OKMessage(c, "更新成功")
}

// GetPaymentConfigs 获取支付配置（管理员可看完整，用户看已启用的渠道列表）
func (h *PlanHandler) GetPaymentConfigs(c *gin.Context) {
	isAdmin := middleware.IsAdmin(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, channel, enabled, config FROM payment_configs ORDER BY channel`)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	var result []models.PaymentConfig
	for rows.Next() {
		var pc models.PaymentConfig
		var cfgBytes []byte
		if err := rows.Scan(&pc.ID, &pc.Channel, &pc.Enabled, &cfgBytes); err != nil {
			continue
		}
		if cfgBytes != nil {
			json.Unmarshal(cfgBytes, &pc.Config)
		}
		// 非管理员隐藏敏感字段（基于 key 名称通用脱敏，覆盖 api_key / client_secret / app_private_key 等）
		if !isAdmin && pc.Config != nil {
			sanitized := make(map[string]interface{})
			for k, v := range pc.Config {
				if isSensitiveKey(k) {
					s, ok := v.(string)
					if !ok {
						continue
					}
					if len(s) > 6 {
						sanitized[k] = s[:3] + "****" + s[len(s)-3:]
					} else {
						sanitized[k] = "****"
					}
				}
			}
			pc.Config = sanitized
		}
		result = append(result, pc)
	}
	if result == nil {
		result = []models.PaymentConfig{}
	}
	c.JSON(http.StatusOK, result)
}

// isSensitiveKey 判断支付配置字段是否为敏感凭证，需在公开响应中脱敏。
func isSensitiveKey(k string) bool {
	lk := strings.ToLower(k)
	if strings.Contains(lk, "public") {
		return false
	}
	if strings.Contains(lk, "secret") || strings.Contains(lk, "private") ||
		strings.Contains(lk, "password") || strings.Contains(lk, "token") ||
		strings.Contains(lk, "cert") {
		return true
	}
	if strings.HasSuffix(lk, "_key") && !strings.Contains(lk, "publishable") {
		return true
	}
	return false
}

// UpdatePaymentConfig 管理员更新支付渠道配置
func (h *PlanHandler) UpdatePaymentConfig(c *gin.Context) {
	var req struct {
		Channel string                 `json:"channel" binding:"required"`
		Enabled bool                   `json:"enabled"`
		Config  map[string]interface{} `json:"config"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}

	cfgBytes, _ := json.Marshal(req.Config)

	_, err := database.Pool.Exec(context.Background(),
		`INSERT INTO payment_configs (channel, enabled, config)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (channel) DO UPDATE SET enabled=$2, config=$3, updated_at=NOW()`,
		req.Channel, req.Enabled, string(cfgBytes))
	if err != nil {
		Error(c, http.StatusInternalServerError, "配置保存失败")
		return
	}
	Audit(c, "admin.payment_config.update", "payment_config", req.Channel, map[string]interface{}{"enabled": req.Enabled})
	OKMessage(c, "配置已保存")
}

// GetOrders 获取订单列表（管理员看所有，用户看自己的）
func (h *PlanHandler) GetOrders(c *gin.Context) {
	userID := middleware.GetUserID(c)
	isAdmin := middleware.IsAdmin(c)

	query := `SELECT o.id, o.user_id, o.plan, o.period, o.amount, o.currency, o.channel, o.status, o.paid_at, o.created_at,
	          u.email as user_email, u.name as user_name
	          FROM orders o JOIN users u ON o.user_id = u.id`
	var args []interface{}

	if !isAdmin {
		query += ` WHERE o.user_id = $1`
		args = append(args, userID)
	}
	query += ` ORDER BY o.created_at DESC`

	rows, err := database.Pool.Query(context.Background(), query, args...)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	type OrderWithUser struct {
		models.Order
		UserEmail string `json:"user_email,omitempty"`
		UserName  string `json:"user_name,omitempty"`
	}

	var orders []OrderWithUser
	for rows.Next() {
		var o OrderWithUser
		var paidAt *time.Time
		if err := rows.Scan(&o.ID, &o.UserID, &o.Plan, &o.Period, &o.Amount, &o.Currency, &o.Channel,
			&o.Status, &paidAt, &o.CreatedAt, &o.UserEmail, &o.UserName); err != nil {
			continue
		}
		o.PaidAt = paidAt
		orders = append(orders, o)
	}
	if orders == nil {
		orders = []OrderWithUser{}
	}
	c.JSON(http.StatusOK, orders)
}

// CreateOrder 创建订单。订单只进入 pending 状态，套餐升级必须由支付回调或管理员确认触发。
func (h *PlanHandler) CreateOrder(c *gin.Context) {
	userID := middleware.GetUserID(c)
	tenantID := middleware.GetTenantID(c)

	var req struct {
		Plan    string `json:"plan" binding:"required"`
		Channel string `json:"channel" binding:"required"`
		Period  string `json:"period"` // monthly（默认）/ yearly
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	if req.Period == "" {
		req.Period = "monthly"
	}
	if req.Period != "monthly" && req.Period != "yearly" {
		Error(c, http.StatusBadRequest, "付费周期无效")
		return
	}

	// 检查等级是否有效
	if req.Plan != "pro" && req.Plan != "enterprise" {
		Error(c, http.StatusBadRequest, "等级无效")
		return
	}
	if req.Channel != "stripe" && req.Channel != "creditcard" {
		Error(c, http.StatusBadRequest, "该支付渠道尚未接入真实收银台")
		return
	}

	var enabled bool
	err := database.Pool.QueryRow(context.Background(),
		`SELECT enabled FROM payment_configs WHERE channel=$1`, req.Channel).Scan(&enabled)
	if err != nil || !enabled {
		Error(c, http.StatusBadRequest, "支付渠道不可用")
		return
	}

	priceKey := "price_monthly"
	if req.Period == "yearly" {
		priceKey = "price_yearly"
	}
	var amount float64
	_ = priceKey
	if err := database.Pool.QueryRow(context.Background(),
		`SELECT amount FROM plan_prices WHERE plan=$1 AND period=$2 AND currency='CNY' AND active=TRUE`,
		req.Plan, req.Period).Scan(&amount); err != nil || amount <= 0 {
		Error(c, http.StatusBadRequest, "套餐价格配置无效")
		return
	}

	var order models.Order
	err = database.Pool.QueryRow(context.Background(),
		`INSERT INTO orders (user_id, tenant_id, plan, period, amount, currency, channel, status)
		 VALUES ($1, $2, $3, $4, $5, 'CNY', $6, 'pending')
		 RETURNING id, user_id, plan, period, amount, currency, channel, status, paid_at, created_at`,
		userID, tenantID, req.Plan, req.Period, amount, req.Channel).
		Scan(&order.ID, &order.UserID, &order.Plan, &order.Period, &order.Amount, &order.Currency,
			&order.Channel, &order.Status, &order.PaidAt, &order.CreatedAt)
	if err != nil {
		Error(c, http.StatusInternalServerError, "创建订单失败")
		return
	}

	checkoutURL := ""
	if req.Channel == "stripe" || req.Channel == "creditcard" {
		checkoutURL, err = h.createStripeCheckout(c.Request.Context(), req.Channel, order.ID, req.Plan, req.Period, amount, "CNY")
		if err != nil {
			_, _ = database.Pool.Exec(c.Request.Context(), `UPDATE orders SET status='failed',updated_at=NOW() WHERE id=$1`, order.ID)
			Error(c, http.StatusBadGateway, "create payment checkout failed")
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"id": order.ID, "user_id": order.UserID, "plan": order.Plan, "period": order.Period, "amount": order.Amount, "currency": order.Currency, "channel": order.Channel, "status": order.Status, "created_at": order.CreatedAt, "checkout_url": checkoutURL})
}

func (h *PlanHandler) createStripeCheckout(ctx context.Context, channel, orderID, plan, period string, amount float64, currency string) (string, error) {
	var cfgBytes []byte
	if err := database.Pool.QueryRow(ctx, `SELECT config FROM payment_configs WHERE channel=$1 AND enabled=TRUE`, channel).Scan(&cfgBytes); err != nil {
		return "", err
	}
	var cfg map[string]interface{}
	if json.Unmarshal(cfgBytes, &cfg) != nil {
		return "", fmt.Errorf("invalid stripe config")
	}
	secretKey, _ := cfg["secret_key"].(string)
	if secretKey == "" {
		secretKey, _ = cfg["api_key"].(string)
	}
	successURL, _ := cfg["success_url"].(string)
	cancelURL, _ := cfg["cancel_url"].(string)
	if secretKey == "" || successURL == "" || cancelURL == "" {
		return "", fmt.Errorf("stripe configuration incomplete")
	}
	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", successURL)
	form.Set("cancel_url", cancelURL)
	form.Set("client_reference_id", orderID)
	form.Set("metadata[order_id]", orderID)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", strings.ToLower(currency))
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(int64(amount*100+0.5), 10))
	form.Set("line_items[0][price_data][product_data][name]", "TelegramBotHub "+plan+" "+period)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.stripe.com/v1/checkout/sessions", strings.NewReader(form.Encode()))
	req.Header.Set("Authorization", "Bearer "+secretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var result struct{ ID, URL string }
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil || resp.StatusCode/100 != 2 || result.ID == "" || result.URL == "" {
		return "", fmt.Errorf("stripe checkout returned %d", resp.StatusCode)
	}
	_, err = database.Pool.Exec(ctx, `UPDATE orders SET provider_session_id=$2,checkout_url=$3,expires_at=NOW()+INTERVAL '24 hours',updated_at=NOW() WHERE id=$1`, orderID, result.ID, result.URL)
	return result.URL, err
}

type paymentCallbackPayload struct {
	OrderID       string  `json:"order_id" binding:"required"`
	ExternalRef   string  `json:"external_ref"`
	Amount        float64 `json:"amount" binding:"required"`
	Currency      string  `json:"currency"`
	Status        string  `json:"status" binding:"required"`
	PaidAt        *string `json:"paid_at"`
	TransactionID string  `json:"transaction_id"`
}

// PaymentCallback receives provider callbacks. The request body must be signed with
// HMAC-SHA256 using payment_configs.config.webhook_secret for the channel.
func (h *PlanHandler) PaymentCallback(c *gin.Context) {
	channel := c.Param("channel")

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		Error(c, http.StatusBadRequest, "读取回调失败")
		return
	}
	if channel == "stripe" || channel == "creditcard" {
		h.stripeCallback(c, channel, body)
		return
	}

	secret, err := h.paymentWebhookSecret(channel)
	if err != nil || secret == "" {
		Error(c, http.StatusForbidden, "支付渠道未配置回调密钥")
		return
	}
	if !validPaymentSignature(body, secret, c.GetHeader("X-Payment-Signature")) {
		Error(c, http.StatusForbidden, "支付回调签名无效")
		return
	}

	var req paymentCallbackPayload
	if err := json.Unmarshal(body, &req); err != nil {
		Error(c, http.StatusBadRequest, "回调参数无效")
		return
	}
	if req.Currency == "" {
		req.Currency = "CNY"
	}
	if req.Status != "paid" {
		OKMessage(c, "ignored")
		return
	}

	if err := h.markOrderPaid(c, channel, req); err != nil {
		Error(c, http.StatusBadRequest, err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *PlanHandler) stripeCallback(c *gin.Context, channel string, body []byte) {
	secret, err := h.paymentWebhookSecret(channel)
	if err != nil || !validStripeSignature(body, secret, c.GetHeader("Stripe-Signature"), time.Now()) {
		Error(c, http.StatusForbidden, "invalid Stripe signature")
		return
	}
	var event struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID              string            `json:"id"`
				PaymentIntent   string            `json:"payment_intent"`
				PaymentStatus   string            `json:"payment_status"`
				AmountTotal     int64             `json:"amount_total"`
				Currency        string            `json:"currency"`
				ClientReference string            `json:"client_reference_id"`
				Metadata        map[string]string `json:"metadata"`
			} `json:"object"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &event) != nil || event.ID == "" {
		Error(c, http.StatusBadRequest, "invalid Stripe event")
		return
	}
	digest := sha256.Sum256(body)
	if commerceOrderID := event.Data.Object.Metadata["commerce_order_id"]; commerceOrderID != "" {
		var commerceEventID string
		err = database.Pool.QueryRow(c.Request.Context(), `INSERT INTO commerce_payment_events(provider,event_id,event_type,payload_sha256) VALUES('stripe',$1,$2,$3) ON CONFLICT(provider,event_id) DO NOTHING RETURNING id`, event.ID, event.Type, hex.EncodeToString(digest[:])).Scan(&commerceEventID)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"received": true, "duplicate": true})
			return
		}
		if event.Type != "checkout.session.completed" || event.Data.Object.PaymentStatus != "paid" {
			_, _ = database.Pool.Exec(c.Request.Context(), `UPDATE commerce_payment_events SET status='ignored',processed_at=NOW() WHERE id=$1`, commerceEventID)
			c.JSON(http.StatusOK, gin.H{"received": true})
			return
		}
		_, err = NewCommerceHandler().service.MarkPaid(c.Request.Context(), commerceOrderID, channel, event.Data.Object.PaymentIntent, event.Data.Object.AmountTotal, event.Data.Object.Currency)
		if err != nil {
			_, _ = database.Pool.Exec(c.Request.Context(), `UPDATE commerce_payment_events SET status='failed',error=$2,processed_at=NOW() WHERE id=$1`, commerceEventID, err.Error())
			Error(c, http.StatusBadRequest, err.Error())
			return
		}
		_, _ = database.Pool.Exec(c.Request.Context(), `UPDATE commerce_payment_events SET status='processed',order_id=$2,processed_at=NOW() WHERE id=$1`, commerceEventID, commerceOrderID)
		c.JSON(http.StatusOK, gin.H{"received": true})
		return
	}
	var paymentEventID string
	err = database.Pool.QueryRow(c.Request.Context(), `INSERT INTO payment_events(provider,event_id,event_type,payload_sha256) VALUES('stripe',$1,$2,$3) ON CONFLICT(provider,event_id) DO NOTHING RETURNING id`, event.ID, event.Type, hex.EncodeToString(digest[:])).Scan(&paymentEventID)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"received": true, "duplicate": true})
		return
	}
	if event.Type != "checkout.session.completed" || event.Data.Object.PaymentStatus != "paid" {
		_, _ = database.Pool.Exec(c.Request.Context(), `UPDATE payment_events SET status='ignored',processed_at=NOW() WHERE id=$1`, paymentEventID)
		c.JSON(http.StatusOK, gin.H{"received": true})
		return
	}
	orderID := event.Data.Object.Metadata["order_id"]
	if orderID == "" {
		orderID = event.Data.Object.ClientReference
	}
	payload := paymentCallbackPayload{OrderID: orderID, Amount: float64(event.Data.Object.AmountTotal) / 100, Currency: strings.ToUpper(event.Data.Object.Currency), Status: "paid", ExternalRef: event.Data.Object.ID, TransactionID: event.Data.Object.PaymentIntent}
	if err = h.markOrderPaid(c, channel, payload); err != nil {
		_, _ = database.Pool.Exec(c.Request.Context(), `UPDATE payment_events SET status='failed',error=$2,processed_at=NOW() WHERE id=$1`, paymentEventID, err.Error())
		Error(c, http.StatusBadRequest, err.Error())
		return
	}
	_, _ = database.Pool.Exec(c.Request.Context(), `UPDATE payment_events SET status='processed',order_id=$2,processed_at=NOW() WHERE id=$1`, paymentEventID, orderID)
	c.JSON(http.StatusOK, gin.H{"received": true})
}

func validStripeSignature(body []byte, secret, header string, now time.Time) bool {
	var timestamp int64
	var signatures []string
	for _, part := range strings.Split(header, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		if key == "t" {
			timestamp, _ = strconv.ParseInt(value, 10, 64)
		} else if key == "v1" {
			signatures = append(signatures, value)
		}
	}
	if secret == "" || timestamp == 0 || len(signatures) == 0 || now.Sub(time.Unix(timestamp, 0)) > 5*time.Minute || time.Unix(timestamp, 0).Sub(now) > 5*time.Minute {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%d.", timestamp)
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	for _, signature := range signatures {
		if hmac.Equal([]byte(expected), []byte(signature)) {
			return true
		}
	}
	return false
}

func (h *PlanHandler) paymentWebhookSecret(channel string) (string, error) {
	var cfgBytes []byte
	var enabled bool
	if err := database.Pool.QueryRow(context.Background(),
		`SELECT enabled, config FROM payment_configs WHERE channel=$1`, channel).Scan(&enabled, &cfgBytes); err != nil {
		return "", err
	}
	if !enabled {
		return "", fmt.Errorf("payment channel disabled")
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
		return "", err
	}
	secret, _ := cfg["webhook_secret"].(string)
	return secret, nil
}

func validPaymentSignature(body []byte, secret, signature string) bool {
	if secret == "" || signature == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

func (h *PlanHandler) markOrderPaid(c *gin.Context, channel string, req paymentCallbackPayload) error {
	tx, err := database.Pool.Begin(context.Background())
	if err != nil {
		return fmt.Errorf("创建事务失败")
	}
	defer tx.Rollback(context.Background())

	var userID, tenantID, plan, period, currentStatus, currency string
	var amount float64
	err = tx.QueryRow(context.Background(),
		`SELECT user_id,tenant_id, plan, period, amount::float8, currency, status
		 FROM orders
		 WHERE id=$1 AND channel=$2
		 FOR UPDATE`, req.OrderID, channel).Scan(&userID, &tenantID, &plan, &period, &amount, &currency, &currentStatus)
	if err != nil {
		return fmt.Errorf("订单不存在")
	}
	if currentStatus == "paid" {
		return tx.Commit(context.Background())
	}
	if currentStatus != "pending" {
		return fmt.Errorf("订单状态不可支付")
	}
	if req.Currency != currency {
		return fmt.Errorf("订单币种不匹配")
	}
	if req.Amount != amount {
		return fmt.Errorf("订单金额不匹配")
	}

	paidAt := time.Now()
	if req.PaidAt != nil && *req.PaidAt != "" {
		if parsed, err := time.Parse(time.RFC3339, *req.PaidAt); err == nil {
			paidAt = parsed
		}
	}

	if _, err := tx.Exec(context.Background(),
		`UPDATE orders SET status='paid',paid_at=$2,provider_transaction_id=NULLIF($3,''),updated_at=NOW() WHERE id=$1`,
		req.OrderID, paidAt, req.TransactionID); err != nil {
		return fmt.Errorf("更新订单失败")
	}

	// 计算会员期限：月付 +30 天，年付 +365 天。
	// 同等级续费且未过期 → 从原到期时间顺延；升级/首购/已过期 → 从支付时间起算。
	duration := 30 * 24 * time.Hour
	if period == "yearly" {
		duration = 365 * 24 * time.Hour
	}
	var curPlan string
	var curExpires *time.Time
	_ = tx.QueryRow(context.Background(),
		`SELECT plan, plan_expires_at FROM users WHERE id=$1`, userID).Scan(&curPlan, &curExpires)
	base := paidAt
	if curPlan == plan && curExpires != nil && curExpires.After(paidAt) {
		base = *curExpires
	}
	expiresAt := base.Add(duration)

	if _, err := tx.Exec(context.Background(),
		`UPDATE users SET plan=$2, plan_expires_at=$3, updated_at=NOW() WHERE id=$1`,
		userID, plan, expiresAt); err != nil {
		return fmt.Errorf("升级套餐失败")
	}
	if _, err := tx.Exec(context.Background(), `UPDATE tenants SET plan=$2 WHERE id=$1`, tenantID, plan); err != nil {
		return fmt.Errorf("upgrade workspace failed")
	}
	_, err = tx.Exec(context.Background(), `INSERT INTO subscriptions(tenant_id,plan,status,current_period_start,current_period_end,billing_period,currency)
		VALUES($1,$2,'active',$3,$4,$5,$6) ON CONFLICT(tenant_id) DO UPDATE SET plan=EXCLUDED.plan,status='active',current_period_start=EXCLUDED.current_period_start,current_period_end=EXCLUDED.current_period_end,billing_period=EXCLUDED.billing_period,currency=EXCLUDED.currency,updated_at=NOW()`, tenantID, plan, paidAt, expiresAt, period, currency)
	if err != nil {
		return fmt.Errorf("update subscription failed")
	}
	invoiceNumber := "TBH-" + paidAt.UTC().Format("20060102") + "-" + strings.ToUpper(strings.ReplaceAll(req.OrderID[:8], "-", ""))
	if _, err = tx.Exec(context.Background(), `INSERT INTO invoices(tenant_id,order_id,invoice_number,status,amount,currency,period_start,period_end,paid_at,metadata) VALUES($1,$2,$3,'paid',$4,$5,$6,$7,$6,jsonb_build_object('plan',$8,'period',$9)) ON CONFLICT(order_id) DO NOTHING`, tenantID, req.OrderID, invoiceNumber, amount, currency, paidAt, expiresAt, plan, period); err != nil {
		return fmt.Errorf("create invoice failed")
	}

	if err := tx.Commit(context.Background()); err != nil {
		return fmt.Errorf("提交事务失败")
	}

	Audit(c, "payment.order.paid", "order", req.OrderID, map[string]interface{}{
		"channel":        channel,
		"plan":           plan,
		"period":         period,
		"expires_at":     expiresAt.Format(time.RFC3339),
		"external_ref":   req.ExternalRef,
		"transaction_id": req.TransactionID,
	})
	return nil
}

func (h *PlanHandler) BillingOverview(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	var subscription gin.H
	var plan, status, period, currency string
	var start, end *time.Time
	var cancel bool
	if database.Pool.QueryRow(c.Request.Context(), `SELECT plan,status,billing_period,currency,current_period_start,current_period_end,cancel_at_period_end FROM subscriptions WHERE tenant_id=$1`, tenantID).Scan(&plan, &status, &period, &currency, &start, &end, &cancel) == nil {
		subscription = gin.H{"plan": plan, "status": status, "billing_period": period, "currency": currency, "current_period_start": start, "current_period_end": end, "cancel_at_period_end": cancel}
	}
	rows, err := database.Pool.Query(c.Request.Context(), `SELECT id,invoice_number,status,amount::float8,currency,period_start,period_end,issued_at,paid_at FROM invoices WHERE tenant_id=$1 ORDER BY issued_at DESC LIMIT 50`, tenantID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "query billing failed")
		return
	}
	defer rows.Close()
	invoices := make([]gin.H, 0)
	for rows.Next() {
		var id, number, invoiceStatus, invoiceCurrency string
		var amount float64
		var periodStart, periodEnd, paidAt *time.Time
		var issuedAt time.Time
		if rows.Scan(&id, &number, &invoiceStatus, &amount, &invoiceCurrency, &periodStart, &periodEnd, &issuedAt, &paidAt) == nil {
			invoices = append(invoices, gin.H{"id": id, "invoice_number": number, "status": invoiceStatus, "amount": amount, "currency": invoiceCurrency, "period_start": periodStart, "period_end": periodEnd, "issued_at": issuedAt, "paid_at": paidAt})
		}
	}
	c.JSON(http.StatusOK, gin.H{"subscription": subscription, "invoices": invoices})
}

func (h *PlanHandler) CancelSubscription(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionAdmin) {
		return
	}
	tag, err := database.Pool.Exec(c.Request.Context(), `UPDATE subscriptions SET cancel_at_period_end=TRUE,cancelled_at=NOW(),updated_at=NOW() WHERE tenant_id=$1 AND status='active'`, middleware.GetTenantID(c))
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, http.StatusNotFound, "active subscription not found")
		return
	}
	Audit(c, "billing.subscription.cancel", "subscription", middleware.GetTenantID(c), nil)
	OKMessage(c, "subscription will cancel at period end")
}

func (h *PlanHandler) UpdatePlanPrices(c *gin.Context) {
	var req struct {
		Prices []struct {
			Plan, Period, Currency string
			Amount                 float64
			Active                 bool
		} `json:"prices" binding:"required"`
	}
	if c.ShouldBindJSON(&req) != nil {
		Error(c, http.StatusBadRequest, "invalid prices")
		return
	}
	tx, err := database.Pool.Begin(c.Request.Context())
	if err != nil {
		Error(c, http.StatusInternalServerError, "update prices failed")
		return
	}
	defer tx.Rollback(c.Request.Context())
	for _, price := range req.Prices {
		if (price.Plan != "free" && price.Plan != "pro" && price.Plan != "enterprise") || (price.Period != "monthly" && price.Period != "yearly") || len(price.Currency) != 3 || price.Amount < 0 {
			Error(c, http.StatusBadRequest, "invalid price")
			return
		}
		_, err = tx.Exec(c.Request.Context(), `INSERT INTO plan_prices(plan,period,currency,amount,active) VALUES($1,$2,UPPER($3),$4,$5) ON CONFLICT(plan,period,currency) DO UPDATE SET amount=EXCLUDED.amount,active=EXCLUDED.active`, price.Plan, price.Period, price.Currency, price.Amount, price.Active)
		if err != nil {
			Error(c, http.StatusInternalServerError, "update prices failed")
			return
		}
	}
	if tx.Commit(c.Request.Context()) != nil {
		Error(c, http.StatusInternalServerError, "update prices failed")
		return
	}
	Audit(c, "admin.billing.prices.update", "plan_prices", "all", map[string]interface{}{"count": len(req.Prices)})
	OKMessage(c, "prices updated")
}
