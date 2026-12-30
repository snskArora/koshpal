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
	ID          uuid.UUID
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
		if err := q.DropRedirect(ctx, db.DropRedirectParams{OwnerID: p.OwnerID, Name: p.Name}); err != nil {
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

// Kosh also finds koshes through former names of the owner and of the kosh. A kosh the viewer may not read is ErrNotFound.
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

// AllKoshes and KoshSummary are for site admins: they show that a kosh exists, not what is in it.
func (s *Store) AllKoshes(ctx context.Context) ([]KoshSummary, error) {
	rows, err := s.q.ListAllKoshes(ctx)
	out := make([]KoshSummary, len(rows))
	for i, r := range rows {
		out[i] = KoshSummary(r)
	}
	return out, err
}

func (s *Store) KoshSummary(ctx context.Context, id uuid.UUID) (KoshSummary, error) {
	r, err := s.q.GetKoshSummary(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return KoshSummary(r), err
}

// move changes the owner or name of a kosh and leaves a redirect behind.
func move(ctx context.Context, q *db.Queries, id, owner uuid.UUID, rename func(old string) string) (previous uuid.UUID, err error) {
	old, err := q.LockKosh(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return previous, ErrNotFound
	}
	if err != nil {
		return previous, err
	}
	if owner == uuid.Nil {
		owner = old.OwnerID
	}
	name := rename(old.Name)
	if err := q.MoveKosh(ctx, db.MoveKoshParams{ID: id, OwnerID: owner, Name: name}); err != nil {
		return previous, err
	}
	if err := q.AddRedirect(ctx, db.AddRedirectParams{OwnerID: old.OwnerID, Name: old.Name, KoshID: id}); err != nil {
		return previous, err
	}
	return old.OwnerID, q.DropRedirect(ctx, db.DropRedirectParams{OwnerID: owner, Name: name})
}

func (s *Store) RenameKosh(ctx context.Context, id uuid.UUID, name string) error {
	return koshError(s.inTx(ctx, func(q *db.Queries) error {
		_, err := move(ctx, q, id, uuid.Nil, func(string) string { return name })
		return err
	}))
}

type Transfer = db.ListTransfersToRow

func (s *Store) OfferTransfer(ctx context.Context, kosh, to uuid.UUID) error {
	return s.q.OfferTransfer(ctx, db.OfferTransferParams{KoshID: kosh, ToUser: to})
}

// PendingTransfer returns the recipient's name, or an empty string.
func (s *Store) PendingTransfer(ctx context.Context, kosh uuid.UUID) (string, error) {
	name, err := s.q.GetTransfer(ctx, kosh)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return name, err
}

func (s *Store) TransfersTo(ctx context.Context, user uuid.UUID) ([]Transfer, error) {
	return s.q.ListTransfersTo(ctx, user)
}

func (s *Store) CancelTransfer(ctx context.Context, kosh uuid.UUID) error {
	_, err := s.q.CancelTransfer(ctx, kosh)
	return err
}

func (s *Store) DeclineTransfer(ctx context.Context, kosh, user uuid.UUID) error {
	n, err := s.q.TakeTransfer(ctx, db.TakeTransferParams{KoshID: kosh, UserID: user})
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

// AcceptTransfer makes user the owner. The previous owner stays on as a writer.
func (s *Store) AcceptTransfer(ctx context.Context, kosh, user uuid.UUID) error {
	return koshError(s.inTx(ctx, func(q *db.Queries) error {
		n, err := q.TakeTransfer(ctx, db.TakeTransferParams{KoshID: kosh, UserID: user})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		previous, err := move(ctx, q, kosh, user, func(old string) string { return old })
		if err != nil {
			return err
		}
		if _, err := q.RemoveMember(ctx, db.RemoveMemberParams{KoshID: kosh, UserID: user}); err != nil {
			return err
		}
		return q.SetMember(ctx, db.SetMemberParams{KoshID: kosh, UserID: previous, Role: string(access.Writer)})
	}))
}
