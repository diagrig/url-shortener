package store

import (
	"context"
	"sort"
	"sync"
	"time"
)

// Memory is an in-memory Store used by tests (no database needed).
type Memory struct {
	mu    sync.Mutex
	links map[string]*Link
}

// NewMemory returns an empty in-memory store.
func NewMemory() *Memory {
	return &Memory{links: map[string]*Link{}}
}

func (m *Memory) Create(_ context.Context, code, url string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.links[code]; exists {
		return ErrCodeTaken
	}
	m.links[code] = &Link{Code: code, URL: url, CreatedAt: time.Now()}
	return nil
}

func (m *Memory) Visit(_ context.Context, code string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.links[code]
	if !ok {
		return "", ErrNotFound
	}
	l.Clicks++
	return l.URL, nil
}

func (m *Memory) Recent(_ context.Context, limit int) ([]Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Link, 0, len(m.links))
	for _, l := range m.links {
		out = append(out, *l)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].Code < out[j].Code
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *Memory) Ping(context.Context) error { return nil }

func (m *Memory) Close() {}
