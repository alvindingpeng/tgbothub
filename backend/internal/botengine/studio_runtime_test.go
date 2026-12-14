package botengine

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/skills"
	telebot "gopkg.in/telebot.v3"
)

func TestStudioButtonDispatchesNativeSkill(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not configured")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	ctx := context.Background()
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	prev := database.Pool
	database.Pool = db
	defer func() { database.Pool = prev }()
	_, err = db.Exec(ctx, `CREATE TEMP TABLE skill_instances(bot_id text,chat_id bigint,skill_id text,config jsonb,enabled boolean);
		INSERT INTO skill_instances VALUES('fixture',-2,'checkin','{"test":true}',true);
		CREATE TEMP TABLE command_settings(bot_id text,chat_id bigint,command_name text,admin_only boolean,visible boolean);
		CREATE TEMP TABLE bots(id text,tenant_id text);
		CREATE TEMP TABLE system_settings(key text,value text);`)
	if err != nil {
		t.Fatal(err)
	}
	bot, err := telebot.NewBot(telebot.Settings{Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	i := Instance{ID: "fixture", Registry: skills.NewRegistry(), Bot: bot}
	if err := i.Registry.Register(&skills.Checkin{}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	err = i.Registry.CommandRegistry().Register("checkin", "checkin_probe", "fixture", false, func(c telebot.Context) error {
		calls++
		if c.Sender().ID != 17 || c.Message().Payload != "argument" || c.Get("skill_ctx").(skills.SkillContext).Config["test"] != true {
			t.Fatal("lost caller, arguments or live skill configuration")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	entry := studioCacheEntry{expires: time.Now().Add(time.Minute)}
	entry.config.Commands = []studioCommand{{Name: "checkin_probe", Enabled: true, MenuOnly: true}}
	studioConfigCache.Store("fixture:-2", entry)
	defer studioConfigCache.Delete("fixture:-2")
	cb := &telebot.Callback{Sender: &telebot.User{ID: 17}, Message: &telebot.Message{Chat: &telebot.Chat{ID: -2, Type: telebot.ChatGroup}, Sender: &telebot.User{ID: 88}}}
	if !i.runButtonCommand(cb, "/checkin_probe", "argument", true) || calls != 1 || cb.Message.Sender.ID != 88 {
		t.Fatal("button did not invoke native handler exactly once")
	}
	entry.config.Commands[0].Enabled = false
	if i.runButtonCommand(cb, "checkin_probe", "argument", true) || calls != 1 {
		t.Fatal("disabled command was invoked")
	}
}

func TestCommandName(t *testing.T) {
	tests := map[string]string{
		"/hello": "hello", "/HELLO arg": "hello", "/hello@mybot arg": "hello", "hello": "", "": "",
	}
	for input, want := range tests {
		if got := commandName(input); got != want {
			t.Fatalf("commandName(%q)=%q, want %q", input, got, want)
		}
	}
}
