package botengine

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/ruleengine"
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

func TestStudioButtonConditionMatchesMessage(t *testing.T) {
	i := Instance{}
	msg := &telebot.Message{Text: "hello there", Sender: &telebot.User{ID: 42, Username: "alice"}}
	tests := []struct {
		name      string
		condition *studioButtonCondition
		want      bool
	}{
		{"disabled", &studioButtonCondition{Enabled: false}, true},
		{"text match", &studioButtonCondition{Enabled: true, If: ruleengine.BranchCondition{Source: "message", Key: "text", Operator: "contains", Value: "hello"}}, true},
		{"negated", &studioButtonCondition{Enabled: true, If: ruleengine.BranchCondition{Source: "message", Key: "username", Operator: "equals", Value: "bob", Negate: true}}, true},
		{"unsupported field", &studioButtonCondition{Enabled: true, If: ruleengine.BranchCondition{Source: "message", Key: "unknown", Operator: "equals", Value: "x"}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := i.studioButtonConditionMatches(tt.condition, msg); got != tt.want {
				t.Fatalf("studioButtonConditionMatches()=%v, want %v", got, tt.want)
			}
		})
	}
}

func TestStudioActionsSucceeded(t *testing.T) {
	if !studioActionsSucceeded(nil) || !studioActionsSucceeded([]string{"sent"}) {
		t.Fatal("successful action results were treated as failures")
	}
	if studioActionsSucceeded([]string{"sent", "❌ delivery failed"}) {
		t.Fatal("failed action results were treated as successful")
	}
}

func TestStudioInlineButtonBehaviors(t *testing.T) {
	query := &struct {
		Query             string `json:"query"`
		AllowUserChats    bool   `json:"allow_user_chats"`
		AllowBotChats     bool   `json:"allow_bot_chats"`
		AllowGroupChats   bool   `json:"allow_group_chats"`
		AllowChannelChats bool   `json:"allow_channel_chats"`
	}{Query: "find", AllowUserChats: true, AllowGroupChats: true}
	tests := []struct {
		name  string
		b     studioButton
		check func(telebot.InlineButton) bool
	}{
		{"url", studioButton{Text: "URL", Behavior: studioBehavior{Type: "url", URL: &struct {
			Href string `json:"href"`
		}{Href: "https://example.com"}}}, func(b telebot.InlineButton) bool { return b.URL == "https://example.com" && b.Data == "" }},
		{"web app", studioButton{Text: "App", Behavior: studioBehavior{Type: "web_app", WebApp: &struct {
			Href string `json:"href"`
		}{Href: "https://example.com/app"}}}, func(b telebot.InlineButton) bool { return b.WebApp != nil && b.WebApp.URL == "https://example.com/app" }},
		{"share", studioButton{Text: "Share", Behavior: studioBehavior{Type: "share", Share: &struct {
			Query string `json:"query"`
		}{Query: "hello"}}}, func(b telebot.InlineButton) bool { return b.InlineQuery == "hello" }},
		{"switch current", studioButton{Text: "Current", Behavior: studioBehavior{Type: "switch_inline_current", SwitchInlineCurrent: query}}, func(b telebot.InlineButton) bool { return b.InlineQueryChat == "find" }},
		{"switch chosen", studioButton{Text: "Chosen", Behavior: studioBehavior{Type: "switch_inline_chosen", SwitchInlineChosen: query}}, func(b telebot.InlineButton) bool {
			return b.InlineQueryChosenChat != nil && b.InlineQueryChosenChat.Query == "find" && b.InlineQueryChosenChat.AllowUserChats && b.InlineQueryChosenChat.AllowGroupChats
		}},
		{"login", studioButton{Text: "Login", Behavior: studioBehavior{Type: "login_url", LoginURL: &struct {
			URL                string `json:"url"`
			ForwardText        string `json:"forward_text"`
			BotUsername        string `json:"bot_username"`
			RequestWriteAccess bool   `json:"request_write_access"`
		}{URL: "https://example.com/login", ForwardText: "Continue", BotUsername: "sample_bot", RequestWriteAccess: true}}}, func(b telebot.InlineButton) bool {
			return b.Login != nil && b.Login.URL == "https://example.com/login" && b.Login.WriteAccess
		}},
		{"callback", studioButton{ID: "go", Text: "Go", Behavior: studioBehavior{Type: "navigate"}}, func(b telebot.InlineButton) bool { return b.Data == "studio:menu:go" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := studioInlineButton(tt.b, "menu"); !tt.check(got) {
				t.Fatalf("unexpected inline button: %#v", got)
			}
		})
	}
}

func TestStudioCallbackRechecksUserConditions(t *testing.T) {
	i := Instance{}
	msg := &telebot.Message{Sender: &telebot.User{ID: 42, Username: "alice"}}
	if !i.studioButtonConditionMatchesCallback(&studioButtonCondition{Enabled: true, If: ruleengine.BranchCondition{Source: "message", Key: "user_id", Operator: "equals", Value: "42"}}, msg) {
		t.Fatal("matching callback user should pass")
	}
	if i.studioButtonConditionMatchesCallback(&studioButtonCondition{Enabled: true, If: ruleengine.BranchCondition{Source: "message", Key: "user_id", Operator: "equals", Value: "7"}}, msg) {
		t.Fatal("non-matching callback user should fail")
	}
	if !i.studioButtonConditionMatchesCallback(&studioButtonCondition{Enabled: true, If: ruleengine.BranchCondition{Source: "message", Key: "text", Operator: "equals", Value: "original input"}}, msg) {
		t.Fatal("message-derived display condition must not be compared to the rendered callback message")
	}
}

func TestStudioButtonPage(t *testing.T) {
	buttons := []studioButton{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}, {ID: "5"}}
	page, current, total := studioButtonPage(buttons, 1, 2)
	if current != 1 || total != 3 || len(page) != 2 || page[0].ID != "3" || page[1].ID != "4" {
		t.Fatalf("unexpected middle page: %#v page=%d total=%d", page, current, total)
	}
	page, current, total = studioButtonPage(buttons, 9, 2)
	if current != 2 || total != 3 || len(page) != 1 || page[0].ID != "5" {
		t.Fatalf("page was not clamped: %#v page=%d total=%d", page, current, total)
	}
	page, current, total = studioButtonPage(nil, 3, 0)
	if current != 0 || total != 0 || len(page) != 0 {
		t.Fatalf("empty page was not handled: %#v page=%d total=%d", page, current, total)
	}
}
