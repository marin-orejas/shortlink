package main

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func newTestStore(t *testing.T) *PostgresStore {
	t.Helper()

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is empty")
	}

	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)

	store := NewPostgresStore(pool)
	if err := store.EnsureSchema(t.Context()); err != nil {
		t.Fatalf("ensure schema: %v", err)
	}
	return store
}

func TestNewCode(t *testing.T) {
	for range 1000 {
		code, err := newCode()
		if err != nil {
			t.Fatalf("newCode: %v", err)
		}
		if len(code) != codeLength {
			t.Fatalf("code %q has %d characters, want %d", code, len(code), codeLength)
		}
		for _, c := range code {
			if !strings.ContainsRune(codeAlphabet, c) {
				t.Fatalf("code %q has %q, which is not base62", code, c)
			}
		}
	}
}

func TestStoreCreateAndGet(t *testing.T) {
	store := newTestStore(t)
	const target = "https://example.com/a"

	code, err := store.Create(t.Context(), target)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := store.Get(t.Context(), code)
	if err != nil {
		t.Fatalf("Get(%q): %v", code, err)
	}
	if got != target {
		t.Errorf("Get(%q) = %q, want %q", code, got, target)
	}
}

func TestStoreGetUnknownCode(t *testing.T) {
	store := newTestStore(t)

	_, err := store.Get(t.Context(), "unknown-code")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Get error = %v, want ErrNotFound", err)
	}
}

func TestStoreEnsureSchemaTwice(t *testing.T) {
	store := newTestStore(t)

	if err := store.EnsureSchema(t.Context()); err != nil {
		t.Errorf("second EnsureSchema: %v", err)
	}
}
