package config

import "testing"

func TestLoadSuccess(t *testing.T) {
	t.Setenv("APP_PORT", "8080")
	t.Setenv("REDIRECT_CACHE_ENABLED", "false")
	t.Setenv("POSTGRES_DSN", "postgres://turbolink:turbolink@localhost:5432/turbolink?sslmode=disable")
	t.Setenv("REDIS_ADDR", "localhost:6379")
	t.Setenv("REDIS_PASSWORD", "")
	t.Setenv("REDIS_DB", "1")
	t.Setenv("POSTGRES_MAX_CONNS", "24")
	t.Setenv("POSTGRES_MIN_CONNS", "4")
	t.Setenv("POSTGRES_MAX_CONN_LIFETIME_SECONDS", "1200")
	t.Setenv("POSTGRES_MAX_CONN_IDLE_TIME_SECONDS", "120")
	t.Setenv("REDIS_POOL_SIZE", "32")
	t.Setenv("REDIS_MIN_IDLE_CONNS", "4")
	t.Setenv("REDIS_POOL_TIMEOUT_MS", "250")
	t.Setenv("CACHE_TTL_SECONDS", "60")
	t.Setenv("RATE_LIMIT_RPS", "500")
	t.Setenv("RATE_LIMIT_BURST", "750")
	t.Setenv("BASE_URL", "http://localhost:8080")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.HTTPAddr() != ":8080" {
		t.Fatalf("HTTPAddr() = %q", cfg.HTTPAddr())
	}
	if cfg.RedirectCacheEnabled {
		t.Fatal("RedirectCacheEnabled = true, want false")
	}
	if cfg.RedisDB != 1 {
		t.Fatalf("RedisDB = %d", cfg.RedisDB)
	}
	if cfg.RateLimitRPS != 500 {
		t.Fatalf("RateLimitRPS = %d", cfg.RateLimitRPS)
	}
	if cfg.PostgresMaxConns != 24 {
		t.Fatalf("PostgresMaxConns = %d", cfg.PostgresMaxConns)
	}
	if cfg.RedisPoolSize != 32 {
		t.Fatalf("RedisPoolSize = %d", cfg.RedisPoolSize)
	}
	if cfg.BaseURL != "http://localhost:8080" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
}

func TestLoadMissingRequired(t *testing.T) {
	t.Setenv("APP_PORT", "")
	t.Setenv("POSTGRES_DSN", "")
	t.Setenv("REDIS_ADDR", "")
	t.Setenv("BASE_URL", "")

	if _, err := Load(); err == nil {
		t.Fatal("Load() expected error for missing required config")
	}
}

func TestLoadInvalidNumeric(t *testing.T) {
	t.Setenv("APP_PORT", "abc")
	t.Setenv("POSTGRES_DSN", "postgres://example")
	t.Setenv("REDIS_ADDR", "localhost:6379")
	t.Setenv("BASE_URL", "http://localhost:8080")

	if _, err := Load(); err == nil {
		t.Fatal("Load() expected error for invalid APP_PORT")
	}
}
