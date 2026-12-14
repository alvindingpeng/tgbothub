package skills

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDeliveryClaimsAndRetries(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	bg := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	db, err := pgxpool.NewWithConfig(bg, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(bg, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TEMP TABLE chats(bot_id uuid,id bigint,PRIMARY KEY(bot_id,id))")
	migration, err := os.ReadFile("../../migrations/039_skill_deliveries.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec("CREATE TEMP TABLE" + string(migration[len("CREATE TABLE"):]))
	exec("INSERT INTO chats VALUES ('00000000-0000-0000-0000-000000000001',-1)")
	ctx := SkillContext{DB: db, BotID: "00000000-0000-0000-0000-000000000001", ChatID: -1}
	calls := 0
	send := func() error {
		calls++
		if calls <= 5 {
			return errors.New("rejected")
		}
		return nil
	}
	run := func() bool { return deliver(ctx, "reminder", "10", 100, send) }
	for attempt := 1; attempt <= 5; attempt++ {
		if run() || run() || calls != attempt {
			t.Fatalf("attempt %d: sends=%d", attempt, calls)
		}
		exec("UPDATE pg_temp.skill_deliveries SET next_attempt=now()")
	}
	if run() || calls != 5 {
		t.Fatal("exhausted delivery retried without request")
	}
	exec("UPDATE pg_temp.skill_deliveries SET state='retry',attempts=0 WHERE state='failed'")
	if !run() || !run() || calls != 6 {
		t.Fatalf("manual retry or duplicate suppression failed: sends=%d", calls)
	}
}
