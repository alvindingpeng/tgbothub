package database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

var Pool *pgxpool.Pool
var Redis *redis.Client

var migrationFilename = regexp.MustCompile(`^(\d{3})_.+\.sql$`)

func migrationChecksums(sql []byte) (string, []string) {
	normalized := bytes.ReplaceAll(sql, []byte("\r\n"), []byte("\n"))
	canonicalDigest := sha256.Sum256(normalized)
	canonical := hex.EncodeToString(canonicalDigest[:])
	legacyCRLF := bytes.ReplaceAll(normalized, []byte("\n"), []byte("\r\n"))
	legacyDigest := sha256.Sum256(legacyCRLF)
	return canonical, []string{hex.EncodeToString(legacyDigest[:])}
}

func validateMigrationFiles(files []string, migrationDir string) error {
	seen := map[int]string{}
	for _, file := range files {
		name := filepath.Base(file)
		match := migrationFilename.FindStringSubmatch(name)
		if match == nil {
			return fmt.Errorf("invalid migration filename %s", name)
		}
		version, _ := strconv.Atoi(match[1])
		// Versions before 025 are legacy and include duplicate numbers. New migrations are strict.
		if version < 25 {
			continue
		}
		if previous, ok := seen[version]; ok {
			return fmt.Errorf("duplicate migration version %03d: %s and %s", version, previous, name)
		}
		seen[version] = name
		if _, err := os.Stat(filepath.Join(migrationDir, "down", strings.TrimSuffix(name, ".sql")+".down.sql")); err != nil {
			return fmt.Errorf("migration %s has no down script", name)
		}
	}
	return nil
}

// Connect 连接 PostgreSQL
func Connect(databaseURL string) error {
	var err error
	Pool, err = pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		return fmt.Errorf("无法连接数据库: %w", err)
	}

	if err := Pool.Ping(context.Background()); err != nil {
		return fmt.Errorf("数据库 ping 失败: %w", err)
	}

	return nil
}

func GetSetting(ctx context.Context, key, fallback string) string {
	if Pool == nil {
		return fallback
	}
	var value string
	if err := Pool.QueryRow(ctx,
		`SELECT value FROM system_settings WHERE key=$1`, key).Scan(&value); err != nil {
		return fallback
	}
	return value
}

func GetBoolSetting(ctx context.Context, key string, fallback bool) bool {
	return ParseBoolSetting(GetSetting(ctx, key, ""), fallback)
}

func ParseBoolSetting(raw string, fallback bool) bool {
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

func GetIntSetting(ctx context.Context, key string, fallback int) int {
	raw := GetSetting(ctx, key, "")
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

// ConnectRedis 连接 Redis
func ConnectRedis(addr string) error {
	Redis = redis.NewClient(&redis.Options{
		Addr: addr,
	})
	if err := Redis.Ping(context.Background()).Err(); err != nil {
		return fmt.Errorf("Redis ping 失败: %w", err)
	}
	return nil
}

// Migrate 执行迁移文件
func Migrate(databaseURL string) error {
	if _, err := Pool.Exec(context.Background(), `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename TEXT PRIMARY KEY,
			checksum TEXT,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		ALTER TABLE schema_migrations ADD COLUMN IF NOT EXISTS checksum TEXT
	`); err != nil {
		return fmt.Errorf("创建迁移版本表失败: %w", err)
	}

	// 查找 migrations 目录
	migrationDir := "/app/migrations"
	if _, err := os.Stat(migrationDir); os.IsNotExist(err) {
		// 开发环境回退路径
		migrationDir = filepath.Join("migrations")
	}

	// 读取并执行所有 .sql 文件
	files, err := filepath.Glob(filepath.Join(migrationDir, "*.sql"))
	if err != nil {
		return fmt.Errorf("读取迁移文件失败: %w", err)
	}
	sort.Strings(files)
	if err := validateMigrationFiles(files, migrationDir); err != nil {
		return err
	}

	for _, file := range files {
		filename := filepath.Base(file)
		sql, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("读取 %s 失败: %w", filename, err)
		}
		checksum, compatibleChecksums := migrationChecksums(sql)
		var applied bool
		var storedChecksum string
		if err := Pool.QueryRow(context.Background(),
			`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE filename=$1),
			 COALESCE((SELECT checksum FROM schema_migrations WHERE filename=$1),'')`,
			filename).Scan(&applied, &storedChecksum); err != nil {
			return fmt.Errorf("检查迁移 %s 失败: %w", filename, err)
		}
		if applied {
			if storedChecksum == "" {
				_, _ = Pool.Exec(context.Background(), `UPDATE schema_migrations SET checksum=$2 WHERE filename=$1`, filename, checksum)
			} else if storedChecksum != checksum {
				compatible := false
				for _, legacy := range compatibleChecksums {
					compatible = compatible || storedChecksum == legacy
				}
				if !compatible {
					return fmt.Errorf("applied migration %s was modified", filename)
				}
				if _, err := Pool.Exec(context.Background(), `UPDATE schema_migrations SET checksum=$2 WHERE filename=$1`, filename, checksum); err != nil {
					return fmt.Errorf("normalize migration checksum %s: %w", filename, err)
				}
			}
			continue
		}

		tx, err := Pool.Begin(context.Background())
		if err != nil {
			return fmt.Errorf("创建迁移事务失败: %w", err)
		}
		if _, err = tx.Exec(context.Background(), string(sql)); err != nil {
			_ = tx.Rollback(context.Background())
			return fmt.Errorf("执行 %s 失败: %w", filename, err)
		}
		if _, err = tx.Exec(context.Background(),
			`INSERT INTO schema_migrations (filename, checksum) VALUES ($1,$2)`, filename, checksum); err != nil {
			_ = tx.Rollback(context.Background())
			return fmt.Errorf("记录迁移 %s 失败: %w", filename, err)
		}
		if err = tx.Commit(context.Background()); err != nil {
			return fmt.Errorf("提交迁移 %s 失败: %w", filename, err)
		}

		fmt.Printf("✅ 迁移完成: %s\n", filename)
	}

	return nil
}

// Close 关闭数据库连接
func Close() {
	if Pool != nil {
		Pool.Close()
	}
	if Redis != nil {
		_ = Redis.Close()
	}
}
