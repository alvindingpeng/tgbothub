package handlers

import (
	"testing"

	"github.com/telegrambothub/backend/internal/ruleengine"
)

func TestSanitizeEventValue(t *testing.T) {
	in := map[string]interface{}{"text": "hello", "user_id": float64(42), "token": "secret", "from": map[string]interface{}{"username": "alice"}}
	out := sanitizeEventValue("", in).(map[string]interface{})
	if out["text"] != "hello" || out["token"] != "[REDACTED]" {
		t.Fatalf("unexpected sanitized event: %#v", out)
	}
	if out["user_id"] == float64(42) || out["from"].(map[string]interface{})["username"] != "[REDACTED]" {
		t.Fatalf("identity was not sanitized: %#v", out)
	}
}

func TestAdvanceDebugHonorsBreakpoint(t *testing.T) {
	s := debugSession{Definition: automationDefinition{Actions: []ruleengine.Action{{Type: "reply", Config: map[string]interface{}{"node_id": "first"}}, {Type: "webhook", Config: map[string]interface{}{"node_id": "second"}}}}, Event: map[string]interface{}{"text": "x"}, Breakpoints: []string{"second"}, Status: "paused"}
	advanceDebug(&s, true)
	if s.Cursor != 1 || len(s.Steps) != 1 || s.Status != "paused" {
		t.Fatalf("expected pause before second node: %#v", s)
	}
	advanceDebug(&s, false)
	if s.Cursor != 2 || s.Status != "completed" {
		t.Fatalf("expected completed session: %#v", s)
	}
}

func TestSimulationStepsAreDeterministic(t *testing.T) {
	d := automationDefinition{Actions: []ruleengine.Action{{Type: "reply", Config: map[string]interface{}{}}}}
	a, b := simulationSteps(d, map[string]interface{}{"text": "x"}), simulationSteps(d, map[string]interface{}{"text": "x"})
	if toString(a) != toString(b) {
		t.Fatalf("steps differ: %#v %#v", a, b)
	}
}

func TestAnalyzeAutomationRequiresLockedSubflowReference(t *testing.T) {
	issues := analyzeAutomation(automationDefinition{Actions: []ruleengine.Action{{Type: "call_subflow", Config: map[string]interface{}{}}}})
	codes := map[interface{}]bool{}
	for _, issue := range issues {
		codes[issue["code"]] = true
	}
	if !codes["subflow_version_required"] || !codes["subflow_reference_required"] {
		t.Fatalf("missing subflow issues: %#v", issues)
	}
}
