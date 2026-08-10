package ruleengine

import (
	"context"
	"testing"

	telebot "gopkg.in/telebot.v3"
)

func newTestEngine() *Engine {
	return NewEngine(nil, nil, nil)
}

func TestEvaluateMessage_KeywordMatch(t *testing.T) {
	rule := Rule{
		Enabled: true,
		Trigger: TriggerConfig{Type: TriggerMessage},
		Conditions: []Condition{
			{Field: "text", Operator: "contains", Value: "spam"},
		},
	}
	msg := &telebot.Message{
		Text:   "this is spam",
		Sender: &telebot.User{ID: 1, Username: "bob"},
		Chat:   &telebot.Chat{ID: 100},
	}
	matched, err := newTestEngine().EvaluateMessage(context.Background(), rule, msg)
	if err != nil {
		t.Fatal(err)
	}
	if !matched {
		t.Fatalf("expected keyword match, got no match")
	}
}

func TestEvaluateMessage_NoMatch(t *testing.T) {
	rule := Rule{
		Enabled: true,
		Trigger: TriggerConfig{Type: TriggerMessage},
		Conditions: []Condition{
			{Field: "text", Operator: "contains", Value: "spam"},
		},
	}
	msg := &telebot.Message{
		Text:   "hello world",
		Sender: &telebot.User{ID: 1},
		Chat:   &telebot.Chat{ID: 100},
	}
	matched, _ := newTestEngine().EvaluateMessage(context.Background(), rule, msg)
	if matched {
		t.Fatalf("expected no match for unrelated text")
	}
}

func TestEvaluateMessage_Disabled(t *testing.T) {
	rule := Rule{
		Enabled: false,
		Trigger: TriggerConfig{Type: TriggerMessage},
		Conditions: []Condition{
			{Field: "text", Operator: "contains", Value: "x"},
		},
	}
	msg := &telebot.Message{Text: "x", Sender: &telebot.User{ID: 1}, Chat: &telebot.Chat{ID: 100}}
	matched, _ := newTestEngine().EvaluateMessage(context.Background(), rule, msg)
	if matched {
		t.Fatalf("disabled rule must never match")
	}
}

func TestEvaluateMemberJoin_Match(t *testing.T) {
	rule := Rule{
		Enabled: true,
		Trigger: TriggerConfig{Type: TriggerMemberJoin},
		Conditions: []Condition{
			{Field: "username", Operator: "contains", Value: "bad"},
		},
	}
	msg := &telebot.Message{
		Sender:     &telebot.User{ID: 1, Username: "baduser"},
		UserJoined: &telebot.User{ID: 1, Username: "baduser"},
		Chat:       &telebot.Chat{ID: 100},
	}
	matched, _ := newTestEngine().EvaluateMemberJoin(context.Background(), rule, msg)
	if !matched {
		t.Fatalf("expected member_join match on username 'baduser'")
	}
}

func TestEvaluateMemberLeave_NoMatchForJoinTrigger(t *testing.T) {
	rule := Rule{
		Enabled: true,
		Trigger: TriggerConfig{Type: TriggerMemberLeave},
		Conditions: []Condition{
			{Field: "username", Operator: "contains", Value: "bad"},
		},
	}
	msg := &telebot.Message{
		Sender:   &telebot.User{ID: 1, Username: "gooduser"},
		UserLeft: &telebot.User{ID: 1, Username: "gooduser"},
		Chat:     &telebot.Chat{ID: 100},
	}
	matched, _ := newTestEngine().EvaluateMemberLeave(context.Background(), rule, msg)
	if matched {
		t.Fatalf("expected no match for username 'gooduser'")
	}
}
