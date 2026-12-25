package handlers

import "testing"

func TestMenuState(t *testing.T) {
	expected := []map[string]interface{}{{"command": "start", "description": "Start"}}
	for _, c := range []struct {
		raw  string
		want string
	}{
		{`{"ok":true,"result":[{"command":"start","description":"Start"}]}`, "ok"},
		{`{"ok":true,"result":[{"command":"start","description":"Other"}]}`, "drift"},
		{`{"ok":true,"result":[]}`, "drift"},
		{`{"ok":false}`, "unknown"},
		{`{"ok":true}`, "unknown"},
	} {
		if got := menuState([]byte(c.raw), expected); got != c.want {
			t.Fatalf("%s: got %s want %s", c.raw, got, c.want)
		}
	}
	if menuState([]byte(`{"ok":true,"result":[]}`), nil) != "ok" {
		t.Fatal("empty command scope should be synchronized")
	}
}
