package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"turbolink/internal/util"
)

type Config struct {
	AppPort                 string
	RedirectCacheEnabled    bool
	PostgresDSN             string
	PostgresMaxConns        int32
	PostgresMinConns        int32
	PostgresMaxConnLifetime time.Duration
	PostgresMaxConnIdleTime time.Duration
	RedisAddr               string
	RedisPassword           string
	RedisDB                 int
	RedisPoolSize           int
	RedisMinIdleConns       int
	RedisPoolTimeout        time.Duration
	CacheTTL                time.Duration
	RateLimitRPS            int
	RateLimitBurst          int
	BaseURL                 string
	ShutdownTimeout         time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		AppPort:              strings.TrimSpace(os.Getenv("APP_PORT")),
		RedirectCacheEnabled: getBoolEnv("REDIRECT_CACHE_ENABLED", true),
		PostgresDSN:          strings.TrimSpace(os.Getenv("POSTGRES_DSN")),
		RedisAddr:            strings.TrimSpace(os.Getenv("REDIS_ADDR")),
		RedisPassword:        os.Getenv("REDIS_PASSWORD"),
		BaseURL:              strings.TrimSpace(os.Getenv("BASE_URL")),
		ShutdownTimeout:      10 * time.Second,
	}

	var err error

	cfg.RedisDB, err = getIntEnv("REDIS_DB", 0)
	if err != nil {
		return Config{}, fmt.Errorf("parse REDIS_DB: %w", err)
	}
	postgresMaxConns, err := getIntEnv("POSTGRES_MAX_CONNS", 20)
	if err != nil {
		return Config{}, fmt.Errorf("parse POSTGRES_MAX_CONNS: %w", err)
	}
	cfg.PostgresMaxConns = int32(postgresMaxConns)

	postgresMinConns, err := getIntEnv("POSTGRES_MIN_CONNS", 2)
	if err != nil {
		return Config{}, fmt.Errorf("parse POSTGRES_MIN_CONNS: %w", err)
	}
	cfg.PostgresMinConns = int32(postgresMinConns)

	postgresMaxConnLifetimeSeconds, err := getIntEnv("POSTGRES_MAX_CONN_LIFETIME_SECONDS", 1800)
	if err != nil {
		return Config{}, fmt.Errorf("parse POSTGRES_MAX_CONN_LIFETIME_SECONDS: %w", err)
	}
	cfg.PostgresMaxConnLifetime = time.Duration(postgresMaxConnLifetimeSeconds) * time.Second

	postgresMaxConnIdleTimeSeconds, err := getIntEnv("POSTGRES_MAX_CONN_IDLE_TIME_SECONDS", 300)
	if err != nil {
		return Config{}, fmt.Errorf("parse POSTGRES_MAX_CONN_IDLE_TIME_SECONDS: %w", err)
	}
	cfg.PostgresMaxConnIdleTime = time.Duration(postgresMaxConnIdleTimeSeconds) * time.Second

	cacheTTLSeconds, err := getIntEnv("CACHE_TTL_SECONDS", 300)
	if err != nil {
		return Config{}, fmt.Errorf("parse CACHE_TTL_SECONDS: %w", err)
	}
	cfg.CacheTTL = time.Duration(cacheTTLSeconds) * time.Second

	cfg.RedisPoolSize, err = getIntEnv("REDIS_POOL_SIZE", 20)
	if err != nil {
		return Config{}, fmt.Errorf("parse REDIS_POOL_SIZE: %w", err)
	}

	cfg.RedisMinIdleConns, err = getIntEnv("REDIS_MIN_IDLE_CONNS", 2)
	if err != nil {
		return Config{}, fmt.Errorf("parse REDIS_MIN_IDLE_CONNS: %w", err)
	}

	redisPoolTimeoutMS, err := getIntEnv("REDIS_POOL_TIMEOUT_MS", 200)
	if err != nil {
		return Config{}, fmt.Errorf("parse REDIS_POOL_TIMEOUT_MS: %w", err)
	}
	cfg.RedisPoolTimeout = time.Duration(redisPoolTimeoutMS) * time.Millisecond

	cfg.RateLimitRPS, err = getIntEnv("RATE_LIMIT_RPS", 1000)
	if err != nil {
		return Config{}, fmt.Errorf("parse RATE_LIMIT_RPS: %w", err)
	}

	cfg.RateLimitBurst, err = getIntEnv("RATE_LIMIT_BURST", 2000)
	if err != nil {
		return Config{}, fmt.Errorf("parse RATE_LIMIT_BURST: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func getIntEnv(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, err
	}

	return parsed, nil
}

func getBoolEnv(key string, fallback bool) bool {
	value := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if value == "" {
		return fallback
	}
	switch value {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func (c *Config) Validate() error {
	if c.AppPort == "" {
		return fmt.Errorf("APP_PORT is required")
	}
	if _, err := strconv.Atoi(c.AppPort); err != nil {
		return fmt.Errorf("APP_PORT must be numeric: %w", err)
	}
	if c.PostgresDSN == "" {
		return fmt.Errorf("POSTGRES_DSN is required")
	}
	if c.RedisAddr == "" {
		return fmt.Errorf("REDIS_ADDR is required")
	}
	if c.BaseURL == "" {
		return fmt.Errorf("BASE_URL is required")
	}
	normalizedBaseURL, err := util.NormalizeURL(c.BaseURL)
	if err != nil {
		return fmt.Errorf("BASE_URL is invalid: %w", err)
	}
	c.BaseURL = strings.TrimRight(normalizedBaseURL, "/")
	if c.RedisDB < 0 {
		return fmt.Errorf("REDIS_DB must be >= 0")
	}
	if c.PostgresMaxConns <= 0 {
		return fmt.Errorf("POSTGRES_MAX_CONNS must be > 0")
	}
	if c.PostgresMinConns < 0 {
		return fmt.Errorf("POSTGRES_MIN_CONNS must be >= 0")
	}
	if c.PostgresMinConns > c.PostgresMaxConns {
		return fmt.Errorf("POSTGRES_MIN_CONNS must be <= POSTGRES_MAX_CONNS")
	}
	if c.PostgresMaxConnLifetime <= 0 {
		return fmt.Errorf("POSTGRES_MAX_CONN_LIFETIME_SECONDS must be > 0")
	}
	if c.PostgresMaxConnIdleTime <= 0 {
		return fmt.Errorf("POSTGRES_MAX_CONN_IDLE_TIME_SECONDS must be > 0")
	}
	if c.RedisPoolSize <= 0 {
		return fmt.Errorf("REDIS_POOL_SIZE must be > 0")
	}
	if c.RedisMinIdleConns < 0 {
		return fmt.Errorf("REDIS_MIN_IDLE_CONNS must be >= 0")
	}
	if c.RedisPoolTimeout <= 0 {
		return fmt.Errorf("REDIS_POOL_TIMEOUT_MS must be > 0")
	}
	if c.CacheTTL <= 0 {
		return fmt.Errorf("CACHE_TTL_SECONDS must be > 0")
	}
	if c.RateLimitRPS <= 0 {
		return fmt.Errorf("RATE_LIMIT_RPS must be > 0")
	}
	if c.RateLimitBurst <= 0 {
		return fmt.Errorf("RATE_LIMIT_BURST must be > 0")
	}

	return nil
}

func (c Config) HTTPAddr() string {
	return ":" + c.AppPort
}

func NewLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
}
