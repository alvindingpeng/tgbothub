package handlers

import (
	"encoding/json"
	"slices"
	"testing"
)

func menuNames(entries []map[string]interface{}) []string {
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry["command"].(string)
	}
	return names
}

func TestPublishedMenusMergeEffectiveBuiltins(t *testing.T) {
	var items []CommandSettingItem
	for _, name := range []string{"custom", "disabled", "hidden", "unlisted", "private", "admin", "restricted", "later", "later_admin", "off", "legacy_hidden", "legacy_unlisted"} {
		items = append(items, CommandSettingItem{CommandName: name, Description: "native", SkillEnabled: name != "off", Visible: name != "legacy_hidden", InMenu: name != "legacy_unlisted", AdminOnly: name == "admin" || name == "later_admin"})
	}
	users, admins := publishedMenus([]json.RawMessage{
		json.RawMessage(`{"name":"/custom","description":"override","enabled":true,"scope":{"visible":true,"in_menu":true}}`),
		json.RawMessage(`{"name":"disabled","enabled":false,"scope":{"visible":true,"in_menu":true}}`),
		json.RawMessage(`{"name":"/HIDDEN","enabled":true,"scope":{"visible":false,"in_menu":true}}`),
		json.RawMessage(`{"name":"unlisted","enabled":true,"scope":{"visible":true,"in_menu":false}}`),
		json.RawMessage(`{"name":"private","enabled":true,"scope":{"visible":true,"in_menu":true,"visibility":"whitelist"}}`),
		json.RawMessage(`{"name":"admin","enabled":true,"menu_only":true,"scope":{"visible":true,"in_menu":true}}`),
		json.RawMessage(`{"name":"restricted","enabled":true,"menu_only":true,"scope":{"visible":true,"in_menu":true,"visibility":"admin"}}`),
		json.RawMessage(`{"name":"legacy_unlisted","enabled":true,"menu_only":true,"scope":{"visible":true,"in_menu":true}}`),
	}, items)
	if !slices.Equal(menuNames(users), []string{"custom", "later"}) || !slices.Equal(menuNames(admins), []string{"custom", "later", "admin", "restricted", "later_admin"}) || users[0]["description"] != "override" {
		t.Fatalf("unexpected merged commands: users=%v admins=%v", users, admins)
	}
}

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
