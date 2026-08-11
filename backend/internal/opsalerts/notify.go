package opsalerts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/middleware"
)

type payload struct {
	Severity string      `json:"severity"`
	Title    string      `json:"title"`
	Source   string      `json:"source"`
	Detail   interface{} `json:"detail"`
}

func Notify(db *pgxpool.Pool, alertID, tenantID, severity, title, source string, detail interface{}) {
	rows, err := db.Query(context.Background(), `SELECT id,kind,config_enc FROM alert_channels WHERE tenant_id=$1 AND enabled=TRUE AND $2=ANY(severities)`, tenantID, severity)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var channelID, kind, enc string
		if rows.Scan(&channelID, &kind, &enc) != nil {
			continue
		}
		raw, err := middleware.DecryptToken(enc)
		if err != nil {
			continue
		}
		var cfg map[string]string
		if json.Unmarshal([]byte(raw), &cfg) != nil {
			continue
		}
		deliveryID := uuid.NewString()
		if _, err := db.Exec(context.Background(), `INSERT INTO alert_deliveries(id,alert_id,tenant_id,channel_id) VALUES($1,$2,$3,$4)`, deliveryID, alertID, tenantID, channelID); err != nil {
			continue
		}
		go deliver(db, deliveryID, kind, cfg, payload{severity, title, source, detail})
	}
}

func deliver(db *pgxpool.Pool, deliveryID, kind string, cfg map[string]string, p payload) {
	for attempt := 1; attempt <= 5; attempt++ {
		err := send(kind, cfg, p)
		if err == nil {
			_, _ = db.Exec(context.Background(), `UPDATE alert_deliveries SET status='delivered',attempts=$2,delivered_at=NOW(),updated_at=NOW() WHERE id=$1`, deliveryID, attempt)
			return
		}
		status := "pending"
		if attempt == 5 {
			status = "dead"
		}
		_, _ = db.Exec(context.Background(), `UPDATE alert_deliveries SET status=$2,attempts=$3,last_error=$4,available_at=NOW()+($5::text||' seconds')::interval,updated_at=NOW() WHERE id=$1`, deliveryID, status, attempt, err.Error(), 1<<min(attempt, 6))
		if attempt < 5 {
			time.Sleep(time.Duration(1<<min(attempt, 6)) * time.Second)
		}
	}
}

func send(kind string, cfg map[string]string, p payload) error {
	client := http.Client{Timeout: 5 * time.Second}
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
