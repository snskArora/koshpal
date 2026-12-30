package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/snskArora/koshpal/internal/store/db"
)

var ErrKeyInUse = errors.New("this key is already in use")

type (
	SSHKey = db.ListSSHKeysRow
	Token  = db.ListTokensRow
)

func (s *Store) AddSSHKey(ctx context.Context, p db.AddSSHKeyParams) error {
	err := s.q.AddSSHKey(ctx, p)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return ErrKeyInUse
	}
	return err
}

func (s *Store) SSHKeys(ctx context.Context, user uuid.UUID) ([]SSHKey, error) {
	return s.q.ListSSHKeys(ctx, user)
}

// RemoveSSHKey returns the title of the removed key.
func (s *Store) RemoveSSHKey(ctx context.Context, id, user uuid.UUID) (string, error) {
	title, err := s.q.RemoveSSHKey(ctx, db.RemoveSSHKeyParams{ID: id, UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return title, err
}

type NewToken struct {
	UserID   uuid.UUID
	Title    string
	Hash     []byte
	ReadOnly bool
	Expires  time.Time
	Koshes   []uuid.UUID
}

func (s *Store) AddToken(ctx context.Context, t NewToken) error {
	return s.inTx(ctx, func(q *db.Queries) error {
		id, err := q.AddToken(ctx, db.AddTokenParams{UserID: t.UserID, Title: t.Title, Hash: t.Hash, ReadOnly: t.ReadOnly, ExpiresAt: t.Expires})
		if err != nil {
			return err
		}
		for _, k := range t.Koshes {
			if err := q.AddTokenKosh(ctx, db.AddTokenKoshParams{TokenID: id, KoshID: k}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) Tokens(ctx context.Context, user uuid.UUID) ([]Token, error) {
	return s.q.ListTokens(ctx, user)
}

// RemoveToken returns the title of the removed token.
func (s *Store) RemoveToken(ctx context.Context, id, user uuid.UUID) (string, error) {
	title, err := s.q.RemoveToken(ctx, db.RemoveTokenParams{ID: id, UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return title, err
}
