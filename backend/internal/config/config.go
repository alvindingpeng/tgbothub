package config

import (
	"fmt"
	"os"
)

type Config struct {
	Port           string
	DBHost         string
	DBPort         string
	DBUser         string
	DBPassword     string
	DBName         string
	RedisHost      string
	RedisPort      string
	JWTSecret      string
	EncryptionKey  string
	WebhookDomain  string
	WebhookPort    string
}

func Load() *Config {
	return &Config{
		Port:          getEnv("PORT", "8080"),
		DBHost:        getEnv("DB_HOST", "localhost"),
		DBPort:        getEnv("DB_PORT", "5432"),
		DBUser:        getEnv("DB_USER", "tbh"),
		DBPassword:    getEnv("DB_PASSWORD", "tbh_secret_2024"),
		DBName:        getEnv("DB_NAME", "telegrambothub"),
		RedisHost:     getEnv("REDIS_HOST", "localhost"),
		RedisPort:     getEnv("REDIS_PORT", "6379"),
		JWTSecret:     requireEnv("JWT_SECRET"),
		EncryptionKey: requireEnv("ENCRYPTION_KEY"),
		WebhookDomain: getEnv("BOT_WEBHOOK_DOMAIN", ""),
		WebhookPort:   getEnv("BOT_WEBHOOK_PORT", "8443"),
	}
}

func (c *Config) DatabaseURL() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		c.DBUser, c.DBPassword, c.DBHost, c.DBPort, c.DBName)
}

func (c *Config) RedisAddr() string {
	return fmt.Sprintf("%s:%s", c.RedisHost, c.RedisPort)
}

func requireEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		// log.Fatal is not available here, use fmt + os.Exit
		fmt.Fprintf(os.Stderr, "FATAL: Required environment variable %s is not set\n", key)
		os.Exit(1)
	}
	return v
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
