package ruleengine

import (
	"context"
	"strings"
	"testing"
)

func TestLoadSubflowRequiresLockedVersion(t *testing.T) {
	engine := &Engine{}
	_, _, err := engine.loadSubflow(context.Background(), "tenant", Action{Type: "call_subflow", Config: map[string]interface{}{"subflow_name": "moderate"}})
	if err == nil || !strings.Contains(err.Error(), "version is required") {
		t.Fatalf("expected locked version error, got %v", err)
	}
}

func TestExecuteActionTreeRejectsExcessiveSubflowDepth(t *testing.T) {
	engine := &Engine{}
	results, _ := engine.executeActionTree(context.Background(), Rule{TenantID: "tenant"}, "bot", nil, nil, nil, 9, map[string]bool{})
	if len(results) != 1 || !strings.Contains(results[0], "maximum execution depth") {
		t.Fatalf("unexpected results: %#v", results)
	}
}
