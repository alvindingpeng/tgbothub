package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/commerce"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
)

type CommerceHandler struct{ service commerce.Service }

func NewCommerceHandler() *CommerceHandler {
	return &CommerceHandler{service: commerce.Service{DB: database.Pool}}
}

func commerceScope(c *gin.Context) (string, int64, bool) {
	botID := c.Param("id")
	chatID, err := parseChatID(c.Param("chatId"))
	if err != nil || !AuthorizeChat(c, middleware.GetUserID(c), botID, chatID) {
		if err != nil {
			Error(c, http.StatusBadRequest, "chat_id 无效")
		}
		return "", 0, false
	}
	return botID, chatID, true
}
func parseChatID(v string) (int64, error) { return strconv.ParseInt(v, 10, 64) }

func (h *CommerceHandler) Store(c *gin.Context) {
	botID, chatID, ok := commerceScope(c)
	if !ok {
		return
	}
	tenantID := middleware.GetTenantID(c)
	var name, currency string
	var enabled bool
	err := database.Pool.QueryRow(c, `INSERT INTO commerce_stores(tenant_id,bot_id,chat_id) VALUES($1,$2,$3) ON CONFLICT(tenant_id,bot_id,chat_id) DO UPDATE SET updated_at=NOW() RETURNING name,currency,enabled`, tenantID, botID, chatID).Scan(&name, &currency, &enabled)
	if err != nil {
		Error(c, 500, "加载商城失败")
		return
	}
	c.JSON(200, gin.H{"name": name, "currency": currency, "enabled": enabled})
}

func (h *CommerceHandler) UpdateStore(c *gin.Context) {
	botID, chatID, ok := commerceScope(c)
	if !ok || !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var req struct {
		Name     string `json:"name"`
		Currency string `json:"currency"`
		Enabled  bool   `json:"enabled"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Name) == "" || len(req.Currency) != 3 {
		Error(c, 400, "商城参数无效")
		return
	}
	_, err := database.Pool.Exec(c, `INSERT INTO commerce_stores(tenant_id,bot_id,chat_id,name,currency,enabled) VALUES($1,$2,$3,$4,UPPER($5),$6) ON CONFLICT(tenant_id,bot_id,chat_id) DO UPDATE SET name=$4,currency=UPPER($5),enabled=$6,updated_at=NOW()`, middleware.GetTenantID(c), botID, chatID, strings.TrimSpace(req.Name), req.Currency, req.Enabled)
	if err != nil {
		Error(c, 500, "保存商城失败")
		return
	}
	Audit(c, "commerce.store.update", "commerce_store", botID, gin.H{"chat_id": chatID})
	OKMessage(c, "商城已保存")
}

func (h *CommerceHandler) Categories(c *gin.Context) {
	botID, chatID, ok := commerceScope(c)
	if !ok {
		return
	}
	rows, err := database.Pool.Query(c, `SELECT cat.id,cat.name,cat.sort_order,cat.enabled FROM commerce_categories cat JOIN commerce_stores s ON s.id=cat.store_id WHERE s.tenant_id=$1 AND s.bot_id=$2 AND s.chat_id=$3 ORDER BY cat.sort_order,cat.created_at`, middleware.GetTenantID(c), botID, chatID)
	if err != nil {
		Error(c, 500, "查询分类失败")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, name string
		var sort int
		var enabled bool
		if rows.Scan(&id, &name, &sort, &enabled) == nil {
			items = append(items, gin.H{"id": id, "name": name, "sort_order": sort, "enabled": enabled})
		}
	}
	c.JSON(200, items)
}
func (h *CommerceHandler) CreateCategory(c *gin.Context) {
	botID, chatID, ok := commerceScope(c)
	if !ok || !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var req struct {
		Name string `json:"name"`
		Sort int    `json:"sort_order"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Name) == "" {
		Error(c, 400, "分类名称不能为空")
		return
	}
	var id string
	err := database.Pool.QueryRow(c, `WITH s AS (INSERT INTO commerce_stores(tenant_id,bot_id,chat_id) VALUES($1,$2,$3) ON CONFLICT(tenant_id,bot_id,chat_id) DO UPDATE SET updated_at=NOW() RETURNING id) INSERT INTO commerce_categories(tenant_id,store_id,name,sort_order) SELECT $1,id,$4,$5 FROM s RETURNING id`, middleware.GetTenantID(c), botID, chatID, strings.TrimSpace(req.Name), req.Sort).Scan(&id)
	if err != nil {
		Error(c, 500, "创建分类失败")
		return
	}
	Audit(c, "commerce.category.create", "commerce_category", id, nil)
	c.JSON(201, gin.H{"id": id})
}

