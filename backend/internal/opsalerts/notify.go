package opsalerts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/middleware"
)

type payload struct {
	Severity string      `json:"severity"`
	Title    string      `json:"title"`
	Source   string      `json:"source"`
	Detail   interface{} `json:"detail"`
}

func Notify(db *pgxpool.Pool, tenantID, severity, title, source string, detail interface{}) {
	rows, err := db.Query(context.Background(), `SELECT kind,config_enc FROM alert_channels WHERE tenant_id=$1 AND enabled=TRUE AND $2=ANY(severities)`, tenantID, severity)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var kind, enc string
		if rows.Scan(&kind, &enc) != nil {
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
		go send(kind, cfg, payload{severity, title, source, detail})
	}
}

func send(kind string, cfg map[string]string, p payload) {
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
		return
	}
	content := "application/json"
	if kind == "telegram" {
		content = "application/x-www-form-urlencoded"
	}
	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", content)
	resp, err := client.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}
