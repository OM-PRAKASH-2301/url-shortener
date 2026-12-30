package store

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	pendingKey  = "clicks:pending"
	flushingKey = "clicks:flushing"
)

type ClickFlusher interface {
	AddClicks(deltas map[string]int64) error
}
type BufferedClickStore struct {
	Store
	flusher ClickFlusher
	rdb     *redis.Client
	every   time.Duration
	stop    chan struct{}
	done    chan struct{}
}

func NewBufferedClickStore(truth Store, addr string, every time.Duration) (*BufferedClickStore, error) {
	f, ok := truth.(ClickFlusher)
	if !ok {
		return nil, errors.New("truth store does not implement ClickFlusher")
	}

	rdb := redis.NewClient(&redis.Options{Addr: addr})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("click buffer: connect redis at %s: %w", addr, err)
	}

	b := &BufferedClickStore{
		Store:   truth,
		flusher: f,
		rdb:     rdb,
		every:   every,
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	if err := b.drainFlushing(context.Background()); err != nil {
		log.Printf("click buffer: recover: %v", err)
	}
	go b.loop()
	return b, nil
}

func (b *BufferedClickStore) IncrementClicks(code string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return b.rdb.HIncrBy(ctx, pendingKey, code, 1).Err()
}

func (b *BufferedClickStore) Stats(code string) (Stats, error) {
	s, err := b.Store.Stats(code)
	if err != nil {
		return Stats{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	pending, err := b.rdb.HGet(ctx, pendingKey, code).Int64()
	if err != nil && !errors.Is(err, redis.Nil) {
		return Stats{}, err
	}
	s.Clicks += pending
	return s, nil
}

func (b *BufferedClickStore) Close() {
	close(b.stop)
	<-b.done
}

func (b *BufferedClickStore) loop() {
	defer close(b.done)
	t := time.NewTicker(b.every)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			if err := b.flush(); err != nil {
				log.Printf("click buffer: flush: %v", err)
			}
		case <-b.stop:
			if err := b.flush(); err != nil {
				log.Printf("click buffer: final flush: %v", err)
			}
			return
		}
	}
}

func (b *BufferedClickStore) flush() error {
	ctx := context.Background()

	if err := b.drainFlushing(ctx); err != nil {
		return err
	}

	if err := b.rdb.Rename(ctx, pendingKey, flushingKey).Err(); err != nil {
		if strings.Contains(err.Error(), "no such key") {
			return nil
		}
		return err
	}
	return b.drainFlushing(ctx)
}

func (b *BufferedClickStore) drainFlushing(ctx context.Context) error {
	raw, err := b.rdb.HGetAll(ctx, flushingKey).Result()
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	deltas := make(map[string]int64, len(raw))
	for code, v := range raw {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return err
		}
		deltas[code] = n
	}

	if err := b.flusher.AddClicks(deltas); err != nil {
		return err
	}

	return b.rdb.Del(ctx, flushingKey).Err()
}