func (h *CommerceHandler) Products(c *gin.Context) {
	botID, chatID, ok := commerceScope(c)
	if !ok {
		return
	}
	rows, err := database.Pool.Query(c, `SELECT p.id,p.name,p.description,p.price::float8,p.currency,p.status,p.per_user_limit,p.category_id,COALESCE(cat.name,''),COUNT(i.id) FILTER(WHERE i.status='available') FROM commerce_products p JOIN commerce_stores s ON s.id=p.store_id LEFT JOIN commerce_categories cat ON cat.id=p.category_id LEFT JOIN commerce_inventory_items i ON i.product_id=p.id WHERE s.tenant_id=$1 AND s.bot_id=$2 AND s.chat_id=$3 GROUP BY p.id,cat.name ORDER BY p.created_at DESC`, middleware.GetTenantID(c), botID, chatID)
	if err != nil {
		Error(c, 500, "查询商品失败")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, name, desc, currency, status, catName string
		var catID *string
		var price float64
		var limit, stock int
		if rows.Scan(&id, &name, &desc, &price, &currency, &status, &limit, &catID, &catName, &stock) == nil {
			items = append(items, gin.H{"id": id, "name": name, "description": desc, "price": price, "currency": currency, "status": status, "per_user_limit": limit, "category_id": catID, "category_name": catName, "stock": stock})
		}
	}
	c.JSON(200, items)
}

