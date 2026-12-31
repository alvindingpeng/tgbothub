package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Event struct {
	ID          string
	Kind        string
	Payload     json.RawMessage
	Attempts    int
	MaxAttempts int
	LeaseToken  int64
}

func Enqueue(ctx context.Context, tx pgx.Tx, tenantID, kind, key string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox_events(tenant_id,kind,idempotency_key,payload)
		VALUES($1,$2,$3,$4) ON CONFLICT(idempotency_key) DO UPDATE SET
		status='pending',attempts=0,available_at=NOW(),locked_at=NULL,locked_by=NULL,last_error='',updated_at=NOW()
		WHERE outbox_events.status='dead'`, tenantID, kind, key, raw)
	return err
}

type Handler func(context.Context, Event) error

func Start(db *pgxpool.Pool, handler Handler, reconcile func(context.Context)) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		delivery := time.NewTicker(time.Second)
		audit := time.NewTicker(30 * time.Second)
		defer delivery.Stop()
		defer audit.Stop()
		reconcile(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-delivery.C:
				deliverOne(ctx, db, handler)
			case <-audit.C:
				reconcile(ctx)
			}
		}
	}()
	return cancel
}

func deliverOne(ctx context.Context, db *pgxpool.Pool, handler Handler) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `UPDATE outbox_events SET status=CASE WHEN attempts>=max_attempts THEN 'dead' ELSE 'pending' END,
		locked_at=NULL,locked_by=NULL
		WHERE status='running' AND locked_at<NOW()-INTERVAL '2 minutes'`); err != nil {
		return
	}
	var event Event
	err = tx.QueryRow(ctx, `SELECT id,kind,payload,attempts+1,max_attempts FROM outbox_events
		WHERE status='pending' AND available_at<=NOW() ORDER BY created_at
		FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&event.ID, &event.Kind, &event.Payload, &event.Attempts, &event.MaxAttempts)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			_ = tx.Commit(ctx)
		}
		return
	}
	err = tx.QueryRow(ctx, `UPDATE outbox_events SET status='running',attempts=attempts+1,locked_at=NOW(),lease_token = lease_token + 1,updated_at=NOW() WHERE id=$1 RETURNING lease_token`, event.ID).Scan(&event.LeaseToken)
	if err != nil || tx.Commit(ctx) != nil {
		return
	}
	if err = handler(ctx, event); err == nil {
		_, _ = db.Exec(ctx, `UPDATE outbox_events SET status='succeeded',locked_at=NULL,locked_by=NULL,last_error='',updated_at=NOW() WHERE id=$1 AND status='running' AND lease_token=$2`, event.ID, event.LeaseToken)
		return
	}
	status := "pending"
	if event.Attempts >= event.MaxAttempts {
		status = "dead"
	}
	delay := time.Duration(1<<min(event.Attempts-1, 8)) * time.Second
	_, _ = db.Exec(ctx, `UPDATE outbox_events SET status=$2,available_at=$3,locked_at=NULL,locked_by=NULL,last_error=$4,updated_at=NOW() WHERE id=$1 AND status='running' AND lease_token=$5`, event.ID, status, time.Now().Add(delay), err.Error(), event.LeaseToken)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
