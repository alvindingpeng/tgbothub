package skills

import (
	"errors"
	"strings"

	"github.com/telegrambothub/backend/internal/middleware"
)

const encryptedAPIKeyPrefix = "tbh:enc:v1:"

func HasAPIKey(skillID string) bool {
	return skillID == "ai-assistant" || skillID == "voice-transcribe"
}

func EncryptAPIKeyConfig(config map[string]interface{}) error {
	value, exists := config["api_key"]
	if !exists {
		return nil
	}
	key, ok := value.(string)
	if !ok || strings.HasPrefix(key, encryptedAPIKeyPrefix) {
		return errors.New("invalid API key")
	}
	if key == "" {
		delete(config, "api_key")
		return nil
	}
	ciphertext, err := middleware.EncryptToken(key)
	if err != nil {
		return err
	}
	config["api_key"] = encryptedAPIKeyPrefix + ciphertext
	return nil
}

func readAPIKey(config map[string]interface{}) string {
	value := getStringConfig(config, "api_key", "")
	ciphertext, encrypted := strings.CutPrefix(value, encryptedAPIKeyPrefix)
	if !encrypted {
		return value // Legacy rows remain usable until rotated or backfilled.
	}
	key, err := middleware.DecryptToken(ciphertext)
	if err != nil {
		return ""
	}
	return key
}
