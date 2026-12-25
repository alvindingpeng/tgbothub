package skills

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCheckinRollbackAndConcurrentAward(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "checkin_test_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	mig, err := os.ReadFile("../../migrations/015_checkin.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(mig))
	s := SkillContext{BotID: "bot", ChatID: -10, DB: db}
	day := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	exec("ALTER TABLE user_points ADD CONSTRAINT test_failure CHECK(points<1)")
	if _, _, _, err := awardCheckin(ctx, s, 1, "member", day); err == nil {
		t.Fatal("expected failure")
	}
	exec("ALTER TABLE user_points DROP CONSTRAINT test_failure")
	results := make(chan error, 12)
	for range 12 {
		go func() { _, _, _, err := awardCheckin(ctx, s, 1, "member", day); results <- err }()
	}
	wins := 0
	for range 12 {
		err := <-results
		if err == nil {
			wins++
		} else if err != pgx.ErrNoRows {
			t.Error(err)
		}
	}
	if wins != 1 {
		t.Fatalf("awards=%d", wins)
	}
	points, streak, total, err := awardCheckin(ctx, s, 1, "member", day.AddDate(0, 0, 1))
	if err != nil || points != 15 || streak != 2 || total != 25 {
		t.Fatalf("%d, %d, %d, %v", points, streak, total, err)
	}
}
