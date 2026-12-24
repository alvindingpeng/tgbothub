package twoway

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	telebot "gopkg.in/telebot.v3"
)

func TestIsCommand(t *testing.T) {
	for _, value := range []string{"/start", "  /help", "/redeem ABC"} {
		if !IsCommand(value) {
			t.Fatalf("expected command: %q", value)
		}
	}
	for _, value := range []string{"hello", "price / help", ""} {
		if IsCommand(value) {
			t.Fatalf("unexpected command: %q", value)
		}
	}
}

func TestNormalizeOperatorIDs(t *testing.T) {
	got := NormalizeOperatorIDs([]int64{22, 11, 22, -5, 0}, 11)
	want := []int64{11, 22}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("NormalizeOperatorIDs() = %v, want %v", got, want)
	}
}

func TestNextOperatorRoundRobin(t *testing.T) {
	operators := []int64{11, 22, 33}
	for offset, want := range []int64{11, 22, 33, 11} {
		if got := nextOperator(operators, int64(offset), 99); got != want {
			t.Fatalf("nextOperator(%d) = %d, want %d", offset, got, want)
		}
	}
	if got := nextOperator(nil, 0, 99); got != 99 {
		t.Fatalf("nextOperator fallback = %d, want 99", got)
	}
}

func TestProcessPrivateMessageKeepsConversationWithAssignedOperator(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "twoway_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, fmt.Sprintf(`CREATE SCHEMA %s`, schema)); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = admin.Exec(ctx, fmt.Sprintf(`DROP SCHEMA %s CASCADE`, schema)) }()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`CREATE TABLE bots(id UUID PRIMARY KEY,tenant_id UUID NOT NULL)`,
		`CREATE TABLE two_way_inboxes(id UUID PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id UUID NOT NULL,bot_id UUID NOT NULL,owner_telegram_user_id BIGINT NOT NULL,operator_telegram_user_ids BIGINT[] NOT NULL DEFAULT '{}',operator_cursor BIGINT NOT NULL DEFAULT 0,enabled BOOLEAN NOT NULL,welcome_message TEXT NOT NULL DEFAULT '',rate_limit_per_minute INT NOT NULL)`,
		`CREATE TABLE two_way_conversations(id UUID PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id UUID NOT NULL,inbox_id UUID NOT NULL,bot_id UUID NOT NULL,telegram_user_id BIGINT NOT NULL,telegram_chat_id BIGINT NOT NULL,username TEXT NOT NULL DEFAULT '',display_name TEXT NOT NULL DEFAULT '',assigned_operator_telegram_user_id BIGINT,status TEXT NOT NULL DEFAULT 'open',last_message_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),UNIQUE(inbox_id,telegram_user_id))`,
		`CREATE TABLE two_way_blocked_users(inbox_id UUID NOT NULL,telegram_user_id BIGINT NOT NULL,PRIMARY KEY(inbox_id,telegram_user_id))`,
		`CREATE TABLE two_way_message_links(id UUID PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id UUID NOT NULL,conversation_id UUID NOT NULL,bot_id UUID NOT NULL,direction TEXT NOT NULL,source_chat_id BIGINT NOT NULL,source_message_id INT NOT NULL,target_chat_id BIGINT,target_message_id INT,delivery_status TEXT NOT NULL DEFAULT 'pending',error TEXT NOT NULL DEFAULT '',created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),delivered_at TIMESTAMPTZ,UNIQUE(bot_id,source_chat_id,source_message_id))`,
		`CREATE TABLE worker_tasks(id UUID PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id UUID NOT NULL,bot_id UUID NOT NULL,kind TEXT NOT NULL,payload JSONB NOT NULL,idempotency_key TEXT NOT NULL,status TEXT NOT NULL DEFAULT 'pending')`,
		`CREATE UNIQUE INDEX worker_tasks_pending_dedupe ON worker_tasks(bot_id,kind,idempotency_key) WHERE idempotency_key<>'' AND status IN ('pending','running')`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	tenantID, botID := uuid.NewString(), uuid.NewString()
	_, err = db.Exec(ctx, `INSERT INTO bots(id,tenant_id) VALUES($1,$2)`, botID, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	var inboxID string
	err = db.QueryRow(ctx, `INSERT INTO two_way_inboxes(tenant_id,bot_id,owner_telegram_user_id,operator_telegram_user_ids,enabled,rate_limit_per_minute)
		VALUES($1,$2,10,ARRAY[10,20],TRUE,60) RETURNING id`, tenantID, botID).Scan(&inboxID)
	if err != nil {
		t.Fatal(err)
	}
	send := func(userID int64, messageID int) {
		t.Helper()
		msg := &telebot.Message{ID: messageID, Chat: &telebot.Chat{ID: userID, Type: telebot.ChatPrivate}, Sender: &telebot.User{ID: userID, FirstName: "User"}, Text: "help"}
		if handled, err := ProcessPrivateMessage(ctx, db, botID, &telebot.Bot{}, msg); err != nil || !handled {
			t.Fatalf("ProcessPrivateMessage() handled=%v err=%v", handled, err)
		}
	}
	send(101, 1)
	send(202, 1)
	send(101, 2)
	rows, err := db.Query(ctx, `SELECT payload FROM worker_tasks ORDER BY idempotency_key`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	deliveries := map[int64]int64{}
	for rows.Next() {
		var raw []byte
		var task CopyTask
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &task); err != nil {
			t.Fatal(err)
		}
		deliveries[task.TelegramUserID] = task.ToChatID
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(deliveries) != 2 || deliveries[101] != 10 || deliveries[202] != 20 {
		t.Fatalf("conversation assignments changed between messages: %#v", deliveries)
	}
}
