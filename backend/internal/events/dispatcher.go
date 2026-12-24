package events

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// R7 开放 API：事件订阅分发器。
//
// 群事件（成员加入/离开、规则命中、消息）按租户配置的订阅推送到外部 URL，
// 供企业系统（IM/CRM/数据平台）实时接入。特性：
//   - HMAC-SHA256 签名（header X-Signature: sha256=<hex>，与规则 webhook 动作一致）
//   - 异步推送，5s 超时，不阻塞消息处理主流程
//   - 订阅列表 30s 内存缓存，避免每条消息查库
//   - 连续失败 20 次自动停用订阅（防止长期打死目标端）

const (
	EventMemberJoin  = "member_join"
	EventMemberLeave = "member_leave"
	EventRuleMatched = "rule_matched"
	EventMessage     = "message"

	cacheTTL       = 30 * time.Second
	pushTimeout    = 5 * time.Second
	maxFailToPause = 20
)

// Subscription 一条订阅配置
type Subscription struct {
	ID       string
	TenantID string
	BotID    *string
	URL      string
	Secret   string
	Events   []string
}

type cacheEntry struct {
	subs    []Subscription
	fetched time.Time
}

var (
	subCache   = map[string]cacheEntry{} // key: botID
	subCacheMu sync.Mutex
	httpClient = &http.Client{Timeout: pushTimeout}
)

// InvalidateCache 订阅变更后调用（增删改时让缓存立即失效）。
func InvalidateCache() {
	subCacheMu.Lock()
	subCache = map[string]cacheEntry{}
	subCacheMu.Unlock()
}

// loadSubs 取某 bot 的启用订阅（bot 专属 + 租户全局），带 30s 缓存。
func loadSubs(ctx context.Context, db *pgxpool.Pool, botID string) []Subscription {
	subCacheMu.Lock()
	if e, ok := subCache[botID]; ok && time.Since(e.fetched) < cacheTTL {
		subCacheMu.Unlock()
		return e.subs
	}
	subCacheMu.Unlock()

	rows, err := db.Query(ctx,
		`SELECT s.id, s.tenant_id, s.bot_id, s.url, s.secret, s.events
		 FROM event_subscriptions s
		 WHERE s.enabled = TRUE
		   AND (s.bot_id = $1 OR (s.bot_id IS NULL AND s.tenant_id = (SELECT tenant_id FROM bots WHERE id = $1)))`,
		botID)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var subs []Subscription
	for rows.Next() {
		var s Subscription
		if err := rows.Scan(&s.ID, &s.TenantID, &s.BotID, &s.URL, &s.Secret, &s.Events); err != nil {
			continue
		}
		subs = append(subs, s)
	}

	subCacheMu.Lock()
	subCache[botID] = cacheEntry{subs: subs, fetched: time.Now()}
	subCacheMu.Unlock()
	return subs
}

// Dispatch 向订阅了 eventType 的所有订阅方异步推送事件。
// payload 内容由调用方组织；本函数补充 event/timestamp/bot_id 标准字段。
func Dispatch(db *pgxpool.Pool, botID, eventType string, payload map[string]interface{}) {
	if db == nil || botID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	subs := loadSubs(ctx, db, botID)
	cancel()
	if len(subs) == 0 {
		return
	}

	body := map[string]interface{}{
		"event":     eventType,
		"bot_id":    botID,
		"timestamp": time.Now().Unix(),
	}
	for k, v := range payload {
		body[k] = v
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return
	}

	for _, sub := range subs {
		if !subscribed(sub.Events, eventType) {
			continue
		}
		_, _ = db.Exec(context.Background(), `INSERT INTO webhook_deliveries(tenant_id,subscription_id,payload) VALUES($1,$2,$3)`, sub.TenantID, sub.ID, raw)
	}
}

// StartDeliveryWorker drains durable webhook deliveries. A claimed delivery is
// returned to pending after a crash and retried with exponential backoff.
func StartDeliveryWorker(db *pgxpool.Pool) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				deliverOne(ctx, db)
			}
		}
	}()
	return cancel
}

