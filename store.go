package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	codeLength      = 7
	codeAlphabet    = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	maxAttempts     = 3
	uniqueViolation = "23505"
)

const schema = `CREATE TABLE IF NOT EXISTS links (
    code text PRIMARY KEY,
    url text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
)`

var ErrNotFound = errors.New("link not found")

type Store interface {
	Create(ctx context.Context, target string) (string, error)
	Get(ctx context.Context, code string) (string, error)
}

type PostgresStore struct {
	pool *pgxpool.Pool
}

var _ Store = (*PostgresStore)(nil)

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) EnsureSchema(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, schema); err != nil {
		return fmt.Errorf("create table: %w", err)
	}
	return nil
}

func (s *PostgresStore) Create(ctx context.Context, target string) (string, error) {
	for range maxAttempts {
		code, err := newCode()
		if err != nil {
			return "", err
		}

		_, err = s.pool.Exec(ctx, "INSERT INTO links (code, url) VALUES ($1, $2)", code, target)
		if err == nil {
			return code, nil
		}

		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			continue
		}
		return "", fmt.Errorf("insert link: %w", err)
	}
	return "", fmt.Errorf("insert link: no free code after %d attempts", maxAttempts)
}

func (s *PostgresStore) Get(ctx context.Context, code string) (string, error) {
	var target string
	err := s.pool.QueryRow(ctx, "SELECT url FROM links WHERE code = $1", code).Scan(&target)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("select link: %w", err)
	}
	return target, nil
}

func newCode() (string, error) {
	alphabetSize := big.NewInt(int64(len(codeAlphabet)))
	code := make([]byte, codeLength)
	for i := range code {
		n, err := rand.Int(rand.Reader, alphabetSize)
		if err != nil {
			return "", fmt.Errorf("random code: %w", err)
		}
		code[i] = codeAlphabet[n.Int64()]
	}
	return string(code), nil
}