func (h *CommerceHandler) CreateProduct(c *gin.Context) {
	botID, chatID, ok := commerceScope(c)
	if !ok || !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	var req struct {
		Name, Description, Currency, Status string
		CategoryID                          *string `json:"category_id"`
		Price                               float64 `json:"price"`
		Limit                               int     `json:"per_user_limit"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Name) == "" || req.Price <= 0 {
		Error(c, 400, "商品参数无效")
		return
	}
	if req.Status != "published" {
		req.Status = "draft"
	}
	if req.Currency == "" {
		req.Currency = "USD"
	}
	var id string
	err := database.Pool.QueryRow(c, `INSERT INTO commerce_products(tenant_id,store_id,category_id,name,description,price,currency,status,per_user_limit) SELECT $1,s.id,$4,$5,$6,$7,UPPER($8),$9,$10 FROM commerce_stores s WHERE s.tenant_id=$1 AND s.bot_id=$2 AND s.chat_id=$3 AND ($4::uuid IS NULL OR EXISTS(SELECT 1 FROM commerce_categories c WHERE c.id=$4 AND c.tenant_id=$1 AND c.store_id=s.id)) RETURNING id`, middleware.GetTenantID(c), botID, chatID, req.CategoryID, strings.TrimSpace(req.Name), req.Description, req.Price, req.Currency, req.Status, req.Limit).Scan(&id)
	if err != nil {
		Error(c, 400, "请先初始化商城并检查商品分类")
		return
	}
	Audit(c, "commerce.product.create", "commerce_product", id, nil)
	c.JSON(201, gin.H{"id": id})
}

func (h *CommerceHandler) UpdateProductStatus(c *gin.Context) {
	_, _, ok := commerceScope(c)
	if !ok || !AuthorizeWorkspace(c, PermissionPublish) {
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if c.ShouldBindJSON(&req) != nil || (req.Status != "published" && req.Status != "archived") {
		Error(c, 400, "商品状态无效")
		return
	}
	tag, err := database.Pool.Exec(c, `UPDATE commerce_products SET status=$3,updated_at=NOW() WHERE id=$1 AND tenant_id=$2`, c.Param("productId"), middleware.GetTenantID(c), req.Status)
	if err != nil || tag.RowsAffected() != 1 {
		Error(c, 404, "商品不存在")
		return
	}
	Audit(c, "commerce.product.status", "commerce_product", c.Param("productId"), gin.H{"status": req.Status})
	OKMessage(c, "商品状态已更新")
}

func (h *CommerceHandler) AddInventory(c *gin.Context) {
	_, _, ok := commerceScope(c)
	if !ok || !AuthorizeWorkspace(c, PermissionEdit) {
		return
	}
	productID := c.Param("productId")
	var req struct {
		Items []string `json:"items"`
	}
	if c.ShouldBindJSON(&req) != nil || len(req.Items) == 0 || len(req.Items) > 1000 {
		Error(c, 400, "库存数量必须为 1-1000")
		return
	}
	tenantID := middleware.GetTenantID(c)
	tx, err := database.Pool.Begin(c)
	if err != nil {
		Error(c, 500, "创建库存失败")
		return
	}
	defer tx.Rollback(c)
	added := 0
	for _, item := range req.Items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		cipher, e := middleware.EncryptToken(item)
		if e != nil {
			Error(c, 500, "加密库存失败")
			return
		}
		tag, e := tx.Exec(c, `INSERT INTO commerce_inventory_items(tenant_id,product_id,secret_ciphertext) SELECT $1,p.id,$3 FROM commerce_products p WHERE p.id=$2 AND p.tenant_id=$1`, tenantID, productID, cipher)
		if e != nil {
			Error(c, 400, "商品不存在")
			return
		}
		added += int(tag.RowsAffected())
	}
	if err = tx.Commit(c); err != nil {
		Error(c, 500, "保存库存失败")
		return
	}
	// 新库存优先补发已经付款但当时缺货的订单。
	rows, _ := database.Pool.Query(c, `SELECT id,channel,COALESCE(provider_transaction_id,''),ROUND(amount*100)::bigint,currency FROM commerce_orders WHERE tenant_id=$1 AND product_id=$2 AND status='paid_pending_stock' ORDER BY paid_at LIMIT $3`, tenantID, productID, added)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var orderID, channel, transactionID, currency string
			var cents int64
			if rows.Scan(&orderID, &channel, &transactionID, &cents, &currency) == nil {
				_, _ = h.service.MarkPaid(c, orderID, channel, transactionID, cents, currency)
			}
		}
	}
	Audit(c, "commerce.inventory.add", "commerce_product", productID, gin.H{"count": added})
	c.JSON(201, gin.H{"added": added})
}

func (h *CommerceHandler) Orders(c *gin.Context) {
	botID, chatID, ok := commerceScope(c)
	if !ok {
		return
	}
	rows, err := database.Pool.Query(c, `SELECT o.id,o.order_number,o.product_name,o.amount::float8,o.currency,o.status,o.delivery_status,o.telegram_user_id,o.telegram_username,o.created_at FROM commerce_orders o WHERE o.tenant_id=$1 AND o.bot_id=$2 AND o.chat_id=$3 ORDER BY o.created_at DESC LIMIT 100`, middleware.GetTenantID(c), botID, chatID)
	if err != nil {
		Error(c, 500, "查询订单失败")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, num, name, currency, status, delivery, username string
		var amount float64
		var tg int64
		var created time.Time
		if rows.Scan(&id, &num, &name, &amount, &currency, &status, &delivery, &tg, &username, &created) == nil {
			items = append(items, gin.H{"id": id, "order_number": num, "product_name": name, "amount": amount, "currency": currency, "status": status, "delivery_status": delivery, "telegram_user_id": tg, "telegram_username": username, "created_at": created})
		}
	}
	c.JSON(200, items)
}

func (h *CommerceHandler) StripeCallback(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		Error(c, 400, "读取回调失败")
		return
	}
	plan := NewPlanHandler()
	secret, err := plan.paymentWebhookSecret("stripe")
	if err != nil || !validStripeSignature(body, secret, c.GetHeader("Stripe-Signature"), time.Now()) {
		Error(c, 403, "invalid Stripe signature")
		return
	}
	var event struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID            string            `json:"id"`
				PaymentIntent string            `json:"payment_intent"`
				PaymentStatus string            `json:"payment_status"`
				Currency      string            `json:"currency"`
				AmountTotal   int64             `json:"amount_total"`
				Metadata      map[string]string `json:"metadata"`
			} `json:"object"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &event) != nil || event.ID == "" {
		Error(c, 400, "invalid Stripe event")
		return
	}
	sum := sha256.Sum256(body)
	var eventRow string
	err = database.Pool.QueryRow(c, `INSERT INTO commerce_payment_events(provider,event_id,payload_sha256) VALUES('stripe',$1,$2) ON CONFLICT(provider,event_id) DO NOTHING RETURNING id`, event.ID, hex.EncodeToString(sum[:])).Scan(&eventRow)
	if err != nil {
		c.JSON(200, gin.H{"received": true, "duplicate": true})
		return
	}
	if event.Type != "checkout.session.completed" || event.Data.Object.PaymentStatus != "paid" {
		_, _ = database.Pool.Exec(c, `UPDATE commerce_payment_events SET status='ignored',processed_at=NOW() WHERE id=$1`, eventRow)
		c.JSON(200, gin.H{"received": true})
		return
	}
	orderID := event.Data.Object.Metadata["commerce_order_id"]
	code, err := h.service.MarkPaid(c, orderID, "stripe", event.Data.Object.PaymentIntent, event.Data.Object.AmountTotal, event.Data.Object.Currency)
	if err != nil {
		_, _ = database.Pool.Exec(c, `UPDATE commerce_payment_events SET status='failed',error=$2,processed_at=NOW() WHERE id=$1`, eventRow, err.Error())
		Error(c, 400, err.Error())
		return
	}
	_, _ = database.Pool.Exec(c, `UPDATE commerce_payment_events SET status='processed',order_id=$2,processed_at=NOW() WHERE id=$1`, eventRow, orderID)
	c.JSON(200, gin.H{"received": true, "pickup_created": code != ""})
}