func deliverOne(ctx context.Context, db *pgxpool.Pool) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `UPDATE webhook_deliveries SET status=CASE WHEN attempts>=max_attempts THEN 'dead' ELSE 'pending' END,
		locked_at=NULL WHERE status='running' AND locked_at<NOW()-INTERVAL '2 minutes'`); err != nil {
		return
	}
	var id string
	var attempts, maxAttempts int
	var leaseToken int64
	var raw []byte
	var sub Subscription
	err = tx.QueryRow(ctx, `SELECT d.id,d.attempts,d.max_attempts,d.payload,s.id,s.tenant_id,s.bot_id,s.url,s.secret,s.events
		FROM webhook_deliveries d JOIN event_subscriptions s ON s.id=d.subscription_id
		WHERE d.status='pending' AND d.available_at<=NOW() AND s.enabled=TRUE
		ORDER BY d.created_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id, &attempts, &maxAttempts, &raw, &sub.ID, &sub.TenantID, &sub.BotID, &sub.URL, &sub.Secret, &sub.Events)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			_ = tx.Commit(ctx)
		}
		return
	}
	if err = tx.QueryRow(ctx, `UPDATE webhook_deliveries SET status='running',attempts=attempts+1,lease_token = lease_token + 1,locked_at=NOW(),updated_at=NOW() WHERE id=$1 RETURNING attempts,lease_token`, id).Scan(&attempts, &leaseToken); err != nil {
		return
	}
	if tx.Commit(ctx) != nil {
		return
	}
	err = pushRequest(sub, raw)
	if err == nil {
		tag, _ := db.Exec(ctx, `UPDATE webhook_deliveries SET status='succeeded',locked_at=NULL,updated_at=NOW() WHERE id=$1 AND status='running' AND lease_token=$2`, id, leaseToken)
		if tag.RowsAffected() == 1 {
			recordResult(db, sub.ID, "")
		}
		return
	}
	status := "pending"
	if attempts >= maxAttempts {
		status = "dead"
	}
	delay := time.Duration(1<<min(attempts-1, 8)) * time.Second
	tag, _ := db.Exec(ctx, `UPDATE webhook_deliveries SET status=$2,available_at=$3,locked_at=NULL,last_error=$4,updated_at=NOW() WHERE id=$1 AND status='running' AND lease_token=$5`, id, status, time.Now().Add(delay), err.Error(), leaseToken)
	if tag.RowsAffected() == 1 {
		recordResult(db, sub.ID, err.Error())
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func subscribed(events []string, eventType string) bool {
	for _, e := range events {
		if e == eventType || e == "*" {
			return true
		}
	}
	return false
}

func push(db *pgxpool.Pool, sub Subscription, body []byte) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("⚠️ [events] push panic 已恢复: %v", r)
		}
	}()

	err := pushRequest(sub, body)
	if err != nil {
		recordResult(db, sub.ID, err.Error())
		return
	}
	recordResult(db, sub.ID, "")
}

func pushRequest(sub Subscription, body []byte) error {
	req, err := http.NewRequest(http.MethodPost, sub.URL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "TelegramBotHub-Events/1.0")
	if sub.Secret != "" {
		mac := hmac.New(sha256.New, []byte(sub.Secret))
		mac.Write(body)
		req.Header.Set("X-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

// PushTest 直接向指定订阅推送一条测试事件（同步等待结果），用于连通性验证。
func PushTest(ctx context.Context, db *pgxpool.Pool, subID string) error {
	var sub Subscription
	err := db.QueryRow(ctx,
		`SELECT id, bot_id, url, secret, events FROM event_subscriptions WHERE id = $1`,
		subID).Scan(&sub.ID, &sub.BotID, &sub.URL, &sub.Secret, &sub.Events)
	if err != nil {
		return fmt.Errorf("订阅不存在")
	}

	body, _ := json.Marshal(map[string]interface{}{
		"event":     "test",
		"timestamp": time.Now().Unix(),
		"note":      "这是一条来自 TelegramBotHub 的测试事件",
		"sub_id":    sub.ID,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "TelegramBotHub-Events/1.0")
	if sub.Secret != "" {
		mac := hmac.New(sha256.New, []byte(sub.Secret))
		mac.Write(body)
		req.Header.Set("X-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		recordResult(db, sub.ID, err.Error())
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		recordResult(db, sub.ID, fmt.Sprintf("HTTP %d", resp.StatusCode))
		return fmt.Errorf("目标返回 HTTP %d", resp.StatusCode)
	}
	recordResult(db, sub.ID, "")
	return nil
}

// recordResult 更新订阅的推送状态；连续失败 maxFailToPause 次自动停用。
func recordResult(db *pgxpool.Pool, subID, errMsg string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if errMsg == "" {
		_, _ = db.Exec(ctx,
			`UPDATE event_subscriptions
			 SET fail_count = 0, last_pushed_at = NOW(), last_error = '', updated_at = NOW()
			 WHERE id = $1`, subID)
		return
	}
	_, _ = db.Exec(ctx,
		`UPDATE event_subscriptions
		 SET fail_count = fail_count + 1,
		     last_error = $2,
		     enabled = (fail_count + 1 < $3),
		     updated_at = NOW()
		 WHERE id = $1`, subID, errMsg, maxFailToPause)
}
