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

// EnsurePerson finds the user behind an identity, or creates one who has not signed in yet.
// Unlike SyncUser it changes nothing about an existing user.
func (s *Store) EnsurePerson(ctx context.Context, issuer, subject, username string) (User, error) {
	var out User
	err := s.inTx(ctx, func(q *db.Queries) error {
		key := db.GetUserBySubjectParams{Issuer: issuer, Subject: subject}
		u, err := q.GetUserBySubject(ctx, key)
		if errors.Is(err, pgx.ErrNoRows) {
			if err := createUser(ctx, q, username, db.CreateUserParams{OidcIssuer: &issuer, OidcSubject: &subject}); err != nil {
				return err
			}
			u, err = q.GetUserBySubject(ctx, key)
		}
		out = User{ID: u.ID, Name: u.Name}
		return err
	})
	return out, err
}

// RelinkUser gives an existing user a new identity. Everything that opened the old one is removed:
// a re-created account often follows a takeover, and the intruder may have added keys.
func (s *Store) RelinkUser(ctx context.Context, name, issuer, subject string) (User, error) {
	var out User
	err := s.inTx(ctx, func(q *db.Queries) error {
		u, err := q.GetUserByName(ctx, name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out = User{ID: u.ID, Name: u.Name}
		if _, err := q.GetUserBySubject(ctx, db.GetUserBySubjectParams{Issuer: issuer, Subject: subject}); err == nil {
			return errors.New("this identity is already linked to a koshpal user")
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := q.RelinkUser(ctx, db.RelinkUserParams{ID: u.ID, Issuer: issuer, Subject: subject}); err != nil {
			return err
		}
		if err := errors.Join(q.DeleteSessionsOfUser(ctx, u.ID), q.RemoveAllSSHKeys(ctx, u.ID), q.RemoveAllTokens(ctx, u.ID)); err != nil {
			return err
		}
		return q.AddAuditEvent(ctx, db.AddAuditEventParams{ActorName: "koshpal admin", Action: "user.relink", Target: u.Name, Detail: "new sub " + subject})
	})
	return out, err
}
