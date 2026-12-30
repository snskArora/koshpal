package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/snskArora/koshpal/internal/access"
	"github.com/snskArora/koshpal/internal/store/db"
)

var (
	ErrKoshExists  = errors.New("a kosh with this name already exists")
	ErrKoshInvalid = errors.New("a name has 1 to 100 letters, digits, dots, dashes or underscores and does not end in .git; a description has at most 350 characters")
)

// Kosh is a kosh as one viewer sees it: Role is theirs, empty when they have none.
type Kosh struct {
	db.GetKoshRow
	Role access.Role
}

func (k Kosh) Can(p access.Permission) bool { return access.Can(k.Role, k.Private, p) }

type KoshSummary struct {
	OwnerName   string
	Name        string
	Description string
	Private     bool
}

type Member = db.ListMembersRow

// CreateKosh runs init for the new ID before committing, so a kosh never exists without its repository.
func (s *Store) CreateKosh(ctx context.Context, p db.CreateKoshParams, init func(id uuid.UUID) error) error {
	return koshError(s.inTx(ctx, func(q *db.Queries) error {
		id, err := q.CreateKosh(ctx, p)
		if err != nil {
			return err
		}
		return init(id)
	}))
}

func koshError(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "23505":
			return ErrKoshExists
		case "23514":
			return ErrKoshInvalid
		}
	}
	return err
}

// Kosh also finds koshes through an owner's former names. A kosh the viewer may not read is ErrNotFound.
func (s *Store) Kosh(ctx context.Context, owner, name string, viewer uuid.UUID) (Kosh, error) {
	row, err := s.q.GetKosh(ctx, db.GetKoshParams{Owner: owner, Name: name, Viewer: viewer})
	if errors.Is(err, pgx.ErrNoRows) {
		return Kosh{}, ErrNotFound
	}
	if err != nil {
		return Kosh{}, err
	}
	k := Kosh{GetKoshRow: row, Role: access.Role(row.Role)}
	if row.OwnerID == viewer {
		k.Role = access.Admin
	}
	if !k.Can(access.ContentRead) {
		return Kosh{}, ErrNotFound
	}
	return k, nil
}

func (s *Store) KoshesOfOwner(ctx context.Context, owner, viewer uuid.UUID) ([]KoshSummary, error) {
	rows, err := s.q.ListKoshesOfOwner(ctx, db.ListKoshesOfOwnerParams{OwnerID: owner, Viewer: viewer})
	out := make([]KoshSummary, len(rows))
	for i, r := range rows {
		out[i] = KoshSummary(r)
	}
	return out, err
}

func (s *Store) KoshesOfUser(ctx context.Context, user uuid.UUID) ([]KoshSummary, error) {
	rows, err := s.q.ListKoshesOfUser(ctx, user)
	out := make([]KoshSummary, len(rows))
	for i, r := range rows {
		out[i] = KoshSummary(r)
	}
	return out, err
}

func (s *Store) PublicKoshes(ctx context.Context) ([]KoshSummary, error) {
	rows, err := s.q.ListPublicKoshes(ctx)
	out := make([]KoshSummary, len(rows))
	for i, r := range rows {
		out[i] = KoshSummary(r)
	}
	return out, err
}

func (s *Store) UpdateKosh(ctx context.Context, id uuid.UUID, description string, private bool) error {
	return koshError(s.q.UpdateKosh(ctx, db.UpdateKoshParams{ID: id, Description: description, Private: private}))
}

func (s *Store) DeleteKosh(ctx context.Context, id uuid.UUID) error { return s.q.DeleteKosh(ctx, id) }

func (s *Store) Members(ctx context.Context, kosh uuid.UUID) ([]Member, error) {
	return s.q.ListMembers(ctx, kosh)
}

func (s *Store) SetMember(ctx context.Context, kosh, user uuid.UUID, role access.Role) error {
	return s.q.SetMember(ctx, db.SetMemberParams{KoshID: kosh, UserID: user, Role: string(role)})
}

func (s *Store) RemoveMember(ctx context.Context, kosh, user uuid.UUID) error {
	n, err := s.q.RemoveMember(ctx, db.RemoveMemberParams{KoshID: kosh, UserID: user})
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}
