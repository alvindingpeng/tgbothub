package middleware

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/database"
)

func TestGenerateSessionTokenPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1 // Temporary tables are visible only to this connection.
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	oldPool, oldSecret := database.Pool, jwtSecret
	t.Cleanup(func() { database.Pool, jwtSecret = oldPool, oldSecret })
	database.Pool = pool
	InitJWT("local-session-test-key")
	const userID = "bc3c0a96-ef86-4cf9-a276-54eebbc44238"
	if _, err := pool.Exec(ctx, `
		CREATE TEMP TABLE users (id UUID PRIMARY KEY, token_version BIGINT NOT NULL);
		CREATE TEMP TABLE auth_sessions (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id),
			token_hash TEXT NOT NULL UNIQUE, user_agent TEXT NOT NULL, client_ip TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), revoked_at TIMESTAMPTZ, expires_at TIMESTAMPTZ NOT NULL
		);`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users VALUES ($1, 7)`, userID); err != nil {
		t.Fatal(err)
	}
	token, err := GenerateSessionToken(userID, "session@example.test", "user", "127.0.0.1", "test")
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}
	claims, err := ParseToken(token)
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}
	if claims["user_id"] != userID || claims["tv"] != float64(7) || !validateSession(claims) {
		t.Fatal("token did not validate against the persisted session and current user version")
	}
	if _, err := pool.Exec(ctx, `UPDATE auth_sessions SET revoked_at=NOW() WHERE user_id=$1`, userID); err != nil {
		t.Fatal(err)
	}
	if validateSession(claims) {
		t.Fatal("revoked session still validates")
	}
}
