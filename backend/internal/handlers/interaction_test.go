package handlers

import "testing"

func TestEmptyInteraction(t *testing.T) {
	cfg := emptyInteraction("bot", -1001)
	if cfg.SchemaVersion != 1 || cfg.BotID != "bot" || cfg.ChatID != -1001 || len(cfg.Commands) != 0 || len(cfg.Menus) != 0 {
		t.Fatalf("unexpected empty interaction: %#v", cfg)
	}
	if interactionChecksum([]byte("same")) != interactionChecksum([]byte("same")) || interactionChecksum([]byte("same")) == interactionChecksum([]byte("different")) {
		t.Fatal("interaction checksum is not stable")
	}
}
