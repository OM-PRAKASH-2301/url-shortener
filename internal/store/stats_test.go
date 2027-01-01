package store

import (
	"errors"
	"testing"
)

func TestMemoryStore_UnknownCode(t *testing.T) {
	m := NewMemoryStore()
	if _, err := m.Stats("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Stats(unknown) err = %v, want ErrNotFound", err)
	}
	if err := m.IncrementClicks("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("IncrementClicks(unknown) err = %v, want ErrNotFound", err)
	}
}

func TestMemoryStore_StatsAfterSave(t *testing.T) {
	m := NewMemoryStore()
	const code, longURL = "abc", "https://example.com"

	if err := m.Save(code, longURL); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := m.Stats(code)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if got.Code != code {
		t.Errorf("Code = %q, want %q", got.Code, code)
	}
	if got.LongURL != longURL {
		t.Errorf("LongURL = %q, want %q", got.LongURL, longURL)
	}
	if got.Clicks != 0 {
		t.Errorf("Clicks = %d, want 0", got.Clicks)
	}
}

func TestMemoryStore_IncrementClicks(t *testing.T) {
	cases := []struct {
		name string
		n    int64
	}{
		{"zero", 0},
		{"once", 1},
		{"many", 5},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := NewMemoryStore()
			const code, longURL = "x", "https://x.dev"

			if err := m.Save(code, longURL); err != nil {
				t.Fatalf("Save: %v", err)
			}
			for i := int64(0); i < tc.n; i++ {
				if err := m.IncrementClicks(code); err != nil {
					t.Fatalf("IncrementClicks #%d: %v", i+1, err)
				}
			}
			got, err := m.Stats(code)
			if err != nil {
				t.Fatalf("Stats: %v", err)
			}
			if got.Clicks != tc.n {
				t.Errorf("Clicks = %d, want %d", got.Clicks, tc.n)
			}
		})
	}
}
