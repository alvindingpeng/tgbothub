package botengine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresBotLeaseFencing(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "lease_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, fmt.Sprintf(`CREATE SCHEMA %s`, schema)); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, fmt.Sprintf(`DROP SCHEMA %s CASCADE`, schema))
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err = pool.Exec(ctx, `CREATE TABLE bot_runtime_leases(worker_seen_at timestamptz,checked_at timestamptz,pending_updates int,webhook_state text,check_requested bool,bot_id UUID PRIMARY KEY,node_id TEXT NOT NULL,owner_id TEXT NOT NULL,fencing_token BIGINT NOT NULL,expires_at TIMESTAMPTZ NOT NULL,updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`); err != nil {
		t.Fatal(err)
	}
	store := postgresBotLeaseStore{db: pool}
	botID := uuid.NewString()
	tokenA, err := store.Acquire(ctx, botID, "node-a", "owner-a", 120*time.Millisecond)
	if err != nil || tokenA != 1 {
		t.Fatalf("first acquire: token=%d err=%v", tokenA, err)
	}
	if _, err = store.Acquire(ctx, botID, "node-b", "owner-b", time.Second); !errors.Is(err, ErrBotLeaseHeld) {
		t.Fatalf("competing owner acquired live lease: %v", err)
	}
	if err = store.Renew(ctx, botID, "owner-a", tokenA, 120*time.Millisecond); err != nil {
		t.Fatalf("renew: %v", err)
	}
	time.Sleep(180 * time.Millisecond)
	tokenB, err := store.Acquire(ctx, botID, "node-b", "owner-b", time.Second)
	if err != nil || tokenB != tokenA+1 {
		t.Fatalf("takeover: token=%d err=%v", tokenB, err)
	}
	if err = store.Renew(ctx, botID, "owner-a", tokenA, time.Second); !errors.Is(err, ErrBotLeaseHeld) {
		t.Fatalf("stale owner renewed fenced lease: %v", err)
	}
	if err = store.Release(ctx, botID, "owner-a", tokenA); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err = pool.QueryRow(ctx, `SELECT owner_id FROM bot_runtime_leases WHERE bot_id=$1`, botID).Scan(&owner); err != nil || owner != "owner-b" {
		t.Fatalf("stale release removed current owner: owner=%s err=%v", owner, err)
	}
}
