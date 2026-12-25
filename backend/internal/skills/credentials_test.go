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
	if err := (&AIAssistant{}).Manifest().EncryptSecrets(config); err != nil {
		t.Fatal(err)
	}
	if value := config["api_key"].(string); !strings.HasPrefix(value, encryptedAPIKeyPrefix) || strings.Contains(value, secret) {
		t.Fatal("stored key is not encrypted")
	}
	if readAPIKey(config) != secret {
		t.Fatal("worker could not decrypt the stored key")
	}
	if err := (&AIAssistant{}).Manifest().EncryptSecrets(config); err == nil {
		t.Fatal("client-supplied ciphertext must be rejected")
	}
	blank := map[string]interface{}{"api_key": ""}
	if err := (&AIAssistant{}).Manifest().EncryptSecrets(blank); err != nil || len(blank) != 0 {
		t.Fatal("blank key must not overwrite the stored credential")
	}
	if readAPIKey(map[string]interface{}{"api_key": encryptedAPIKeyPrefix + "invalid"}) != "" {
		t.Fatal("invalid ciphertext must not be sent to the provider")
	}
}
func TestManifestSecrets(t *testing.T) {
	middleware.InitEncryption(strings.Repeat("k", 32))
	m := SkillManifest{SecretFields: []string{"token", "another"}}
	c := map[string]any{"token": "fixture", "another": "", "label": "visible"}
	if err := m.EncryptSecrets(c); err != nil {
		t.Fatal(err)
	}
	if c["token"] == "fixture" || c["another"] != nil {
		t.Fatal("plaintext or blank persisted")
	}
	if err := m.EncryptSecrets(c); err == nil {
		t.Fatal("accepted client ciphertext")
	}
	has := m.RedactSecrets(c)
	if !has["token"] || has["another"] || len(c) != 1 {
		t.Fatal("expected only label")
	}
}
