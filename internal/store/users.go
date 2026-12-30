package store

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/snskArora/koshpal/internal/store/db"
)

var (
	ErrNameReserved = errors.New("this username is reserved by koshpal")
	ErrNameTaken    = errors.New("this username belongs, or used to belong, to another account")
)

// reservedNames would clash with koshpal's own routes at /<owner>.
var reservedNames = []string{
	"about", "admin", "api", "assets", "audit", "explore", "favicon.ico", "healthz", "help", "join", "keys",
	"koshes", "login", "logout", "metrics", "new", "notifications", "oauth2", "orgs", "readyz", "robots.txt",
	"search", "security", "settings", "static", "tokens", "users",
}

type Identity struct {
	Issuer      string
	Subject     string
	Username    string
	DisplayName string
	SiteAdmin   bool
}

type User struct {
	ID        uuid.UUID
	Name      string
	SiteAdmin bool
}

// SyncUser creates the user on first login and otherwise brings the row in line with the identity.
// The old name of a renamed user stays reserved for them. A rename that cannot be honoured keeps the old name.
func (s *Store) SyncUser(ctx context.Context, id Identity) (User, error) {
	var out User
	err := s.inTx(ctx, func(q *db.Queries) error {
		u, err := q.GetUserBySubject(ctx, db.GetUserBySubjectParams{Issuer: id.Issuer, Subject: id.Subject})
		if errors.Is(err, pgx.ErrNoRows) {
			if err := createUser(ctx, q, id.Username, db.CreateUserParams{
				OidcIssuer: &id.Issuer, OidcSubject: &id.Subject, DisplayName: id.DisplayName, SiteAdmin: id.SiteAdmin,
			}); err != nil {
				return err
			}
			u, err = q.GetUserBySubject(ctx, db.GetUserBySubjectParams{Issuer: id.Issuer, Subject: id.Subject})
		}
		if err != nil {
			return err
		}
		out = User{ID: u.ID, Name: u.Name, SiteAdmin: id.SiteAdmin}
		if err := q.UpdateUser(ctx, db.UpdateUserParams{ID: u.ID, DisplayName: id.DisplayName, SiteAdmin: id.SiteAdmin}); err != nil {
			return err
		}
		if id.Username == "" || id.Username == u.Name {
			return nil
		}
		err = claimName(ctx, q, id.Username, u.ID)
		if errors.Is(err, ErrNameReserved) || errors.Is(err, ErrNameTaken) {
			slog.Warn("rename refused, keeping the old name", "user", u.Name, "wanted", id.Username, "err", err)
			return nil
		}
		if err != nil {
			return err
		}
		out.Name = id.Username
		return q.RenameOwner(ctx, db.RenameOwnerParams{ID: u.ID, Name: id.Username})
	})
	return out, err
}

func createUser(ctx context.Context, q *db.Queries, name string, p db.CreateUserParams) error {
	if _, err := q.GetNameHolder(ctx, name); err == nil {
		return ErrNameTaken
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	id, err := q.CreateOwner(ctx, db.CreateOwnerParams{Kind: "user", Name: name})
	if err != nil {
		return err
	}
	if err := claimName(ctx, q, name, id); err != nil {
		return err
	}
	p.ID = id
	return q.CreateUser(ctx, p)
}

func claimName(ctx context.Context, q *db.Queries, name string, owner uuid.UUID) error {
	if slices.Contains(reservedNames, strings.ToLower(name)) {
		return ErrNameReserved
	}
	if err := q.ReserveOwnerName(ctx, db.ReserveOwnerNameParams{Name: name, OwnerID: owner}); err != nil {
		return err
	}
	holder, err := q.GetNameHolder(ctx, name)
	if err != nil {
		return err
	}
	if holder != owner {
		return ErrNameTaken
	}
	return nil
}
