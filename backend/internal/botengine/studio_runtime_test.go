package botengine

import "testing"

func TestCommandName(t *testing.T) {
	tests := map[string]string{
		"/hello": "hello", "/HELLO arg": "hello", "/hello@mybot arg": "hello", "hello": "", "": "",
	}
	for input, want := range tests {
		if got := commandName(input); got != want {
			t.Fatalf("commandName(%q)=%q, want %q", input, got, want)
		}
	}
}
