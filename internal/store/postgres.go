package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(dsn string) (*PostgresStore, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return &PostgresStore{pool: pool}, nil
}

func (p *PostgresStore) NextID() (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var id int64
	err := p.pool.QueryRow(ctx, "SELECT nextval('url_id_seq')").Scan(&id)
	return id, err
}

func (p *PostgresStore) Save(code, longURL string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, err := p.pool.Exec(ctx, "INSERT INTO urls (code, long_url) VALUES ($1, $2)", code, longURL)
	return err
}

func (p *PostgresStore) Resolve(code string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var longURL string
	err := p.pool.QueryRow(ctx, "SELECT long_url FROM urls WHERE code = $1", code).Scan(&longURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return longURL, nil
}

func (p *PostgresStore) IncrementClicks(code string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	tag, err := p.pool.Exec(ctx, "UPDATE urls SET clicks = clicks + 1 WHERE code = $1", code)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresStore) Stats(code string) (Stats, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var s Stats
	err := p.pool.QueryRow(ctx,
		"SELECT long_url, clicks, created_at FROM urls WHERE code = $1", code).Scan(&s.LongURL, &s.Clicks, &s.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Stats{}, ErrNotFound
	}
	if err != nil {
		return Stats{}, err
	}
	s.Code = code
	return s, nil
}

func (p *PostgresStore) AddClicks(deltas map[string]int64) error {
	if len(deltas) == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback(ctx) }()

	for code, delta := range deltas {
		if _, err := tx.Exec(ctx, "UPDATE urls SET clicks = clicks + $1 WHERE code = $2", delta, code); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}
