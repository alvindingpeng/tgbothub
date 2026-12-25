package botengine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrMigrationNotFound = errors.New("migration not found")
	ErrMigrationStale    = errors.New("migration is stale")
	ErrMigrationLease    = errors.New("target bot runtime lease is not healthy")
	ErrMigrationChanged  = errors.New("bot assignment changed during migration")
)

// FinalizeMigrationForNode transfers ownership only after the target proves it
// holds a live runtime lease. Node authentication and transport stay in handlers.
func FinalizeMigrationForNode(ctx context.Context, db *pgxpool.Pool, migrationID, targetNodeID string) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var botID, sourceNodeID, status, leaseOwner string
	var targetFencingToken, nodeFencingToken, leaseFence int64
	var expiresAt time.Time
	err = tx.QueryRow(ctx, `SELECT m.bot_id,m.source_node_id,m.status,m.target_fencing_token,
		m.expires_at,n.fencing_token
		FROM node_migrations m
		JOIN nodes n ON n.id=m.target_node_id
		WHERE m.id=$1 AND m.target_node_id=$2 AND n.lease_expires_at>NOW() AND n.status='online' AND n.scheduling_enabled
		FOR UPDATE OF m,n`, migrationID, targetNodeID).
		Scan(&botID, &sourceNodeID, &status, &targetFencingToken, &expiresAt, &nodeFencingToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMigrationNotFound
	}
	if err != nil {
		return err
	}
	if status != "starting_target" || !time.Now().Before(expiresAt) || targetFencingToken != nodeFencingToken {
		return ErrMigrationStale
	}

	err = tx.QueryRow(ctx, `SELECT owner_id,fencing_token FROM bot_runtime_leases
		WHERE bot_id=$1 AND node_id=$2 AND expires_at>NOW() AND worker_seen_at>NOW()-interval '35 seconds'
		FOR UPDATE`, botID, targetNodeID).Scan(&leaseOwner, &leaseFence)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMigrationLease
	}
	if err != nil {
		return err
	}

	var assignedNode string
	err = tx.QueryRow(ctx, `SELECT COALESCE(node_id,'local') FROM bots WHERE id=$1 AND status='active' FOR UPDATE`, botID).Scan(&assignedNode)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMigrationNotFound
	}
	if err != nil {
		return err
	}
	if assignedNode != sourceNodeID {
		return ErrMigrationChanged
	}

	if _, err = tx.Exec(ctx, `UPDATE bots SET node_id=$2,updated_at=NOW() WHERE id=$1`, botID, targetNodeID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE node_migrations SET status='succeeded',completed_at=NOW(),updated_at=NOW()
		WHERE id=$1 AND status='starting_target'`, migrationID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrMigrationStale
	}
	if _, err = tx.Exec(ctx, `UPDATE nodes SET last_ack_at=NOW(),ack_kind='bot_migration',ack_ref=$2,
		ack_payload=jsonb_build_object('bot_id',$3::text,'status','succeeded','lease_owner',$4::text,'lease_fence',$5::bigint),
		updated_at=NOW() WHERE id=$1`, targetNodeID, migrationID, botID, leaseOwner, leaseFence); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit migration: %w", err)
	}
	return nil
}
