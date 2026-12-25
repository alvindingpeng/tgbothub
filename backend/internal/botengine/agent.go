package botengine

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/telegrambothub/backend/internal/database"
	"time"
)

var errUnavailable = errors.New("worker unavailable or request expired")

// Only a current remote lease owner can claim a short-lived IPC request.
func (pm *ProcessManager) remote(bot, method string, req, result any) error {
	if database.Pool == nil || pm.nodeID != "local" {
		return errUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Second)
	defer cancel()
	var id string
	raw, err := json.Marshal(req)
	if err != nil {
		return err
	}
	err = database.Pool.QueryRow(ctx, `INSERT INTO agent_requests(bot_id,owner_id,method,request)
 SELECT l.bot_id,l.owner_id,$2,$3 FROM bot_runtime_leases l JOIN bots b ON b.id=l.bot_id AND b.status='active' AND b.node_id=l.node_id
 JOIN nodes n ON n.id=l.node_id AND n.agent_ready AND n.lease_expires_at>now()
 WHERE l.bot_id=$1 AND l.node_id<>'local' AND l.expires_at>now() AND l.worker_seen_at>now()-interval '35 seconds' RETURNING id`, bot, method, raw).Scan(&id)
	if err != nil {
		return errUnavailable
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return errUnavailable
		case <-ticker.C:
			var data []byte
			if database.Pool.QueryRow(ctx, `SELECT response FROM agent_requests WHERE id=$1 AND expires_at>now()`, id).Scan(&data) != nil {
				return errUnavailable
			}
			if data == nil {
				continue
			}
			if string(data) == "null" {
				return errUnavailable
			}
			if result == nil {
				return nil
			}
			return json.Unmarshal(data, result)
		}
	}
}

func (pm *ProcessManager) ServeRequests(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pm.serveOne(ctx)
		}
	}
}

func (pm *ProcessManager) serveOne(ctx context.Context) {
	var bot, id, method string
	var raw json.RawMessage
	err := database.Pool.QueryRow(ctx, `UPDATE agent_requests SET claimed=true WHERE id=(SELECT r.id FROM agent_requests r
 JOIN bot_runtime_leases l ON l.bot_id=r.bot_id AND l.owner_id=r.owner_id AND l.expires_at>now()
 JOIN bots b ON b.id=l.bot_id AND b.node_id=l.node_id AND b.status='active'
 WHERE r.owner_id=$1 AND NOT r.claimed AND r.expires_at>now()+interval '2 seconds'
 ORDER BY r.expires_at LIMIT 1 FOR UPDATE OF r SKIP LOCKED) RETURNING id,bot_id,method,request`, pm.ownerID).Scan(&id, &bot, &method, &raw)
	if err != nil {
		return
	}
	var response any
	switch method {
	case "restart":
		err = pm.RestartBot(bot)
		response = true
	case "sync-commands", "chat-by-id":
		err = pm.invoke(bot, method, raw, &response)
	default:
		return
	}
	if err != nil {
		response = nil
	}
	data, err := json.Marshal(response)
	if err != nil {
		return
	}
	_, _ = database.Pool.Exec(ctx, `UPDATE agent_requests SET response=$3 WHERE id=$1 AND owner_id=$2 AND expires_at>now() AND EXISTS(SELECT 1 FROM bot_runtime_leases l WHERE l.bot_id=agent_requests.bot_id AND l.owner_id=$2 AND l.expires_at>now())`, id, pm.ownerID, data)
}
