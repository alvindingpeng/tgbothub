package commerce

import (
	"regexp"
	"testing"
)

func TestPickupCodeFormatAndHashNormalization(t *testing.T) {
	code, err := newPickupCode()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^TBH-[0-9A-F]{5}-[0-9A-F]{5}-[0-9A-F]{5}-[0-9A-F]{5}$`).MatchString(code) {
		t.Fatalf("unexpected pickup code format: %s", code)
	}
	if hashCode(code) != hashCode("  "+code+"  ") || hashCode(code) != hashCode(stringLower(code)) {
		t.Fatal("pickup code hashing must ignore case and surrounding whitespace")
	}
}

func stringLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}
