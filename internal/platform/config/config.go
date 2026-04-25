package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config 汇总服务启动和运行阶段需要读取的全部配置项。
type Config struct {
	HTTPAddr        string
	PostgresDSN     string
	RedisAddr       string
	RedisPassword   string
	RedisDB         int
	LogLevel        string
	RuleEngine      string
	AuthTokenTTL    time.Duration
	ShutdownTimeout time.Duration
}

// Load 从环境变量加载服务配置，并为本地开发提供默认值。
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:        envOrDefault("HTTP_ADDR", ":8080"),
		PostgresDSN:     envOrDefault("POSTGRES_DSN", "postgres://mahjong:mahjong@127.0.0.1:5432/mahjong?sslmode=disable"),
		RedisAddr:       envOrDefault("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:   envOrDefault("REDIS_PASSWORD", ""),
		LogLevel:        envOrDefault("LOG_LEVEL", "INFO"),
		RuleEngine:      normalizeRuleEngine(envOrDefault("RULE_ENGINE", "gbmj")),
		AuthTokenTTL:    durationOrDefault("AUTH_TOKEN_TTL", 24*time.Hour),
		ShutdownTimeout: durationOrDefault("SHUTDOWN_TIMEOUT", 10*time.Second),
	}
	if cfg.RuleEngine == "" {
		return Config{}, fmt.Errorf("parse RULE_ENGINE: unsupported value")
	}

	redisDB, err := intOrDefault("REDIS_DB", 0)
	if err != nil {
		return Config{}, fmt.Errorf("parse REDIS_DB: %w", err)
	}
	cfg.RedisDB = redisDB
	return cfg, nil
}

// envOrDefault 读取字符串环境变量，缺失时返回回退值。
func envOrDefault(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

// durationOrDefault 读取 time.Duration 格式配置，解析失败时回退到默认值。
func durationOrDefault(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return duration
}

// intOrDefault 读取整型环境变量，便于像 Redis DB 这类数字配置复用。
func intOrDefault(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	return strconv.Atoi(value)
}

// normalizeRuleEngine 对规则引擎环境变量做大小写归一和白名单校验。
func normalizeRuleEngine(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "gbmj":
		return "gbmj"
	case "mock":
		return "mock"
	default:
		return ""
	}
}
