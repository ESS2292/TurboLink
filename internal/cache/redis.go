package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"turbolink/internal/model"
)

type RedirectCache interface {
	Ping(context.Context) error
	GetOriginalURL(context.Context, string) (string, error)
	SetOriginalURL(context.Context, string, string, time.Duration) error
	MarkMiss(context.Context, string, time.Duration) error
	IsMarkedMiss(context.Context, string) (bool, error)
	ClearMiss(context.Context, string) error
	Close() error
}

type Redis struct {
	client *redis.Client
}

type PoolConfig struct {
	PoolSize     int
	MinIdleConns int
	PoolTimeout  time.Duration
}

func NewRedis(ctx context.Context, addr, password string, db int, cfg PoolConfig) (*Redis, error) {
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		ReadTimeout:  50 * time.Millisecond,
		WriteTimeout: 50 * time.Millisecond,
		PoolSize:     cfg.PoolSize,
		MinIdleConns: cfg.MinIdleConns,
		PoolTimeout:  cfg.PoolTimeout,
	})

	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}

	return &Redis{client: client}, nil
}

func (r *Redis) Ping(ctx context.Context) error {
	if err := r.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("%w: ping redis: %v", model.ErrInternal, err)
	}
	return nil
}

func (r *Redis) GetOriginalURL(ctx context.Context, shortCode string) (string, error) {
	value, err := r.client.Get(ctx, linkKey(shortCode)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", fmt.Errorf("%w: short code %q", model.ErrNotFound, shortCode)
		}
		return "", fmt.Errorf("%w: get redis link: %v", model.ErrInternal, err)
	}

	return value, nil
}

func (r *Redis) GetLinkID(ctx context.Context, shortCode string) (int64, error) {
	value, err := r.client.Get(ctx, linkIDKey(shortCode)).Int64()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return 0, fmt.Errorf("%w: short code %q", model.ErrNotFound, shortCode)
		}
		return 0, fmt.Errorf("%w: get redis link id: %v", model.ErrInternal, err)
	}
	return value, nil
}

func (r *Redis) SetOriginalURL(ctx context.Context, shortCode, originalURL string, ttl time.Duration) error {
	if err := r.client.Set(ctx, linkKey(shortCode), originalURL, ttl).Err(); err != nil {
		return fmt.Errorf("%w: set redis link: %v", model.ErrInternal, err)
	}
	return nil
}

func (r *Redis) SetLinkID(ctx context.Context, shortCode string, linkID int64, ttl time.Duration) error {
	if err := r.client.Set(ctx, linkIDKey(shortCode), linkID, ttl).Err(); err != nil {
		return fmt.Errorf("%w: set redis link id: %v", model.ErrInternal, err)
	}
	return nil
}

func (r *Redis) MarkMiss(ctx context.Context, shortCode string, ttl time.Duration) error {
	if err := r.client.Set(ctx, missKey(shortCode), "1", ttl).Err(); err != nil {
		return fmt.Errorf("%w: mark redis miss: %v", model.ErrInternal, err)
	}
	return nil
}

func (r *Redis) IsMarkedMiss(ctx context.Context, shortCode string) (bool, error) {
	value, err := r.client.Exists(ctx, missKey(shortCode)).Result()
	if err != nil {
		return false, fmt.Errorf("%w: check redis miss: %v", model.ErrInternal, err)
	}
	return value > 0, nil
}

func (r *Redis) ClearMiss(ctx context.Context, shortCode string) error {
	if err := r.client.Del(ctx, missKey(shortCode)).Err(); err != nil {
		return fmt.Errorf("%w: clear redis miss: %v", model.ErrInternal, err)
	}
	return nil
}

func (r *Redis) Close() error {
	return r.client.Close()
}

func (r *Redis) Client() *redis.Client {
	return r.client
}

func linkKey(shortCode string) string {
	return "link:" + shortCode
}

func linkIDKey(shortCode string) string {
	return "link_id:" + shortCode
}

func missKey(shortCode string) string {
	return "link_miss:" + shortCode
}
