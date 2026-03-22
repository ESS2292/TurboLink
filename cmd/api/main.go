package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"turbolink/internal/analytics"
	"turbolink/internal/cache"
	"turbolink/internal/config"
	httptransport "turbolink/internal/http"
	appmiddleware "turbolink/internal/middleware"
	"turbolink/internal/observability"
	"turbolink/internal/ratelimit"
	"turbolink/internal/repository"
	"turbolink/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}

	logger := config.NewLogger()
	slog.SetDefault(logger)

	ctx := context.Background()

	if err := repository.RunMigrations(ctx, cfg.PostgresDSN, "./migrations"); err != nil {
		logger.Error("run migrations", "error", err)
		os.Exit(1)
	}

	pgRepo, err := repository.NewPostgresRepository(ctx, cfg.PostgresDSN, repository.PoolConfig{
		MaxConns:        cfg.PostgresMaxConns,
		MinConns:        cfg.PostgresMinConns,
		MaxConnLifetime: cfg.PostgresMaxConnLifetime,
		MaxConnIdleTime: cfg.PostgresMaxConnIdleTime,
	})
	if err != nil {
		logger.Error("connect postgres", "error", err)
		os.Exit(1)
	}
	defer pgRepo.Close()

	redisCache, err := cache.NewRedis(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB, cache.PoolConfig{
		PoolSize:     cfg.RedisPoolSize,
		MinIdleConns: cfg.RedisMinIdleConns,
		PoolTimeout:  cfg.RedisPoolTimeout,
	})
	if err != nil {
		logger.Error("connect redis", "error", err)
		os.Exit(1)
	}
	defer func() {
		if closeErr := redisCache.Close(); closeErr != nil {
			logger.Error("close redis", "error", closeErr)
		}
	}()

	metrics := observability.NewMetrics()
	analyticsWorker := analytics.NewWorker(logger, pgRepo, analytics.DefaultBufferSize)
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if closeErr := analyticsWorker.Close(closeCtx); closeErr != nil {
			logger.Warn("close analytics worker", "error", closeErr)
		}
	}()

	shortenerService := service.NewShortenerService(
		logger,
		pgRepo,
		analyticsWorker,
		redisCache,
		metrics,
		cfg.BaseURL,
		cfg.CacheTTL,
		cfg.RedirectCacheEnabled,
	)
	createLinkLimiter := ratelimit.NewRedisLimiter(redisCache.Client(), cfg.RateLimitRPS, cfg.RateLimitBurst)
	handler := httptransport.NewHandler(
		logger,
		shortenerService,
		metrics,
		metrics.Handler(),
		appmiddleware.RateLimit(logger, createLinkLimiter, metrics),
	)

	server := &http.Server{
		Addr:              cfg.HTTPAddr(),
		Handler:           handler.Router(),
		ReadHeaderTimeout: 2 * time.Second,
	}

	go func() {
		logger.Info("http server starting", "addr", cfg.HTTPAddr(), "base_url", cfg.BaseURL)
		if serveErr := server.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			logger.Error("http server failed", "error", serveErr)
			os.Exit(1)
		}
	}()

	waitForShutdown(logger, server, cfg.ShutdownTimeout)
}

func waitForShutdown(logger *slog.Logger, server *http.Server, timeout time.Duration) {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	sig := <-stop
	logger.Info("shutdown signal received", "signal", sig.String())

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		if closeErr := server.Close(); closeErr != nil {
			logger.Error("force close failed", "error", closeErr)
		}
		return
	}

	logger.Info("server stopped")
}
