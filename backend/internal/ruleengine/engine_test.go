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

func TestParseChatTargetAcceptsNegativeTelegramIDs(t *testing.T) {
	chat, err := parseChatTarget("-1001234567890")
	if err != nil || chat.ID != -1001234567890 || chat.Username != "" {
		t.Fatalf("negative chat id was not parsed: %#v, %v", chat, err)
	}
	chat, err = parseChatTarget("@support")
	if err != nil || chat.Username != "support" {
		t.Fatalf("username target was not parsed: %#v, %v", chat, err)
	}
}

func TestSimulateActionsTakesMatchingBranch(t *testing.T) {
	actions := []Action{{Type: "branch", Branch: &Branch{
		If:   BranchCondition{Source: "message", Key: "text", Operator: "contains", Value: "ok"},
		Then: []Action{{Type: "reply", Config: map[string]interface{}{"node_id": "yes"}}},
		Else: []Action{{Type: "reply", Config: map[string]interface{}{"node_id": "no"}}},
	}}}
	steps := SimulateActions(actions, map[string]interface{}{"text": "looks ok"}, nil)
	if len(steps) != 3 || steps[0].Output["branch_taken"] != "then" || steps[1].Status != "planned" || steps[2].Status != "skipped" {
		t.Fatalf("unexpected branch simulation: %#v", steps)
	}
}

func TestLegacyIfActionDecodesBranch(t *testing.T) {
	action := Action{Type: "if", Config: map[string]interface{}{
		"if":   map[string]interface{}{"key": "text", "operator": "equals", "value": "ok"},
		"then": []interface{}{map[string]interface{}{"type": "reply", "config": map[string]interface{}{"text": "yes"}}},
		"else": []interface{}{},
	}}
	branch, ok, err := branchForAction(action)
	if err != nil || !ok || len(branch.Then) != 1 || branch.If.Key != "text" {
		t.Fatalf("legacy if not decoded: %#v, %v, %v", branch, ok, err)
	}
}
