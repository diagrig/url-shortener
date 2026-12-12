package store

import (
	"context"
	"errors"
	"os"
	"testing"
)

// These tests need a real PostgreSQL. They run in CI (DATABASE_URL is set by the
// workflow's postgres service) and are skipped on your laptop if it is not set.
func newTestPostgres(t *testing.T) *Postgres {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	p, err := NewPostgres(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.pool.Exec(ctx, "TRUNCATE links"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func TestPostgresCreateVisitRecent(t *testing.T) {
	ctx := context.Background()
	p := newTestPostgres(t)

	if err := p.Create(ctx, "abc1234", "https://example.com/x"); err != nil {
		t.Fatal(err)
	}
	if err := p.Create(ctx, "abc1234", "https://other.example"); !errors.Is(err, ErrCodeTaken) {
		t.Fatalf("duplicate code: got %v, want ErrCodeTaken", err)
	}

	target, err := p.Visit(ctx, "abc1234")
	if err != nil || target != "https://example.com/x" {
		t.Fatalf("Visit = %q, %v", target, err)
	}
	if _, err := p.Visit(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown code: got %v, want ErrNotFound", err)
	}

	links, err := p.Recent(ctx, 10)
	if err != nil || len(links) != 1 || links[0].Clicks != 1 {
		t.Fatalf("Recent = %+v, %v", links, err)
	}
}

// Persistence: a brand-new connection pool (a "restart") still sees old data.
func TestPostgresDataSurvivesReconnect(t *testing.T) {
	ctx := context.Background()
	first := newTestPostgres(t)
	if err := first.Create(ctx, "keep123", "https://example.com/keep"); err != nil {
		t.Fatal(err)
	}

	second, err := NewPostgres(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	target, err := second.Visit(ctx, "keep123")
	if err != nil || target != "https://example.com/keep" {
		t.Fatalf("after reconnect: %q, %v", target, err)
	}
}
