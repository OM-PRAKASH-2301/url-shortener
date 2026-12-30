package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	counterKey   = "shortener:counter"
	codePrefix   = "shortener:url:"
	clicksPrefix = "shortener:clicks:"
)

type RedisStore struct {
	client *redis.Client
}

func NewRedisStore(addr string) (*RedisStore, error) {
	client := redis.NewClient(&redis.Options{Addr: addr})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)

	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("connect to redis at %s: %w", addr, err)
	}

	return &RedisStore{client: client}, nil
}

func (r *RedisStore) NextID() (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return r.client.Incr(ctx, counterKey).Result()
}

func (r *RedisStore) Resolve(code string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	longURL, err := r.client.Get(ctx, codePrefix+code).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}

	return longURL, nil
}
func (r *RedisStore) Save(code, longURL string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return r.client.Set(ctx, codePrefix+code, longURL, 0).Err()
}

func (r *RedisStore) Stats(code string) (Stats, error) {
	longURL, err := r.Resolve(code)
	if err != nil {
		return Stats{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	clicks, err := r.client.Get(ctx, clicksPrefix+code).Int64()
	if errors.Is(err, redis.Nil) {
		clicks = 0
	} else if err != nil {
		return Stats{}, err
	}

	return Stats{
		Code:    code,
		LongURL: longURL,
		Clicks:  clicks,
	}, nil
}

func (r *RedisStore) IncrementClicks(code string) error {
	if _, err := r.Resolve(code); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return r.client.Incr(ctx, clicksPrefix+code).Err()
}
