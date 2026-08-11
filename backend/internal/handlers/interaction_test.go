package handlers

import (
	"encoding/json"
	"testing"
)

func TestEmptyInteraction(t *testing.T) {
	cfg := emptyInteraction("bot", -1001)
	if cfg.SchemaVersion != 1 || cfg.BotID != "bot" || cfg.ChatID != -1001 || len(cfg.Commands) != 0 || len(cfg.Menus) != 0 {
		t.Fatalf("unexpected empty interaction: %#v", cfg)
	}
	if interactionChecksum([]byte("same")) != interactionChecksum([]byte("same")) || interactionChecksum([]byte("same")) == interactionChecksum([]byte("different")) {
		t.Fatal("interaction checksum is not stable")
	}
}

func TestValidateInteractionConfigRejectsUnsafeCommands(t *testing.T) {
	command := func(name string, enabled bool, actions string) json.RawMessage {
		return json.RawMessage(`{"name":"` + name + `","enabled":` + map[bool]string{true: "true", false: "false"}[enabled] + `,"actions":` + actions + `}`)
	}
	cfg := emptyInteraction("bot", -1001)
	cfg.Commands = []json.RawMessage{
		command("Bad Name", true, `[]`),
		command("duplicate", true, `[{"type":"reply"}]`),
		command("duplicate", true, `[{"type":"reply"}]`),
	}
	issues := validateInteractionConfig(cfg)
	codes := map[string]bool{}
	for _, issue := range issues {
		codes[issue["code"].(string)] = true
	}
	for _, code := range []string{"invalid_command_name", "missing_actions", "duplicate_command"} {
		if !codes[code] {
			t.Fatalf("expected validation issue %q, got %#v", code, issues)
		}
	}
}
