package ruleengine

import (
	"context"
	"testing"
)

func TestSkillEventRequiresAction(t *testing.T) {
	issues := newTestEngine().SkillIssues(context.Background(), Rule{Trigger: TriggerConfig{Type: "skill.captcha.passed"}})
	for _, issue := range issues {
		if issue.Code == "empty_actions" && issue.Severity == "error" {
			return
		}
	}
	t.Fatal("skill event with no actions should not be saved")
}

func TestSkillCommandAllowlist(t *testing.T) {
	for _, name := range []string{"rules", "checkin_rank", "lottery_status", "poll_list"} {
		if err := ValidateActionConfig(Action{Type: "call_skill", Config: map[string]any{"command": name}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, cfg := range []map[string]any{nil, {"command": "checkin_reset"}, {"command": "rules", "chat_id": -77}, {"command": "/rules"}} {
		if ValidateActionConfig(Action{Type: "call_skill", Config: cfg}) == nil {
			t.Fatalf("accepted %v", cfg)
		}
	}
}

func TestSkillEventPlanHonorsSourceAndStop(t *testing.T) {
	r := Rule{Trigger: TriggerConfig{Type: "skill.captcha.passed"}, Actions: []Action{
		{Type: "call_skill", Config: map[string]any{"command": "rules"}, OnError: "stop"},
		{Type: "reply", Config: map[string]any{"text": "ok"}},
	}}
	matched, steps := newTestEngine().PlanRule(context.Background(), r, map[string]any{"event_type": "skill.rules.accepted"})
	if matched || len(steps) != 2 || steps[0].Status != "skipped" {
		t.Fatalf("different source: %v %+v", matched, steps)
	}
	matched, steps = newTestEngine().PlanRule(context.Background(), r, map[string]any{"event_type": r.Trigger.Type, "chat_id": -42})
	if matched || len(steps) != 1 || steps[0].NodeID != "trigger" || steps[0].Status != "failed" {
		t.Fatalf("missing binding: %v %+v", matched, steps)
	}
	r.Trigger.Type = TriggerMessage
	_, steps = newTestEngine().PlanRule(context.Background(), r, nil)
	if len(steps) != 2 || steps[0].Status != "failed" || steps[1].Status != "skipped" || steps[1].NodeID != "action-1" {
		t.Fatalf("stop: %+v", steps)
	}
}
