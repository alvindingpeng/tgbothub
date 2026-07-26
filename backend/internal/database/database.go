package database

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

var Pool *pgxpool.Pool
var Redis *redis.Client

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

	for _, file := range files {
		sql, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("读取 %s 失败: %w", filepath.Base(file), err)
		}

		_, err = Pool.Exec(context.Background(), string(sql))
		if err != nil {
			return fmt.Errorf("执行 %s 失败: %w", filepath.Base(file), err)
		}

		fmt.Printf("✅ 迁移完成: %s\n", filepath.Base(file))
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
