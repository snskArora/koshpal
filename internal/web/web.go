package web

import (
	"context"
	"embed"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/snskArora/koshpal/internal/auth"
	"github.com/snskArora/koshpal/internal/directory"
	"github.com/snskArora/koshpal/internal/git"
	"github.com/snskArora/koshpal/internal/store"
)

//go:embed static
var static embed.FS

type Pinger interface {
	Ping(ctx context.Context) error
}

// Login is nil when the server runs with a fixed dev user.
type Login interface {
	Login(w http.ResponseWriter, r *http.Request)
	Callback(w http.ResponseWriter, r *http.Request)
	Logout(w http.ResponseWriter, r *http.Request)
}

type Deps struct {
	DB     Pinger
	Auth   func(http.Handler) http.Handler
	Login  Login
	Issuer string

	Store  *store.Store
	Repos  *git.Repos
	People *directory.Client // nil: only people who signed in once can become members
}

func Router(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, securityHeaders(d.Issuer), http.NewCrossOriginProtection().Handler)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := d.DB.Ping(ctx); err != nil {
			slog.Warn("readyz", "err", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	r.Handle("/static/*", http.FileServerFS(static))

	if d.Login != nil {
		r.Get("/login", d.Login.Login)
		r.Get(auth.CallbackPath, d.Login.Callback)
		r.Post("/logout", d.Login.Logout)
	}

	r.Group(func(r chi.Router) {
		r.Use(d.Auth)
		koshes{store: d.Store, repos: d.Repos, people: d.People, issuer: d.Issuer}.routes(r)
		r.Get("/api/v1/user", func(w http.ResponseWriter, r *http.Request) {
			u := user(r)
			if u == nil {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
				return
			}
			writeJSON(w, http.StatusOK, u)
		})
	})
	r.NotFound(d.Auth(http.HandlerFunc(notFound)).ServeHTTP)
	return r
}

// Message renders an error page. It fits auth.Fail.
func Message(w http.ResponseWriter, r *http.Request, status int, title, text string) {
	render(w, r, status, message(user(r), title, text))
}

func user(r *http.Request) *auth.User {
	if u, ok := auth.FromContext(r.Context()); ok {
		return &u
	}
	return nil
}

func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		slog.Warn("render", "path", r.URL.Path, "err", err)
	}
}

// securityHeaders lets forms lead to the sign-in service too: signing out redirects there, and browsers check it.
func securityHeaders(issuer string) func(http.Handler) http.Handler {
	formAction := "'self'"
	if u, err := url.Parse(issuer); err == nil && u.Host != "" {
		formAction += " " + u.Scheme + "://" + u.Host
	}
	csp := "default-src 'none'; style-src 'self'; script-src 'self'; img-src 'self'; connect-src 'self'; form-action " + formAction + "; frame-ancestors 'none'; base-uri 'none'"
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", csp)
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "same-origin")
			next.ServeHTTP(w, r)
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
