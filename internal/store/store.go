package store

import (
	"errors"
	"sync"
	"time"
)

// ErrNotFound is returned when a short code has no matching URL.
var ErrNotFound = errors.New("short code not found")

type Store interface {
	NextID() (int64, error)
	Save(code, longURL string) error
	Resolve(code string) (string, error)
	IncrementClicks(code string) error
	Stats(code string) (Stats, error)
}

type Stats struct {
	Code      string    `json:"code"`
	LongURL   string    `json:"long_url"`
	Clicks    int64     `json:"clicks"`
	CreatedAt time.Time `json:"created_at,omitzero"`
}
type MemoryStore struct {
	mu      sync.RWMutex
	urls    map[string]string
	clicks  map[string]int64
	counter int64
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		urls:   make(map[string]string),
		clicks: make(map[string]int64),
	}
}

func (m *MemoryStore) NextID() (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counter++
	return m.counter, nil
}

func (m *MemoryStore) Save(code, longURL string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.urls[code] = longURL
	return nil
}

func (m *MemoryStore) Resolve(code string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	longURL, ok := m.urls[code]
	if !ok {
		return "", ErrNotFound
	}
	return longURL, nil
}

func (m *MemoryStore) IncrementClicks(code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.urls[code]; !ok {
		return ErrNotFound
	}
	m.clicks[code]++
	return nil
}

func (m *MemoryStore) Stats(code string) (Stats, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	longURL, ok := m.urls[code]
	if !ok {
		return Stats{}, ErrNotFound
	}

	return Stats{
		Code:    code,
		LongURL: longURL,
		Clicks:  m.clicks[code],
	}, nil
}
