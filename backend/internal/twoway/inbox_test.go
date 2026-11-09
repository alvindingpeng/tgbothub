package twoway

import "testing"

func TestIsCommand(t *testing.T) {
	for _, value := range []string{"/start", "  /help", "/redeem ABC"} {
		if !IsCommand(value) {
			t.Fatalf("expected command: %q", value)
		}
	}
	for _, value := range []string{"hello", "price / help", ""} {
		if IsCommand(value) {
			t.Fatalf("unexpected command: %q", value)
		}
	}
}
