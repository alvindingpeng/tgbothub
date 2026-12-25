package skills

import "testing"

func TestPreviewHasNoOutboundDependencies(t *testing.T) {
	if got := Preview(&Welcome{}, map[string]any{"welcome_text": "{name} / {chat_title}"}, "fixture"); len(got) != 1 || got[0] != "张三 / fixture" {
		t.Fatalf("welcome: %v", got)
	}
	cfg := map[string]any{"rules": []any{map[string]any{"keyword": "Hi", "replies": []any{"first", "second"}}}, "match_mode": "exact"}
	if len(Preview(&AutoReply{}, cfg, "hi")) != 2 || len(Preview(&AutoReply{}, cfg, "hi there")) != 0 {
		t.Fatal("reply filtering drifted")
	}
	commands := map[string]any{"commands": []any{map[string]any{"name": "test", "response": "hello"}}}
	if len(Preview(&CustomCommands{}, commands, "/test@bot param")) != 1 {
		t.Fatal("command not matched")
	}
	if len(Preview(&TypeLocks{}, map[string]any{"lock_text": true}, "text")) != 1 {
		t.Fatal("lock_text not enforced")
	}
	if len(Preview(&AIAssistant{}, nil, "/ai question")) != 1 || Preview(&Commerce{}, nil, "/buy") != nil {
		t.Fatal("invalid preview capability")
	}
}
