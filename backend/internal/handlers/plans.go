package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}
	defer rows.Close()

	plansMap := make(map[string]map[string]string)
	planOrder := []string{"trial", "silver", "gold"}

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
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	for _, f := range req.Features {
		database.Pool.Exec(context.Background(),
			`INSERT INTO plan_features (plan, feature_key, feature_value)
			 VALUES ($1, $2, $3)
			 ON CONFLICT (plan, feature_key) DO UPDATE SET feature_value=$3`,
			f.Plan, f.FeatureKey, f.FeatureValue)
	}
	c.JSON(http.StatusOK, gin.H{"message": "更新成功"})
}

// GetPaymentConfigs 获取支付配置（管理员可看完整，用户看已启用的渠道列表）
func (h *PlanHandler) GetPaymentConfigs(c *gin.Context) {
	isAdmin := middleware.IsAdmin(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, channel, enabled, config FROM payment_configs ORDER BY channel`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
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
		// 非管理员隐藏敏感字段
		if !isAdmin && pc.Config != nil {
			sanitized := make(map[string]interface{})
			for k, v := range pc.Config {
				if k == "app_id" || k == "merchant_id" || k == "public_key" {
					s := v.(string)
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

// UpdatePaymentConfig 管理员更新支付渠道配置
func (h *PlanHandler) UpdatePaymentConfig(c *gin.Context) {
	var req struct {
		Channel string                 `json:"channel" binding:"required"`
		Enabled bool                   `json:"enabled"`
		Config  map[string]interface{} `json:"config"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	cfgBytes, _ := json.Marshal(req.Config)

	_, err := database.Pool.Exec(context.Background(),
		`INSERT INTO payment_configs (channel, enabled, config)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (id) DO UPDATE SET enabled=$2, config=$3, updated_at=NOW()
		 WHERE payment_configs.channel = $1`,
		req.Channel, req.Enabled, string(cfgBytes))
	if err != nil {
		// Fallback: try INSERT without conflict handling
		database.Pool.Exec(context.Background(),
			`UPDATE payment_configs SET enabled=$2, config=$3, updated_at=NOW() WHERE channel=$1`,
			req.Channel, req.Enabled, string(cfgBytes))
	}
	c.JSON(http.StatusOK, gin.H{"message": "配置已保存"})
}

// GetOrders 获取订单列表（管理员看所有，用户看自己的）
func (h *PlanHandler) GetOrders(c *gin.Context) {
	userID := middleware.GetUserID(c)
	isAdmin := middleware.IsAdmin(c)

	query := `SELECT o.id, o.user_id, o.plan, o.amount, o.currency, o.channel, o.status, o.paid_at, o.created_at,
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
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
		var paidAt *interface{}
		if isAdmin {
			if err := rows.Scan(&o.ID, &o.UserID, &o.Plan, &o.Amount, &o.Currency, &o.Channel,
				&o.Status, &paidAt, &o.CreatedAt, &o.UserEmail, &o.UserName); err != nil {
				continue
			}
		} else {
			if err := rows.Scan(&o.ID, &o.UserID, &o.Plan, &o.Amount, &o.Currency, &o.Channel,
				&o.Status, &paidAt, &o.CreatedAt, &o.UserEmail, &o.UserName); err != nil {
				continue
			}
		}
		orders = append(orders, o)
	}
	if orders == nil {
		orders = []OrderWithUser{}
	}
	c.JSON(http.StatusOK, orders)
}

// CreateOrder 创建订单（模拟支付）
func (h *PlanHandler) CreateOrder(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req struct {
		Plan    string  `json:"plan" binding:"required"`
		Amount  float64 `json:"amount"`
		Channel string  `json:"channel" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数无效"})
		return
	}

	// 检查等级是否有效
	if req.Plan != "silver" && req.Plan != "gold" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "等级无效"})
		return
	}

	// 获取价格
	if req.Amount == 0 {
		suffix := "monthly"
		database.Pool.QueryRow(context.Background(),
			`SELECT feature_value FROM plan_features WHERE plan=$1 AND feature_key=$2`,
			req.Plan, "price_"+suffix).Scan(&req.Amount)
	}

	var order models.Order
	err := database.Pool.QueryRow(context.Background(),
		`INSERT INTO orders (user_id, plan, amount, currency, channel, status)
		 VALUES ($1, $2, $3, 'CNY', $4, 'paid')
		 RETURNING id, user_id, plan, amount, currency, channel, status, paid_at, created_at`,
		userID, req.Plan, req.Amount, req.Channel).
		Scan(&order.ID, &order.UserID, &order.Plan, &order.Amount, &order.Currency,
			&order.Channel, &order.Status, &order.PaidAt, &order.CreatedAt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建订单失败"})
		return
	}

	// 自动升级用户等级
	database.Pool.Exec(context.Background(),
		`UPDATE users SET plan=$2, updated_at=NOW() WHERE id=$1`,
		userID, req.Plan)

	c.JSON(http.StatusOK, order)
}

// 避免未使用导入
var _ = strconv.Itoa
