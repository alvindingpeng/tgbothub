package skills

import (
	"strings"
	"testing"

	"github.com/telegrambothub/backend/internal/middleware"
)

func TestSkillAPIKeyConfig(t *testing.T) {
	middleware.InitEncryption(strings.Repeat("t", 32))
	const secret = "test-only-key"
	config := map[string]interface{}{"api_key": secret}
	if err := EncryptAPIKeyConfig(config); err != nil {
		t.Fatal(err)
	}
	if value := config["api_key"].(string); !strings.HasPrefix(value, encryptedAPIKeyPrefix) || strings.Contains(value, secret) {
		t.Fatal("stored key is not encrypted")
	}
	if readAPIKey(config) != secret {
		t.Fatal("worker could not decrypt the stored key")
	}
	if err := EncryptAPIKeyConfig(config); err == nil {
		t.Fatal("client-supplied ciphertext must be rejected")
	}
	blank := map[string]interface{}{"api_key": ""}
	if err := EncryptAPIKeyConfig(blank); err != nil || len(blank) != 0 {
		t.Fatal("blank key must not overwrite the stored credential")
	}
	if readAPIKey(map[string]interface{}{"api_key": encryptedAPIKeyPrefix + "invalid"}) != "" {
		t.Fatal("invalid ciphertext must not be sent to the provider")
	}
}
