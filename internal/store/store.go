package store

import (
	"errors"
	"sync"
)

// ErrNotFound is returned when a short code has no matching URL.
var ErrNotFound = errors.New("short code not found")

type Store interface {
	NextID() (int64, error)
	Save(code, longURL string) error
	Resolve(code string) (string, error)
}
type MemoryStore struct {
	mu      sync.RWMutex
	urls    map[string]string
	counter int64
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{urls: make(map[string]string)}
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
