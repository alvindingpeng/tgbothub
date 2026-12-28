package taskqueue

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math/rand"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Task struct {
	ID          string
	Kind        string
	Payload     json.RawMessage
	Attempts    int
	MaxAttempts int
	WorkerID    string
	LeaseToken  int64
}

func Enqueue(ctx context.Context, db *pgxpool.Pool, botID, kind string, payload []byte) error {
	key := fmt.Sprintf("%x", sha256.Sum256(append([]byte(kind+":"), payload...)))
	return enqueue(ctx, db, botID, kind, key, payload, false)
}

// EnqueueOnce keeps the first task for a stable source event even after it is completed.
func EnqueueOnce(ctx context.Context, db *pgxpool.Pool, botID, kind, sourceID string, payload []byte) error {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(kind+":"+sourceID)))
	return enqueue(ctx, db, botID, kind, key, payload, true)
}

func EnqueueOnceTx(ctx context.Context, tx pgx.Tx, botID, kind, sourceID string, payload []byte) error {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(kind+":"+sourceID)))
	_, err := tx.Exec(ctx, `INSERT INTO worker_tasks(tenant_id,bot_id,kind,payload,idempotency_key)
		SELECT tenant_id,id,$2,$3,$4 FROM bots WHERE id=$1
		ON CONFLICT DO NOTHING`, botID, kind, payload, key)
	return err
}

func enqueue(ctx context.Context, db *pgxpool.Pool, botID, kind, key string, payload []byte, permanent bool) error {
	conflict := "ON CONFLICT (bot_id,kind,idempotency_key) WHERE idempotency_key<>'' AND status IN ('pending','running') DO NOTHING"
	if permanent {
		conflict = "ON CONFLICT DO NOTHING"
	}
	_, err := db.Exec(ctx, `INSERT INTO worker_tasks(tenant_id,bot_id,kind,payload,idempotency_key)
		SELECT tenant_id,id,$2,$3,$4 FROM bots WHERE id=$1
		`+conflict, botID, kind, payload, key)
	return err
}

func EnqueueTx(ctx context.Context, tx pgx.Tx, botID, kind string, payload []byte) error {
	key := fmt.Sprintf("%x", sha256.Sum256(append([]byte(kind+":"), payload...)))
	_, err := tx.Exec(ctx, `INSERT INTO worker_tasks(tenant_id,bot_id,kind,payload,idempotency_key)
		SELECT tenant_id,id,$2,$3,$4 FROM bots WHERE id=$1
		ON CONFLICT (bot_id,kind,idempotency_key) WHERE idempotency_key<>'' AND status IN ('pending','running') DO NOTHING`, botID, kind, payload, key)
	return err
}

func Claim(ctx context.Context, db *pgxpool.Pool, botID, workerID string) (*Task, error) {
	_, _ = db.Exec(ctx, `WITH stale AS (SELECT id FROM worker_tasks WHERE bot_id=$1 AND status='running' AND locked_at<NOW()-INTERVAL '2 minutes' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 100)
		UPDATE worker_tasks SET status=CASE WHEN attempts>=max_attempts THEN 'dead' ELSE 'pending' END,
		locked_at=NULL,locked_by=NULL,lease_token=lease_token + 1,available_at=NOW(),updated_at=NOW() WHERE id IN (SELECT id FROM stale)`, botID)
	tx, err := db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var t Task
	err = tx.QueryRow(ctx, `SELECT id,kind,payload,attempts,max_attempts FROM worker_tasks
		WHERE bot_id=$1 AND status='pending' AND available_at<=NOW()
		ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`, botID).Scan(&t.ID, &t.Kind, &t.Payload, &t.Attempts, &t.MaxAttempts)
	if err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `UPDATE worker_tasks SET status='running',locked_at=NOW(),locked_by=$2,lease_token=lease_token + 1,attempts=attempts+1,updated_at=NOW() WHERE id=$1 RETURNING lease_token`, t.ID, workerID).Scan(&t.LeaseToken)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	t.WorkerID = workerID
	t.Attempts++
	return &t, nil
}

func Complete(ctx context.Context, db *pgxpool.Pool, t *Task) bool {
	tag, err := db.Exec(ctx, `UPDATE worker_tasks SET status='succeeded',locked_at=NULL,locked_by=NULL,completed_at=NOW(),updated_at=NOW() WHERE id=$1 AND status='running' AND locked_by=$2 AND lease_token=$3`, t.ID, t.WorkerID, t.LeaseToken)
	return err == nil && tag.RowsAffected() == 1
}

func Refresh(ctx context.Context, db *pgxpool.Pool, t *Task) bool {
	tag, err := db.Exec(ctx, `UPDATE worker_tasks SET locked_at=NOW(),updated_at=NOW() WHERE id=$1 AND status='running' AND locked_by=$2 AND lease_token=$3`, t.ID, t.WorkerID, t.LeaseToken)
	return err == nil && tag.RowsAffected() == 1
}

func Fail(ctx context.Context, db *pgxpool.Pool, t *Task, cause error) bool {
	status := "pending"
	if t.Attempts >= t.MaxAttempts {
		status = "dead"
	}
	base := time.Duration(1<<min(max(t.Attempts-1, 0), 6)) * time.Second
	delay := base + time.Duration(rand.Int63n(max(int64(base/4), 1)))
	tag, err := db.Exec(ctx, `UPDATE worker_tasks SET status=$2,available_at=$3,locked_at=NULL,locked_by=NULL,last_error=$4,updated_at=NOW() WHERE id=$1 AND status='running' AND locked_by=$5 AND lease_token=$6`, t.ID, status, time.Now().Add(delay), fmt.Sprint(cause), t.WorkerID, t.LeaseToken)
	return err == nil && tag.RowsAffected() == 1 && status == "dead"
}

func ReplayDead(ctx context.Context, db *pgxpool.Pool, tenantID, taskID string) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE worker_tasks SET status='pending',attempts=0,available_at=NOW(),locked_at=NULL,locked_by=NULL,last_error='',completed_at=NULL,updated_at=NOW() WHERE id=$1 AND tenant_id=$2 AND status='dead'`, taskID, tenantID)
	return err == nil && tag.RowsAffected() == 1, err
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
