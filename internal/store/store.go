// Package store defines how links are saved. The Store interface lets the web
// layer be tested with an in-memory fake, while production uses PostgreSQL.
package store

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrNotFound means no link has that short code.
	ErrNotFound = errors.New("link not found")
	// ErrCodeTaken means a link with that short code already exists.
	ErrCodeTaken = errors.New("short code already exists")
)

// Link is one shortened URL.
type Link struct {
	Code      string
	URL       string
	Clicks    int64
	CreatedAt time.Time
}

// Store is the storage the web layer depends on.
type Store interface {
	// Create saves a new link; returns ErrCodeTaken if the code exists.
	Create(ctx context.Context, code, url string) error
	// Visit counts one click and returns the target URL; ErrNotFound if unknown.
	Visit(ctx context.Context, code string) (string, error)
	// Recent returns the newest links first.
	Recent(ctx context.Context, limit int) ([]Link, error)
	// Ping checks that the storage is reachable (used by /health).
	Ping(ctx context.Context) error
	// Close releases connections.
	Close()
}
