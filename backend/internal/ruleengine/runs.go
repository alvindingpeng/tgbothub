package ruleengine

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type execution struct {
	id                string
	attempt, position int
	status, reason    string
	scheduled         bool
	duplicate         bool
}

// The cursor denotes durable enqueue, not successful delivery. A rule row lock
// serializes claims across workers even when Redis is unavailable.
func (e *Engine) claimSchedule(ctx context.Context, r Rule, now time.Time) (*execution, error) {
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	locked, err := tx.Exec(ctx, `SELECT id FROM rules WHERE id=$1 AND tenant_id=$2 AND enabled AND updated_at=$3
 AND (bot_id IS NULL OR bot_id=$4) FOR UPDATE SKIP LOCKED`, r.ID, r.TenantID, r.UpdatedAt, *r.BotID)
	if err != nil || locked.RowsAffected() != 1 {
		return nil, err
	}
	// Read the cursor in a fresh snapshot after acquiring the rule lock.
	var last *time.Time
	err = tx.QueryRow(ctx, `SELECT last_run FROM rule_schedule_state WHERE rule_id=$1`, r.ID).Scan(&last)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var prev time.Time
	if last != nil {
		prev = *last
	}
	if due, _ := scheduledDue(r, prev, now); due {
		_, err = tx.Exec(ctx, `INSERT INTO automation_runs(tenant_id,rule_id,version,bot_id,chat_id,trigger_type,due_at)
 VALUES($1,$2,$3,$4,$5,'scheduled',$6) ON CONFLICT DO NOTHING`, r.TenantID, r.ID, r.Version, *r.BotID, *r.ChatID, now)
		if err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO rule_schedule_state(rule_id,last_run) VALUES ($1,$2) ON CONFLICT(rule_id) DO UPDATE SET last_run=excluded.last_run,updated_at=now()`, r.ID, now)
		if err != nil {
			return nil, err
		}
	}
	run := &execution{scheduled: true}
	err = tx.QueryRow(ctx, `UPDATE automation_runs SET status='running',attempt=attempt+1,started_at=now(),touched_at=now(),finished_at=NULL,error=NULL
 WHERE id=(SELECT id FROM automation_runs WHERE tenant_id=$1 AND rule_id=$2 AND version IS NOT DISTINCT FROM $3::int AND bot_id=$4 AND chat_id=$5 AND due_at IS NOT NULL AND status='queued' AND next_attempt<=now() ORDER BY due_at LIMIT 1 FOR UPDATE SKIP LOCKED)
 RETURNING id,attempt`, r.TenantID, r.ID, r.Version, *r.BotID, *r.ChatID).Scan(&run.id, &run.attempt)
	if errors.Is(err, pgx.ErrNoRows) {
		run = nil
	} else if err != nil {
		return nil, err
	}
	return run, tx.Commit(ctx)
}

// Recover a pre-send crash automatically; an unfinished external call is ambiguous.
func (e *Engine) recoverRuns(ctx context.Context, botID string) error {
	_, err := e.DB.Exec(ctx, `WITH stale AS (
 SELECT id,due_at,attempt,EXISTS(SELECT 1 FROM automation_run_steps s WHERE s.run_id=r.id AND s.status IN ('running','unknown')) AS uncertain
 FROM automation_runs r WHERE bot_id=$1 AND status='running' AND touched_at < now()-interval '10 minutes' FOR UPDATE SKIP LOCKED),
 recovered AS (
 UPDATE automation_runs r SET status=CASE WHEN stale.uncertain OR stale.due_at IS NULL THEN 'failed' WHEN stale.attempt>=5 THEN 'dead' ELSE 'queued' END,
 error=CASE WHEN stale.uncertain THEN 'delivery_unknown' ELSE 'worker_interrupted' END,touched_at=now(),next_attempt=now(),
 finished_at=CASE WHEN stale.uncertain OR stale.due_at IS NULL OR stale.attempt>=5 THEN now() END
 FROM stale WHERE r.id=stale.id RETURNING r.id)
 UPDATE automation_run_steps s SET status='unknown',error='delivery_unknown' FROM recovered WHERE s.run_id=recovered.id AND s.status='running'`, botID)
	return err
}

func (e *Engine) beginRun(ctx context.Context, r Rule, chatID int64) (*execution, error) {
	if r.run != nil {
		return r.run, nil
	}
	var ruleID *string
	kind := r.Trigger.Type
	if strings.HasPrefix(r.ID, "studio:") {
		kind = "studio"
	} else if r.ID != "" {
		ruleID = &r.ID
	}
	run := &execution{attempt: 1}
	var err error
	if r.SourceEventID == "" {
		err = e.DB.QueryRow(ctx, `INSERT INTO automation_runs(tenant_id,rule_id,version,bot_id,chat_id,trigger_type,status,attempt,started_at)
		VALUES($1,$2,$3,$4,$5,$6,'running',1,now()) RETURNING id`, r.TenantID, ruleID, r.Version, r.BotID, chatID, kind).Scan(&run.id)
	} else {
		err = e.DB.QueryRow(ctx, `INSERT INTO automation_runs(tenant_id,rule_id,version,bot_id,chat_id,trigger_type,status,attempt,started_at,source_event_id)
		VALUES($1,$2,$3,$4,$5,$6,'running',1,now(),$7)
		ON CONFLICT (rule_id,source_event_id) WHERE rule_id IS NOT NULL AND source_event_id IS NOT NULL DO UPDATE SET
		status='running',attempt=automation_runs.attempt+1,started_at=now(),finished_at=NULL,touched_at=now(),error=NULL
		WHERE automation_runs.status='failed' AND automation_runs.error NOT IN ('delivery_unknown','stale_execution')
		AND automation_runs.version IS NOT DISTINCT FROM EXCLUDED.version
		AND automation_runs.bot_id=EXCLUDED.bot_id AND automation_runs.chat_id=EXCLUDED.chat_id
		RETURNING id,attempt`, r.TenantID, ruleID, r.Version, r.BotID, chatID, kind, r.SourceEventID).Scan(&run.id, &run.attempt)
		if errors.Is(err, pgx.ErrNoRows) {
			return &execution{duplicate: true}, nil
		}
	}
	return run, err
}

// Serialize only the quota decision. Never hold a tenant lock while sending.
func consumeExecutionQuota(ctx context.Context, db *pgxpool.Pool, tenantID, runID string) (bool, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var limit int64
	err = tx.QueryRow(ctx, `SELECT pf.feature_value::bigint FROM tenants t JOIN plan_features pf ON pf.plan=CASE WHEN EXISTS(
 SELECT 1 FROM subscriptions WHERE tenant_id=t.id AND status='active' AND current_period_end<now()) THEN 'free' ELSE t.plan END
 AND pf.feature_key='monthly_executions' WHERE t.id=$1 FOR NO KEY UPDATE OF t`, tenantID).Scan(&limit)
	if err != nil {
		return false, err
	}
	var billed bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM usage_events WHERE tenant_id=$1 AND metric='automation_execution' AND source_id=$2)`, tenantID, runID).Scan(&billed); err != nil || billed {
		return billed, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO usage_events(tenant_id,metric,quantity,source_id)
 SELECT $1,'automation_execution',1,$2 WHERE $3::bigint=-1 OR (SELECT coalesce(sum(quantity),0) FROM usage_events WHERE tenant_id=$1 AND metric='automation_execution' AND occurred_at>=date_trunc('month',now()))<$3`, tenantID, runID, limit)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, tx.Commit(ctx)
}

func (run *execution) finish(ctx context.Context, db *pgxpool.Pool) {
	status := run.status
	if status == "" {
		status = "succeeded"
	}
	if status == "queued" && (!run.scheduled || run.attempt >= 5) {
		status = "failed"
		if run.scheduled {
			status = "dead"
		}
	}
	tag, err := db.Exec(ctx, `UPDATE automation_runs SET status=$3,error=NULLIF($4,''),touched_at=now(),finished_at=CASE WHEN $3='queued' THEN NULL ELSE now() END,
 next_attempt=now()+interval '30 seconds' * power(2,least(attempt-1,5)) WHERE id=$1 AND attempt=$2 AND status='running'`, run.id, run.attempt, status, run.reason)
	if err != nil || tag.RowsAffected() != 1 {
		log.Printf("automation run %s: completion not confirmed", run.id)
	}
}

var ErrMissingReceipt = errors.New("delivery receipt unavailable")

func deliveryUncertain(err error) bool {
	var network net.Error
	return errors.As(err, &network) || errors.Is(err, context.Canceled) || errors.Is(err, ErrMissingReceipt) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func (run *execution) step(ctx context.Context, db *pgxpool.Pool, node, kind string, do func() (string, error)) (string, error) {
	if run == nil {
		return do()
	}
	pos := run.position
	run.position++
	var status, decision string
	// Fence stale owners before any side effect. Preserve successful steps and
	// branch decisions, so a changed variable cannot redirect a partially sent run.
	err := db.QueryRow(ctx, `WITH owner AS (UPDATE automation_runs r SET touched_at=now()
 WHERE r.id=$1 AND r.attempt=$2 AND r.status='running' AND ((r.due_at IS NULL AND r.source_event_id IS NULL) OR EXISTS (
 SELECT 1 FROM rules q WHERE q.id=r.rule_id AND q.tenant_id=r.tenant_id AND q.enabled AND q.lifecycle_status='published'
 AND q.published_version IS NOT DISTINCT FROM r.version AND q.chat_id=r.chat_id AND (q.bot_id IS NULL OR q.bot_id=r.bot_id))) RETURNING id)
 INSERT INTO automation_run_steps AS s(run_id,node_id,position,action_type,status) SELECT id,$3,$4,$5,'running' FROM owner
 ON CONFLICT(run_id,position) DO UPDATE SET status=CASE WHEN s.status='succeeded' THEN 'succeeded' ELSE 'running' END
 WHERE s.node_id=excluded.node_id AND s.action_type=excluded.action_type
 RETURNING status,coalesce(output->>'branch','')`, run.id, run.attempt, node, pos, kind).Scan(&status, &decision)
	if err != nil {
		run.status, run.reason = "failed", "checkpoint_error"
		if errors.Is(err, pgx.ErrNoRows) {
			run.reason = "stale_execution"
		}
		return "", errors.New("cannot claim automation step")
	}
	if status == "succeeded" {
		if decision != "" {
			return decision, nil
		}
		return "already confirmed", nil
	}
	started := time.Now()
	result, actionErr := do()
	reason := ""
	status = "succeeded"
	if actionErr != nil {
		status, reason = "failed", "action_failed"
		if deliveryUncertain(actionErr) {
			status, reason = "unknown", "delivery_unknown"
			run.status, run.reason = "failed", reason
		} else if run.status == "" {
			run.status, run.reason = "queued", reason
		}
	} else if kind == "branch" || kind == "if" {
		decision = result
	}
	tag, err := db.Exec(ctx, `UPDATE automation_run_steps s SET status=$4,duration_ms=$5,error=NULLIF($6,''),output=CASE WHEN $7::text='' THEN NULL ELSE jsonb_build_object('branch',$7::text) END
 FROM automation_runs r WHERE r.id=$1 AND r.attempt=$2 AND r.status='running' AND s.run_id=r.id AND s.position=$3`, run.id, run.attempt, pos, status, time.Since(started).Milliseconds(), reason, decision)
	if err != nil || tag.RowsAffected() != 1 {
		run.status, run.reason = "failed", "delivery_unknown"
		return "", errors.New("step outcome unknown")
	}
	return result, actionErr
}
