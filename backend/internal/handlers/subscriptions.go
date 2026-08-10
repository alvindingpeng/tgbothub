package handlers

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/events"
	"github.com/telegrambothub/backend/internal/middleware"
)

// SubscriptionHandler R7 开放 API：事件订阅（webhook 推送）管理。
type SubscriptionHandler struct{}

func NewSubscriptionHandler() *SubscriptionHandler { return &SubscriptionHandler{} }

var validEventTypes = map[string]bool{
	events.EventMemberJoin:  true,
	events.EventMemberLeave: true,
	events.EventRuleMatched: true,
	events.EventMessage:     true,
	"*":                     true,
}

type subscriptionInfo struct {
	ID           string     `json:"id"`
	BotID        *string    `json:"bot_id"`
	Name         string     `json:"name"`
	URL          string     `json:"url"`
	HasSecret    bool       `json:"has_secret"` // 不回显 secret 本体
	Events       []string   `json:"events"`
	Enabled      bool       `json:"enabled"`
	FailCount    int        `json:"fail_count"`
	LastPushedAt *time.Time `json:"last_pushed_at"`
	LastError    string     `json:"last_error"`
	CreatedAt    time.Time  `json:"created_at"`
}

// ListSubscriptions 列出租户全部事件订阅（secret 不回显）。
func (h *SubscriptionHandler) ListSubscriptions(c *gin.Context) {
	userID := middleware.GetTenantID(c)

	rows, err := database.Pool.Query(context.Background(),
		`SELECT id, bot_id, name, url, (secret <> '') AS has_secret, events, enabled,
		        fail_count, last_pushed_at, last_error, created_at
		 FROM event_subscriptions WHERE tenant_id = $1 ORDER BY created_at DESC`, userID)
	if err != nil {
		Error(c, http.StatusInternalServerError, "查询失败")
		return
	}
	defer rows.Close()

	var subs []subscriptionInfo
	for rows.Next() {
		var s subscriptionInfo
		if err := rows.Scan(&s.ID, &s.BotID, &s.Name, &s.URL, &s.HasSecret, &s.Events,
			&s.Enabled, &s.FailCount, &s.LastPushedAt, &s.LastError, &s.CreatedAt); err != nil {
			continue
		}
		subs = append(subs, s)
	}
	if subs == nil {
		subs = []subscriptionInfo{}
	}
	c.JSON(http.StatusOK, subs)
}

func validateSubscriptionInput(urlStr string, eventList []string) string {
	u, err := url.Parse(urlStr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "url 必须是合法的 http(s) 地址"
	}
	host := strings.ToLower(u.Hostname())
	// SSRF 基线防护：禁止指向本机/内网元数据地址
	blocked := []string{"localhost", "127.", "0.0.0.0", "169.254.", "10.", "192.168."}
	for _, b := range blocked {
		if host == b || strings.HasPrefix(host, b) {
			return "url 不允许指向内网/本机地址"
		}
	}
	if strings.HasPrefix(host, "172.") {
		// 172.16.0.0 – 172.31.255.255
		parts := strings.Split(host, ".")
		if len(parts) >= 2 {
			if n := parts[1]; n >= "16" && n <= "31" && len(n) == 2 {
				return "url 不允许指向内网/本机地址"
			}
		}
	}
	if len(eventList) == 0 {
		return "至少订阅一种事件"
	}
	for _, e := range eventList {
		if !validEventTypes[e] {
			return "不支持的事件类型: " + e
		}
	}
	return ""
}

