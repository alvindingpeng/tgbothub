package ruleengine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	telebot "gopkg.in/telebot.v3"
)

func TestResolveJSONTemplateEscapesEventData(t *testing.T) {
	values := map[string]string{"text": "said \"hello\"\nnext", "username": "alice"}
	raw, err := resolveJSONTemplate(`{"message":"{{event.text}}","users":["@{{event.username}}"]}`, values)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if got["message"] != values["text"] || got["users"].([]interface{})[0] != "@alice" {
		t.Fatalf("unexpected rendered JSON: %#v", got)
	}
}

func TestPlanRuleResolvesMessageVariablesForStudio(t *testing.T) {
	chatID := int64(-123)
	matched, steps := (&Engine{}).PlanRule(context.Background(), Rule{
		Trigger: TriggerConfig{Type: TriggerMessage}, ChatID: &chatID,
		Actions: []Action{{Type: "reply", Config: map[string]interface{}{"text": "Hello {{event.username}}: {{event.text}}"}}},
	}, map[string]interface{}{"chat_id": chatID, "user_id": 42, "username": "alice", "text": `say "hi"`})
	if !matched || len(steps) != 1 || steps[0].Status != "planned" {
		t.Fatalf("unexpected simulation: matched=%v steps=%#v", matched, steps)
	}
	if got := steps[0].Output["resolved_text"]; got != `Hello alice: say "hi"` {
		t.Fatalf("template was not rendered: %#v", got)
	}
}

func TestValidateActionTemplatesUsesTriggerContract(t *testing.T) {
	actions := []Action{{Type: "branch", Branch: &Branch{Then: []Action{{Type: "reply", Config: map[string]interface{}{"text": "{{event.user_id}}"}}}}}}
	issues := ValidateActionTemplates(actions, TriggerScheduled)
	if len(issues) != 1 || issues[0].Code != "unavailable_event_variable" || !strings.Contains(issues[0].Message, "event.user_id") {
		t.Fatalf("expected unavailable user variable issue, got %#v", issues)
	}
	if got := ValidateActionTemplates(actions, TriggerMemberJoin); len(got) != 0 {
		t.Fatalf("member-join identity variables should be available: %#v", got)
	}
	if got := ValidateActionTemplates([]Action{{Type: "webhook", Config: map[string]interface{}{"body_template": `not-json`}}}, TriggerMessage); len(got) != 1 || got[0].Code != "invalid_body_template" {
		t.Fatalf("expected invalid webhook body issue, got %#v", got)
	}
}

func TestEventTemplateValuesPreserveMessageAndTrigger(t *testing.T) {
	msg := &telebot.Message{ID: 7, Chat: &telebot.Chat{ID: -7}, Sender: &telebot.User{ID: 42, Username: "alice"}, Text: "hello"}
	values := eventTemplateValues("skill.rules.accepted", msg, nil)
	for key, want := range map[string]string{"trigger_type": "skill.rules.accepted", "chat_id": "-7", "user_id": "42", "username": "alice"} {
		if values[key] != want {
			t.Errorf("%s: got %q, want %q", key, values[key], want)
		}
	}
	if _, ok := values["message_id"]; ok {
		t.Fatal("skill events do not have source messages")
	}
	messageValues := eventTemplateValues(TriggerMessage, msg, nil)
	if messageValues["message_id"] != "7" || messageValues["text"] != "hello" {
		t.Fatalf("message variables unavailable: %v", messageValues)
	}
}

func TestCommercePaidTemplateContract(t *testing.T) {
	variables := TemplateVariables("skill.commerce.paid")
	if strings.Contains(strings.Join(variables, ","), "message_id") {
		t.Error("orders have no source message")
	}
	for _, want := range []string{"event.order_number", "event.product_name", "event.amount", "event.currency"} {
		if !strings.Contains(strings.Join(variables, ","), want) {
			t.Errorf("missing commerce template variable %s: %v", want, variables)
		}
	}
	if strings.Contains(strings.Join(variables, ","), "pickup") || strings.Contains(strings.Join(variables, ","), "secret") {
		t.Fatalf("commerce event exposes a sensitive template variable: %v", variables)
	}
	values := eventTemplateValues("skill.commerce.paid", nil, map[string]interface{}{"order_number": "TBH-1", "product_name": "book", "amount": "5.00", "currency": "USD"})
	text, err := resolveEventTemplate("{{event.order_number}} {{event.product_name}} {{event.amount}} {{event.currency}}", values)
	if err != nil || text != "TBH-1 book 5.00 USD" {
		t.Fatalf("commerce variables were not resolved: %q %v", text, err)
	}
}

func TestTemplateEventScope(t *testing.T) {
	msg := &telebot.Message{ID: 7, Chat: &telebot.Chat{ID: -7}, Sender: &telebot.User{ID: 42, Username: "alice"}, Text: "hello"}
	input := map[string]any{"chat_id": -8, "trigger_type": "other", "username": "other", "user": map[string]any{"id": 99}, "amount": "5.00", "message_id": 8}
	values := eventTemplateValues("skill.commerce.paid", msg, input)
	if values["chat_id"] != "-7" || values["user_id"] != "42" || values["username"] != "alice" || values["trigger_type"] != "skill.commerce.paid" || values["text"] != "" || values["message_id"] != "" {
		t.Errorf("unexpected order values: %v", values)
	}
	if values := eventTemplateValues(TriggerScheduled, msg, input); len(values) != 2 || values["chat_id"] != "-7" {
		t.Errorf("unexpected scheduled values: %v", values)
	}
	if _, ok := eventTemplateValues(TriggerMessage, msg, input)["amount"]; ok {
		t.Error("message exposed order data")
	}
}
