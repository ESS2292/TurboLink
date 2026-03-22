package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

var tokenBucketScript = redis.NewScript(`
local key = KEYS[1]
local now_ms = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])
local burst = tonumber(ARGV[3])
local ttl_ms = tonumber(ARGV[4])

local data = redis.call("HMGET", key, "tokens", "updated_at")
local tokens = tonumber(data[1])
local updated_at = tonumber(data[2])

if tokens == nil then
	tokens = burst
	updated_at = now_ms
end

if now_ms > updated_at then
	local elapsed_ms = now_ms - updated_at
	local refill = math.floor((elapsed_ms * rate) / 1000)
	if refill > 0 then
		tokens = math.min(burst, tokens + refill)
		updated_at = now_ms
	end
end

local allowed = 0
if tokens >= 1 then
	tokens = tokens - 1
	allowed = 1
end

redis.call("HMSET", key, "tokens", tokens, "updated_at", updated_at)
redis.call("PEXPIRE", key, ttl_ms)

return {allowed, tokens}
`)

type Limiter struct {
	client *redis.Client
	rate   int
	burst  int
	ttl    time.Duration
}

func NewRedisLimiter(client *redis.Client, rate, burst int) *Limiter {
	ttlSeconds := ((burst / rate) + 2)
	if ttlSeconds < 2 {
		ttlSeconds = 2
	}

	return &Limiter{
		client: client,
		rate:   rate,
		burst:  burst,
		ttl:    time.Duration(ttlSeconds) * time.Second,
	}
}

func (l *Limiter) Allow(ctx context.Context, key string) (bool, error) {
	now := time.Now().UnixMilli()

	result, err := tokenBucketScript.Run(
		ctx,
		l.client,
		[]string{key},
		now,
		l.rate,
		l.burst,
		l.ttl.Milliseconds(),
	).Result()
	if err != nil {
		return true, fmt.Errorf("redis rate limit: %w", err)
	}

	values, ok := result.([]any)
	if !ok || len(values) != 2 {
		return true, fmt.Errorf("redis rate limit: unexpected response")
	}

	allowed, ok := values[0].(int64)
	if !ok {
		return true, fmt.Errorf("redis rate limit: invalid allowed value")
	}

	return allowed == 1, nil
}
