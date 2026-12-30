package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/snskArora/koshpal/internal/store/db"
)

//go:embed migrations/*.sql
var migrations embed.FS

var ErrNotFound = errors.New("not found")

type Store struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

func Open(ctx context.Context, url string) (*Store, error) {
	if url == "" {
		return nil, errors.New("KOSHPAL_DATABASE_URL is not set")
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return &Store{pool: pool, q: db.New(pool)}, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

func (s *Store) Migrate(ctx context.Context) error {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	sqldb := stdlib.OpenDBFromPool(s.pool)
	defer sqldb.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqldb, sub)
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}

func (s *Store) UserByName(ctx context.Context, name string) (db.GetUserByNameRow, error) {
	u, err := s.q.GetUserByName(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *Store) EnsureUser(ctx context.Context, name string, siteAdmin bool) (db.GetUserByNameRow, error) {
	u, err := s.UserByName(ctx, name)
	if err == nil || !errors.Is(err, ErrNotFound) {
		return u, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return u, err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	id, err := q.CreateOwner(ctx, db.CreateOwnerParams{Kind: "user", Name: name})
	if err != nil {
		return u, err
	}
	if err := q.CreateUser(ctx, db.CreateUserParams{ID: id, SiteAdmin: siteAdmin}); err != nil {
		return u, err
	}
	if err := tx.Commit(ctx); err != nil {
		return u, err
	}
	return s.UserByName(ctx, name)
}
