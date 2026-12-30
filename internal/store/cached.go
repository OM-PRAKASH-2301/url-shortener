package store

import "errors"

type CachedStore struct {
	truth Store
	cache Store
}

func NewCachedStore(truth, cache Store) *CachedStore {
	return &CachedStore{truth: truth, cache: cache}
}

func (c *CachedStore) NextID() (int64, error) {
	return c.truth.NextID()
}

func (c *CachedStore) Save(code, longURL string) error {
	if err := c.truth.Save(code, longURL); err != nil {
		return err
	}
	_ = c.cache.Save(code, longURL)
	return nil
}

func (c *CachedStore) Resolve(code string) (string, error) {
	if longURL, err := c.cache.Resolve(code); err == nil {
		return longURL, nil
	}

	longURL, err := c.truth.Resolve(code)
	if err != nil {
		return "", err
	}
	_ = c.cache.Save(code, longURL)
	return longURL, nil
}

func (c *CachedStore) IncrementClicks(code string) error {
	return c.truth.IncrementClicks(code)
}

func (c *CachedStore) Stats(code string) (Stats, error) {
	return c.truth.Stats(code)
}

func (c *CachedStore) AddClicks(deltas map[string]int64) error {
	f, ok := c.truth.(ClickFlusher)
	if !ok {
		return errors.New("truth store does not implement ClickFlusher")
	}
	return f.AddClicks(deltas)
}
