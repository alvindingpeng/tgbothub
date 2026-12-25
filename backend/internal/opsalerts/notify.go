package opsalerts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/middleware"
	"log"
)

type payload struct {
	Severity string      `json:"severity"`
	Title    string      `json:"title"`
	Source   string      `json:"source"`
	Detail   interface{} `json:"detail"`
}

func Raise(ctx context.Context, db *pgxpool.Pool, tenant, severity, source, title string, detail []byte, key string) (string, error) {
	var id string
	err := db.QueryRow(ctx, `WITH raised AS (
 INSERT INTO ops_alerts(tenant_id,severity,source,title,detail,dedupe_key) VALUES($1,$2,$3,$4,$5,$6)
 ON CONFLICT(tenant_id,dedupe_key) WHERE dedupe_key<>'' AND status IN ('open','acknowledged')
 DO UPDATE SET severity=EXCLUDED.severity,detail=EXCLUDED.detail,occurrence_count=ops_alerts.occurrence_count+1,last_seen_at=NOW()
 RETURNING *), queued AS (
 INSERT INTO alert_deliveries(alert_id,tenant_id,channel_id)
 SELECT a.id,a.tenant_id,c.id FROM raised a JOIN alert_channels c ON c.tenant_id=a.tenant_id
 WHERE c.enabled AND a.severity=ANY(c.severities) AND (a.muted_until IS NULL OR a.muted_until<=now()))
 SELECT id FROM raised`, tenant, severity, source, title, detail, key).Scan(&id)
	return id, err
}

func Start(db *pgxpool.Pool) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := DeliverOne(ctx, db); err != nil && ctx.Err() == nil {
					log.Print("alert queue processing failed")
				}
			}
		}
	}()
	return cancel
}

// available_at doubles as a claim deadline. Late receipts cannot finish a newer claim.
func DeliverOne(ctx context.Context, db *pgxpool.Pool) error {
	var id, kind, enc string
	var p payload
	var deadline time.Time
	var attempt, maxAttempts int
	var enabled bool
	err := db.QueryRow(ctx, `WITH job AS (
 UPDATE alert_deliveries SET status='running',available_at=now()+interval '30 seconds',attempts=attempts+1,updated_at=now()
 WHERE id=(SELECT id FROM alert_deliveries WHERE status IN ('pending','running') AND available_at<=now() ORDER BY available_at FOR UPDATE SKIP LOCKED LIMIT 1)
 RETURNING *)
 SELECT d.id,d.available_at,d.attempts,d.max_attempts,a.severity,a.title,a.source,a.detail,coalesce(c.kind,''),coalesce(c.config_enc,''),
 coalesce(c.enabled AND a.severity=ANY(c.severities) AND a.status<>'resolved' AND (a.muted_until IS NULL OR a.muted_until<=now()),false)
 FROM job d JOIN ops_alerts a ON a.id=d.alert_id AND a.tenant_id=d.tenant_id LEFT JOIN alert_channels c ON c.id=d.channel_id AND c.tenant_id=d.tenant_id`).Scan(&id, &deadline, &attempt, &maxAttempts, &p.Severity, &p.Title, &p.Source, &p.Detail, &kind, &enc, &enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	state, reason := "cancelled", ""
	if enabled {
		state, reason = "dead", "delivery failed"
		if attempt <= maxAttempts {
			raw, err := middleware.DecryptToken(enc)
			var cfg map[string]string
			if err == nil && json.Unmarshal([]byte(raw), &cfg) == nil && send(kind, cfg, p) == nil {
				state, reason = "delivered", ""
			} else if attempt < maxAttempts {
				state = "pending"
			}
		}
	}
	_, err = db.Exec(ctx, `UPDATE alert_deliveries SET status=$3,last_error=$4,delivered_at=CASE WHEN $3='delivered' THEN now() END,
 available_at=now()+$5*interval '1 second',attempts=least(attempts,max_attempts),updated_at=now() WHERE id=$1 AND status='running' AND available_at=$2`, id, deadline, state, reason, 1<<min(attempt, 6))
	return err
}

func send(kind string, cfg map[string]string, p payload) error {
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	body, _ := json.Marshal(p)
	target := ""
	switch kind {
	case "webhook":
		target = cfg["url"]
	case "telegram":
		target = "https://api.telegram.org/bot" + cfg["bot_token"] + "/sendMessage"
		body = []byte(url.Values{"chat_id": {cfg["chat_id"]}, "text": {fmt.Sprintf("[%s] %s (%s)", p.Severity, p.Title, p.Source)}}.Encode())
	}
	if target == "" {
		return fmt.Errorf("alert target is empty")
	}
	content := "application/json"
	if kind == "telegram" {
		content = "application/x-www-form-urlencoded"
	}
	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", content)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("alert endpoint returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
