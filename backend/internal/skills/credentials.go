package skills

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/middleware"
)

const encryptedAPIKeyPrefix = "tbh:enc:v1:"

func (m SkillManifest) RedactSecrets(config map[string]any) map[string]bool {
	has := map[string]bool{}
	for _, field := range m.SecretFields {
		has[field] = getString(config, field) != ""
		delete(config, field)
	}
	return has
}

// Blank credentials preserve the old key only for the same effective endpoint.
func (m SkillManifest) PreserveSecrets(cfg, old map[string]any) bool {
	for _, key := range m.SecretFields {
		if _, replace := cfg[key]; replace || getString(old, key) == "" {
			continue
		}
		for _, field := range m.ConfigSchema {
			if field.Key != "api_base" && field.Key != "api_url" {
				continue
			}
			fallback, _ := field.Default.(string)
			if getStringConfig(cfg, field.Key, fallback) != getStringConfig(old, field.Key, fallback) {
				return false
			}
		}
		cfg[key] = old[key]
	}
	return true
}

func (m SkillManifest) EncryptSecrets(config map[string]any) error {
	for _, field := range m.SecretFields {
		v, present := config[field]
		if !present {
			continue
		}
		key, ok := v.(string)
		if !ok || strings.HasPrefix(strings.TrimSpace(key), encryptedAPIKeyPrefix) {
			return errors.New("invalid credential")
		}
		if strings.TrimSpace(key) == "" {
			delete(config, field)
			continue
		}
		ciphertext, err := middleware.EncryptToken(key)
		if err != nil {
			return err
		}
		config[field] = encryptedAPIKeyPrefix + ciphertext
	}
	return nil
}

// BackfillSecrets rechecks each value under a row lock so a concurrent rotation wins.
func (r *SkillRegistry) BackfillSecrets(ctx context.Context, db *pgxpool.Pool) (int, error) {
	count := 0
	for _, m := range r.Definitions() {
		for _, field := range m.SecretFields {
			for {
				tx, err := db.Begin(ctx)
				if err != nil {
					return count, err
				}
				var id, value string
				err = tx.QueryRow(ctx, `SELECT id,config->>$2::text FROM skill_instances WHERE skill_id=$1 AND config->>$2::text<>'' AND config->>$2::text NOT LIKE $3 ORDER BY id LIMIT 1 FOR UPDATE`, m.ID, field, encryptedAPIKeyPrefix+"%").Scan(&id, &value)
				if err != nil {
					tx.Rollback(ctx)
					if errors.Is(err, pgx.ErrNoRows) {
						break
					}
					return count, err
				}
				row := map[string]any{field: value}
				err = m.EncryptSecrets(row)
				if err == nil {
					_, err = tx.Exec(ctx, `UPDATE skill_instances SET config=(config-$2::text)||$3::jsonb,updated_at=now() WHERE id=$1`, id, field, row)
				}
				if err != nil {
					tx.Rollback(ctx)
					return count, err
				}
				if err = tx.Commit(ctx); err != nil {
					return count, err
				}
				count++
			}
		}
	}
	return count, nil
}

func readAPIKey(config map[string]interface{}) string {
	value := getStringConfig(config, "api_key", "")
	ciphertext, encrypted := strings.CutPrefix(value, encryptedAPIKeyPrefix)
	if !encrypted {
		return "" // Plaintext is accepted only by the migration, never dispatched.
	}
	key, err := middleware.DecryptToken(ciphertext)
	if err != nil {
		return ""
	}
	return key
}
