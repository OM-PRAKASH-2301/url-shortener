package middleware

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

var tokenBucketScript = redis.NewScript(`
local rate = tonumber(ARGV[1])
local capacity = tonumber(ARGV[2])
local now = tonumber(ARGV[3])

local data = redis.call("HMGET", KEYS[1], "tokens", "last")
local tokens = tonumber(data[1])
local last = tonumber(data[2])

if tokens == nil then
	tokens = capacity
	last = now	
end

local elapsed = math.max(0, now - last)
tokens = math.min(capacity, tokens + elapsed * rate)

local allowed = 0
if tokens >= 1 then
	tokens = tokens - 1
	allowed = 1
end

redis.call("HSET", KEYS[1], "tokens", tokens, "last", now)
redis.call("EXPIRE", KEYS[1], math.ceil(capacity / rate) + 1)

return allowed
`)

type RedisLimiter struct {
	client   *redis.Client
	rate     float64
	capacity float64
}

func NewRedisLimiter(addr string, rate, capacity float64) (*RedisLimiter, error) {
	client := redis.NewClient(&redis.Options{Addr: addr})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis limiter: ping %s: %w", addr, err)
	}

	return &RedisLimiter{client: client, rate: rate, capacity: capacity}, nil
}

func (l *RedisLimiter) Allow(key string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	now := float64(time.Now().UnixNano()) / 1e9
	res, err := tokenBucketScript.Run(
		ctx, l.client, []string{"ratelimit:" + key},
		l.rate, l.capacity, now,
	).Int()
	if err != nil {
		return true
	}
	return res == 1
}