// CreateSubscription 创建事件订阅。
func (h *SubscriptionHandler) CreateSubscription(c *gin.Context) {
	userID := middleware.GetTenantID(c)

	var req struct {
		Name   string   `json:"name"`
		BotID  *string  `json:"bot_id"` // 空 = 全部 bot
		URL    string   `json:"url" binding:"required"`
		Secret string   `json:"secret"`
		Events []string `json:"events" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效: url/events 必填")
		return
	}
	if msg := validateSubscriptionInput(req.URL, req.Events); msg != "" {
		Error(c, http.StatusBadRequest, msg)
		return
	}
	if req.BotID != nil && *req.BotID != "" {
		if !AuthorizeBot(c, userID, *req.BotID) {
			return
		}
	} else {
		req.BotID = nil
	}

	// 配额：每租户最多 10 条订阅
	var count int
	database.Pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM event_subscriptions WHERE tenant_id = $1`, userID).Scan(&count)
	if count >= 10 {
		Error(c, http.StatusForbidden, "订阅数量已达上限（10 条）")
		return
	}

	var id string
	err := database.Pool.QueryRow(context.Background(),
		`INSERT INTO event_subscriptions (tenant_id, bot_id, name, url, secret, events)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		userID, req.BotID, req.Name, req.URL, req.Secret, req.Events).Scan(&id)
	if err != nil {
		Error(c, http.StatusInternalServerError, "创建失败")
		return
	}
	events.InvalidateCache()
	Audit(c, "subscription.create", "event_subscription", id, map[string]interface{}{"url": req.URL, "events": req.Events})
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

// UpdateSubscription 更新事件订阅（url/secret/events/enabled/name）。
func (h *SubscriptionHandler) UpdateSubscription(c *gin.Context) {
	userID := middleware.GetTenantID(c)
	subID := c.Param("id")

	var owner string
	if err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM event_subscriptions WHERE id = $1`, subID).Scan(&owner); err != nil || owner != userID {
		Error(c, http.StatusForbidden, "无权操作")
		return
	}

	var req struct {
		Name    *string  `json:"name"`
		URL     *string  `json:"url"`
		Secret  *string  `json:"secret"`
		Events  []string `json:"events"`
		Enabled *bool    `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	if req.URL != nil || req.Events != nil {
		checkURL := ""
		if req.URL != nil {
			checkURL = *req.URL
		} else {
			database.Pool.QueryRow(context.Background(),
				`SELECT url FROM event_subscriptions WHERE id = $1`, subID).Scan(&checkURL)
		}
		checkEvents := req.Events
		if checkEvents == nil {
			database.Pool.QueryRow(context.Background(),
				`SELECT events FROM event_subscriptions WHERE id = $1`, subID).Scan(&checkEvents)
		}
		if msg := validateSubscriptionInput(checkURL, checkEvents); msg != "" {
			Error(c, http.StatusBadRequest, msg)
			return
		}
	}

	// 动态拼 SET 子句（参数化，无注入风险）
	set := []string{"updated_at = NOW()"}
	args := []interface{}{subID}
	idx := 2
	add := func(col string, val interface{}) {
		set = append(set, col+" = $"+strconv.Itoa(idx))
		args = append(args, val)
		idx++
	}
	if req.Name != nil {
		add("name", *req.Name)
	}
	if req.URL != nil {
		add("url", *req.URL)
	}
	if req.Secret != nil {
		add("secret", *req.Secret)
	}
	if req.Events != nil {
		add("events", req.Events)
	}
	if req.Enabled != nil {
		add("enabled", *req.Enabled)
		if *req.Enabled {
			set = append(set, "fail_count = 0", "last_error = ''")
		}
	}

	_, err := database.Pool.Exec(context.Background(),
		`UPDATE event_subscriptions SET `+strings.Join(set, ", ")+` WHERE id = $1`, args...)
	if err != nil {
		Error(c, http.StatusInternalServerError, "更新失败")
		return
	}
	events.InvalidateCache()
	Audit(c, "subscription.update", "event_subscription", subID, nil)
	OKMessage(c, "ok")
}

// DeleteSubscription 删除事件订阅。
func (h *SubscriptionHandler) DeleteSubscription(c *gin.Context) {
	userID := middleware.GetTenantID(c)
	subID := c.Param("id")

	tag, err := database.Pool.Exec(context.Background(),
		`DELETE FROM event_subscriptions WHERE id = $1 AND tenant_id = $2`, subID, userID)
	if err != nil || tag.RowsAffected() == 0 {
		Error(c, http.StatusForbidden, "无权操作或不存在")
		return
	}
	events.InvalidateCache()
	Audit(c, "subscription.delete", "event_subscription", subID, nil)
	OKMessage(c, "已删除")
}

// TestSubscription 发送一条测试事件到订阅 URL（验证连通性与签名）。
func (h *SubscriptionHandler) TestSubscription(c *gin.Context) {
	userID := middleware.GetTenantID(c)
	subID := c.Param("id")

	var owner string
	if err := database.Pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM event_subscriptions WHERE id = $1`, subID).Scan(&owner); err != nil || owner != userID {
		Error(c, http.StatusForbidden, "无权操作")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := events.PushTest(ctx, database.Pool, subID); err != nil {
		Error(c, http.StatusBadGateway, "测试推送失败: "+err.Error())
		return
	}
	OKMessage(c, "测试事件推送成功（已收到 2xx 响应）")
}
