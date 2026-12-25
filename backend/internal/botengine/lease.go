package botengine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrBotLeaseHeld = errors.New("bot runtime lease is held by another owner")

const botLeaseTTL = 45 * time.Second

type botLeaseStore interface {
	Acquire(context.Context, string, string, string, time.Duration) (int64, error)
	Renew(context.Context, string, string, int64, time.Duration) error
	Release(context.Context, string, string, int64) error
}

type postgresBotLeaseStore struct{ db *pgxpool.Pool }

func (s postgresBotLeaseStore) Acquire(ctx context.Context, botID, nodeID, ownerID string, ttl time.Duration) (int64, error) {
	var token int64
	err := s.db.QueryRow(ctx, `
		INSERT INTO bot_runtime_leases(bot_id,node_id,owner_id,fencing_token,expires_at)
		VALUES($1,$2,$3,1,NOW()+$4::interval)
		ON CONFLICT(bot_id) DO UPDATE SET
			node_id=EXCLUDED.node_id,worker_seen_at=NULL,checked_at=NULL,pending_updates=NULL,webhook_state='unknown',check_requested=true,
			owner_id=EXCLUDED.owner_id,
			fencing_token=CASE WHEN bot_runtime_leases.owner_id=EXCLUDED.owner_id THEN bot_runtime_leases.fencing_token ELSE bot_runtime_leases.fencing_token+1 END,
			expires_at=EXCLUDED.expires_at,
			updated_at=NOW()
		WHERE bot_runtime_leases.owner_id=EXCLUDED.owner_id OR bot_runtime_leases.expires_at<=NOW()
		RETURNING fencing_token`, botID, nodeID, ownerID, intervalString(ttl)).Scan(&token)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrBotLeaseHeld
	}
	if err != nil {
		return 0, err
	}
	return token, nil
}

func (s postgresBotLeaseStore) Renew(ctx context.Context, botID, ownerID string, token int64, ttl time.Duration) error {
	tag, err := s.db.Exec(ctx, `UPDATE bot_runtime_leases SET expires_at=NOW()+$4::interval,updated_at=NOW() WHERE bot_id=$1 AND owner_id=$2 AND fencing_token=$3 AND expires_at>NOW()`, botID, ownerID, token, intervalString(ttl))
	if err != nil || tag.RowsAffected() != 1 {
		return ErrBotLeaseHeld
	}
	return nil
}

func (s postgresBotLeaseStore) Release(ctx context.Context, botID, ownerID string, token int64) error {
	_, err := s.db.Exec(ctx, `DELETE FROM bot_runtime_leases WHERE bot_id=$1 AND owner_id=$2 AND fencing_token=$3`, botID, ownerID, token)
	return err
}

func intervalString(ttl time.Duration) string { return fmt.Sprintf("%.3f seconds", ttl.Seconds()) }
