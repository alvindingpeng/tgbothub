package handlers

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/telegrambothub/backend/internal/database"
)

const needsRecovery = `(s.status='draining' OR (s.lease_expires_at<now()-interval '45 seconds' AND NOT EXISTS(
 SELECT 1 FROM bot_runtime_leases l WHERE l.bot_id=b.id AND l.expires_at>now())))
 AND NOT EXISTS(SELECT 1 FROM node_migrations m WHERE m.bot_id=b.id AND (m.status IN ('pending','starting_target','running') OR m.updated_at>now()-interval '5 minutes'))`

func (h *NodeHandler) recoverAssignments(ctx context.Context) {
	db := database.Pool
	_, _ = db.Exec(ctx, `DELETE FROM agent_requests WHERE expires_at<now()`)
	rows, err := db.Query(ctx, `SELECT b.id FROM bots b JOIN nodes s ON s.id=coalesce(b.node_id,'local') WHERE b.status='active' AND `+needsRecovery+` ORDER BY b.updated_at LIMIT 10`)
	if err != nil {
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		_, _, _ = dispatchMigration(ctx, id, "", "", nil, true)
	}
}

func dispatchMigration(ctx context.Context, bot, target, region string, labels map[string]string, auto bool) (string, string, error) {
	tx, err := database.Pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)
	var source, id string
	q := `SELECT s.id FROM bots b JOIN nodes s ON s.id=coalesce(b.node_id,'local') WHERE b.id=$1 AND b.status='active'`
	if auto {
		q += " AND " + needsRecovery
	}
	if err = tx.QueryRow(ctx, q+" FOR UPDATE OF b SKIP LOCKED", bot).Scan(&source); err != nil {
		return "", "", err
	}
	target, fence, err := selectNode(ctx, tx, source, target, region, labels)
	if err != nil {
		return "", "", err
	}
	err = tx.QueryRow(ctx, `INSERT INTO node_migrations(bot_id,source_node_id,target_node_id,target_fencing_token,status) VALUES($1,$2,$3,$4,'starting_target') RETURNING id`, bot, source, target, fence).Scan(&id)
	if err != nil {
		return "", "", err
	}
	return id, target, tx.Commit(ctx)
}

func selectNode(ctx context.Context, tx pgx.Tx, source, target, region string, labels map[string]string) (string, int64, error) {
	if labels == nil {
		labels = map[string]string{}
	}
	var fence int64
	// Reserve the target row first, then count committed reservations in a fresh snapshot.
	const used = `GREATEST(n.worker_count,(SELECT count(*) FROM bots WHERE status='active' AND coalesce(node_id,'local')=n.id)) +
 (SELECT count(*) FROM node_migrations WHERE target_node_id=n.id AND status IN ('pending','starting_target','running'))`
	err := tx.QueryRow(ctx, `SELECT n.id,n.fencing_token FROM nodes n WHERE n.id<>$1 AND ($2='' OR n.id=$2)
 AND status='online' AND scheduling_enabled AND (id='local' OR agent_ready) AND lease_expires_at>now()
 AND cpu_percent<85 AND mem_percent<90 AND ($3='' OR region=$3) AND labels @> $4::jsonb AND `+used+`<capacity
 ORDER BY (`+used+`)::float/GREATEST(capacity,1)*0.5+cpu_percent*0.003+mem_percent*0.002,is_default DESC,order_index,id LIMIT 1 FOR UPDATE SKIP LOCKED`, source, target, region, labels).Scan(&target, &fence)
	if err != nil {
		return "", 0, err
	}
	var space bool
	if err = tx.QueryRow(ctx, `SELECT `+used+`<capacity FROM nodes n WHERE id=$1`, target).Scan(&space); err != nil {
		return "", 0, err
	}
	if !space {
		return "", 0, errors.New("node full")
	}

	return target, fence, nil
}
