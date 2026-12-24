package handlers

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type paymentClaim struct {
	table, id string
	received  time.Time
}

func claimPaymentEvent(ctx context.Context, db *pgxpool.Pool, table, eventID, eventType, payloadHash string) (paymentClaim, bool, error) {
	claim := paymentClaim{table: table}
	if table != "payment_events" && table != "commerce_payment_events" {
		return claim, false, fmt.Errorf("unsupported payment event table")
	}
	query := fmt.Sprintf(`INSERT INTO %s AS existing(provider,event_id,event_type,payload_sha256,status,received_at)
 VALUES('stripe',$1,$2,$3,'processing',NOW())
 ON CONFLICT(provider,event_id) DO UPDATE SET status='processing',error='',received_at=NOW(),processed_at=NULL
 WHERE existing.payload_sha256=EXCLUDED.payload_sha256 AND (existing.status IN ('failed','received') OR
 (existing.status='processing' AND existing.received_at<NOW()-INTERVAL '5 minutes')) RETURNING id,received_at`, table)
	err := db.QueryRow(ctx, query, eventID, eventType, payloadHash).Scan(&claim.id, &claim.received)
	if err != pgx.ErrNoRows {
		return claim, false, err
	}
	// A concurrent callback may still fail. Only acknowledge terminal events.
	var terminal bool
	err = db.QueryRow(ctx, fmt.Sprintf(`SELECT status IN ('processed','ignored') AND payload_sha256=$2 FROM %s WHERE provider='stripe' AND event_id=$1`, table), eventID, payloadHash).Scan(&terminal)
	if err == nil && !terminal {
		err = fmt.Errorf("payment event not completed or payload changed")
	}
	return claim, terminal, err
}

func (claim paymentClaim) finish(ctx context.Context, db *pgxpool.Pool, status, orderID, detail string) error {
	query := fmt.Sprintf(`UPDATE %s SET status=$2,order_id=NULLIF($3,'')::uuid,error=$4,processed_at=NOW() WHERE id=$1 AND status='processing' AND received_at=$5`, claim.table)
	tag, err := db.Exec(ctx, query, claim.id, status, orderID, detail, claim.received)
	if err == nil && tag.RowsAffected() != 1 {
		return fmt.Errorf("lost payment event claim")
	}
	return err
}
