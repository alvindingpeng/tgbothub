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

func TestMigrationHandoffRequiresSourceReleaseAndTargetLease(t *testing.T) {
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
	schema := "handoff_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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
	botID, migrationID := uuid.NewString(), uuid.NewString()
	schemaSQL := []string{
		`CREATE TABLE bots(id UUID PRIMARY KEY,node_id TEXT,updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
		`CREATE TABLE nodes(id TEXT PRIMARY KEY,fencing_token BIGINT NOT NULL,
			last_ack_at TIMESTAMPTZ,ack_kind TEXT,ack_ref TEXT,
			ack_payload JSONB NOT NULL DEFAULT '{}',updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
		`CREATE TABLE node_migrations(id UUID PRIMARY KEY,bot_id UUID NOT NULL,
			source_node_id TEXT NOT NULL,target_node_id TEXT NOT NULL,
			target_fencing_token BIGINT NOT NULL,status TEXT NOT NULL,
			expires_at TIMESTAMPTZ NOT NULL,completed_at TIMESTAMPTZ,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
		`CREATE TABLE bot_runtime_leases(bot_id UUID PRIMARY KEY,node_id TEXT NOT NULL,
			owner_id TEXT NOT NULL,fencing_token BIGINT NOT NULL,
			expires_at TIMESTAMPTZ NOT NULL,updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
	}
	for _, statement := range schemaSQL {
		if _, err = pool.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO bots(id,node_id) VALUES($1,'node-a')`, botID); err != nil {
		t.Fatal(err)
	}

	if _, err = pool.Exec(ctx, `INSERT INTO nodes(id,fencing_token) VALUES('node-a',1),('node-b',7)`); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO node_migrations(id,bot_id,source_node_id,target_node_id,target_fencing_token,status,expires_at)
		VALUES($1,$2,'node-a','node-b',7,'starting_target',NOW()+INTERVAL '2 minutes')`, migrationID, botID); err != nil {
		t.Fatal(err)
	}
	store := postgresBotLeaseStore{db: pool}
	_, err = store.Acquire(ctx, botID, "node-a", "source-a", 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Acquire(ctx, botID, "node-b", "target-b", 30*time.Second); !errors.Is(err, ErrBotLeaseHeld) {
		t.Fatalf("target acquired lease before source release: %v", err)
	}
	if err = FinalizeMigrationForNode(ctx, pool, migrationID, "node-b"); !errors.Is(err, ErrMigrationLease) {
		t.Fatalf("migration finalized without target lease: %v", err)
	}

	var owner, assigned string
	var fence int64
	if err = pool.QueryRow(ctx, `SELECT owner_id,fencing_token FROM bot_runtime_leases WHERE bot_id=$1`, botID).Scan(&owner, &fence); err != nil {
		t.Fatal(err)
	}
	if err = store.Release(ctx, botID, owner, fence); err != nil {
		t.Fatal(err)
	}
	targetFence, err := store.Acquire(ctx, botID, "node-b", "target-b", 30*time.Second)
	if err != nil {
		t.Fatalf("target acquire fence=%d err=%v", targetFence, err)
	}
	if err = FinalizeMigrationForNode(ctx, pool, migrationID, "node-b"); err != nil {
		t.Fatal(err)
	}
	var status string
	if err = pool.QueryRow(ctx, `SELECT node_id FROM bots WHERE id=$1`, botID).Scan(&assigned); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `SELECT status FROM node_migrations WHERE id=$1`, migrationID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if assigned != "node-b" || status != "succeeded" {
		t.Fatalf("ownership=%s status=%s, want node-b/succeeded", assigned, status)
	}
}
