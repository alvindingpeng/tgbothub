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

	c.JSON(http.StatusOK, order)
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
		`UPDATE orders SET status='paid', paid_at=$2 WHERE id=$1`,
		req.OrderID, paidAt); err != nil {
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
