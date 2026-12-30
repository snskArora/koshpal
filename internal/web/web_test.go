package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/snskArora/koshpal/internal/auth"
)

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestRouter(t *testing.T) {
	h := Router(Deps{DB: pinger{}, Auth: auth.Fixed(auth.User{Name: "dev"})})
	if c := get(h, "/healthz").Code; c != http.StatusNoContent {
		t.Fatalf("healthz: %d", c)
	}
	if c := get(h, "/readyz").Code; c != http.StatusNoContent {
		t.Fatalf("readyz: %d", c)
	}
	w := get(h, "/api/v1/user")
	var u auth.User
	if err := json.Unmarshal(w.Body.Bytes(), &u); err != nil || u.Name != "dev" {
		t.Fatalf("user: %d %q %v", w.Code, w.Body.String(), err)
	}

	down := Router(Deps{DB: pinger{err: errors.New("down")}, Auth: auth.Fixed(auth.User{})})
	if c := get(down, "/readyz").Code; c != http.StatusServiceUnavailable {
		t.Fatalf("readyz with database down: %d", c)
	}
	if c := get(down, "/healthz").Code; c != http.StatusNoContent {
		t.Fatalf("healthz with database down: %d", c)
	}
}
