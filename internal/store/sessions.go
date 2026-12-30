package store

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/snskArora/koshpal/internal/store/db"
)

const auditMonths = 3

func (s *Store) CreateSession(ctx context.Context, p db.CreateSessionParams) error {
	return s.q.CreateSession(ctx, p)
}

func (s *Store) Session(ctx context.Context, idHash []byte) (db.GetSessionRow, error) {
	row, err := s.q.GetSession(ctx, idHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNotFound
	}
	return row, err
}

func (s *Store) RefreshSession(ctx context.Context, p db.RefreshSessionParams) error {
	return s.q.RefreshSession(ctx, p)
}

func (s *Store) DeleteSession(ctx context.Context, idHash []byte) error {
	return s.q.DeleteSession(ctx, idHash)
}

type Event struct {
	ActorID   uuid.UUID
	ActorName string
	Action    string
	Target    string
	Detail    string
}

func (s *Store) Audit(ctx context.Context, e Event) error {
	return s.q.AddAuditEvent(ctx, db.AddAuditEventParams{
		ActorID:   pgtype.UUID{Bytes: e.ActorID, Valid: e.ActorID != uuid.Nil},
		ActorName: e.ActorName, Action: e.Action, Target: e.Target, Detail: e.Detail,
	})
}

func (s *Store) Cleanup(ctx context.Context) error {
	sessions, err := s.q.DeleteExpiredSessions(ctx)
	if err != nil {
		return err
	}
	tokens, err := s.q.DeleteExpiredTokens(ctx)
	if err != nil {
		return err
	}
	events, err := s.q.DeleteAuditEventsBefore(ctx, time.Now().AddDate(0, -auditMonths, 0))
	if err != nil {
		return err
	}
	slog.Info("cleanup", "sessions", sessions, "tokens", tokens, "audit_events", events)
	return nil
}

func (s *Store) CleanupDaily(ctx context.Context) {
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		if err := s.Cleanup(ctx); err != nil && ctx.Err() == nil {
			slog.Error("cleanup", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
