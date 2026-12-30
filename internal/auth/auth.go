package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	SiteAdmin bool      `json:"site_admin"`
	AuthTime  time.Time `json:"-"`
}

const freshFor = 10 * time.Minute

// Fresh reports whether the person gave their credentials recently enough for a sensitive action.
func (u User) Fresh() bool { return time.Since(u.AuthTime) <= freshFor }

type ctxKey struct{}

func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

func FromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

// Fixed treats every request as u. It is for local development only.
func Fixed(u User) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := u
			u.AuthTime = time.Now()
			next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), u)))
		})
	}
}
