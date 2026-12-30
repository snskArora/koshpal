package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/snskArora/koshpal/internal/auth"
	"github.com/snskArora/koshpal/internal/directory"
	"github.com/snskArora/koshpal/internal/git"
	"github.com/snskArora/koshpal/internal/store"
)

const issuer = "https://auth.test"

type site struct {
	t    *testing.T
	st   *store.Store
	h    http.Handler
	data string
	id   string
	dir  map[string]directory.Person
	down bool
	age  time.Duration
}

func newSite(t *testing.T, withDirectory bool) *site {
	dbURL := os.Getenv("KOSHPAL_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("KOSHPAL_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	s := &site{t: t, st: st, data: t.TempDir(), id: uuid.NewString()[:8], dir: map[string]directory.Person{}}
	repos, err := git.Open(s.data)
	if err != nil {
		t.Fatal(err)
	}
	d := Deps{DB: st, Store: st, Repos: repos, Issuer: issuer, Auth: func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if name := r.Header.Get("X-Test-User"); name != "" {
				u, err := st.UserByName(r.Context(), name)
				if err != nil {
					t.Error(err)
				}
				r = r.WithContext(auth.WithUser(r.Context(), auth.User{ID: u.ID, Name: u.Name, SiteAdmin: strings.HasPrefix(name, "root"), AuthTime: time.Now().Add(-s.age)}))
			}
			next.ServeHTTP(w, r)
		})
	}}
	if withDirectory {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := s.dir[r.URL.Query().Get("username")]
			switch {
			case r.Header.Get("Authorization") != "Bearer key":
				w.WriteHeader(http.StatusUnauthorized)
			case s.down:
				w.WriteHeader(http.StatusBadGateway)
			case !ok:
				w.WriteHeader(http.StatusNotFound)
			default:
				json.NewEncoder(w).Encode(p)
			}
		}))
		t.Cleanup(srv.Close)
		d.People = directory.New(srv.URL, "key")
	}
	s.h = Router(d)
	return s
}

func (s *site) user(name string) string {
	s.t.Helper()
	name += s.id
	if _, err := s.st.EnsurePerson(context.Background(), issuer, "sub-"+name, name); err != nil {
		s.t.Fatal(err)
	}
	return name
}

func (s *site) do(user, method, path string, form url.Values) *http.Response {
	s.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.Header.Set("X-Test-User", user)
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	return w.Result()
}

func (s *site) want(user, method, path string, form url.Values, status int) string {
	s.t.Helper()
	resp := s.do(user, method, path, form)
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != status {
		s.t.Fatalf("%q %s %s: status %d, want %d\n%s", user, method, path, resp.StatusCode, status, b)
	}
	if loc := resp.Header.Get("Location"); loc != "" {
		return loc
	}
	return string(b)
}

func (s *site) repos() int {
	list, err := filepath.Glob(filepath.Join(s.data, "koshes", "*.git", "HEAD"))
	if err != nil {
		s.t.Fatal(err)
	}
	return len(list)
}

func TestKoshAccess(t *testing.T) {
	s := newSite(t, false)
	owner, member, other, root := s.user("owner"), s.user("member"), s.user("other"), s.user("root")
	k := "/" + owner + "/vault"

	s.want("", "GET", "/new", nil, 303)
	s.want(owner, "POST", "/new", url.Values{"name": {"vault"}}, 303)
	if s.repos() != 1 {
		t.Fatal("no repository on disk")
	}
	for _, name := range []string{"vault", "VAULT", "", "a/b", "..", "x.git", strings.Repeat("a", 101)} {
		s.want(owner, "POST", "/new", url.Values{"name": {name}}, 422)
	}
	if s.repos() != 1 {
		t.Fatal("a refused kosh left a repository")
	}

	for _, u := range []string{"", other, root} {
		s.want(u, "GET", k, nil, 404)
		s.want(u, "GET", k+"/settings", nil, 404)
		s.want(u, "POST", k+"/delete", url.Values{"confirm": {owner + "/vault"}}, 404)
		if strings.Contains(s.want(u, "GET", "/"+owner, nil, 200), "vault") {
			t.Fatalf("%q sees the private kosh in the list", u)
		}
	}

	for role, settings := range map[string]int{"reader": 403, "writer": 403, "maintainer": 403, "admin": 200} {
		s.want(owner, "POST", k+"/members", url.Values{"username": {member}, "role": {role}}, 303)
		s.want(member, "GET", k, nil, 200)
		s.want(member, "GET", k+"/settings", nil, settings)
		if settings == 403 {
			s.want(member, "POST", k+"/members", url.Values{"username": {member}, "role": {"admin"}}, 403)
			s.want(member, "POST", k+"/delete", url.Values{"confirm": {owner + "/vault"}}, 403)
		}
		if !strings.Contains(s.want(member, "GET", "/", nil, 200), "vault") {
			t.Fatal("the member does not see the kosh on their start page")
		}
	}
	s.want(owner, "POST", k+"/members", url.Values{"username": {member}, "role": {"owner"}}, 422)
	s.want(owner, "POST", k+"/members", url.Values{"username": {owner}, "role": {"reader"}}, 422)
	s.want(owner, "POST", k+"/members", url.Values{"username": {"nobody" + s.id}, "role": {"reader"}}, 422)

	m, err := s.st.UserByName(context.Background(), member)
	if err != nil {
		t.Fatal(err)
	}
	s.want(owner, "POST", k+"/members/remove", url.Values{"user": {m.ID.String()}}, 303)
	s.want(member, "GET", k, nil, 404)

	s.want(owner, "POST", k+"/settings", url.Values{"description": {"<b>x</b>"}}, 422)
	s.want(owner, "POST", k+"/settings", url.Values{"description": {"<b>x</b>"}, "visibility": {"public"}}, 303)
	if page := s.want("", "GET", k, nil, 200); strings.Contains(page, "<b>x</b>") {
		t.Fatal("the description is not escaped")
	}
	s.want("", "GET", k+"/settings", nil, 303)
	s.want(other, "GET", k+"/settings", nil, 403)

	s.want(owner, "POST", k+"/delete", url.Values{"confirm": {"vault"}}, 422)
	s.want(owner, "POST", k+"/delete", url.Values{"confirm": {owner + "/vault"}}, 303)
	s.want(owner, "GET", k, nil, 404)
	if s.repos() != 0 {
		t.Fatal("the repository is still on disk")
	}
}

func TestOldOwnerNameRedirects(t *testing.T) {
	s := newSite(t, false)
	old := s.user("old")
	s.want(old, "POST", "/new", url.Values{"name": {"Box"}}, 303)
	renamed := "new" + s.id
	if _, err := s.st.SyncUser(context.Background(), store.Identity{Issuer: issuer, Subject: "sub-" + old, Username: renamed}); err != nil {
		t.Fatal(err)
	}
	if to := s.want(renamed, "GET", "/"+old+"/box/settings", nil, 301); to != "/"+renamed+"/Box/settings" {
		t.Fatalf("redirected to %s", to)
	}
	if to := s.want("", "GET", "/"+old, nil, 301); to != "/"+renamed {
		t.Fatalf("redirected to %s", to)
	}
	s.want("", "GET", "/"+old+"/box", nil, 404)
}

func TestInviteThroughDirectory(t *testing.T) {
	s := newSite(t, true)
	owner := s.user("owner")
	s.want(owner, "POST", "/new", url.Values{"name": {"vault"}}, 303)
	k := "/" + owner + "/vault"
	add := func(name string, status int) {
		t.Helper()
		s.want(owner, "POST", k+"/members", url.Values{"username": {name}, "role": {"reader"}}, status)
	}
	fresh, barred, recreated := "fresh"+s.id, "barred"+s.id, s.user("again")
	s.dir[fresh] = directory.Person{Sub: "sub-x" + s.id, Username: fresh, Active: true, Allowed: true}
	s.dir[barred] = directory.Person{Sub: "sub-y" + s.id, Username: barred, Active: true}
	s.dir[recreated] = directory.Person{Sub: "sub-z" + s.id, Username: recreated, Active: true, Allowed: true}

	add(fresh, 303)
	s.want(fresh, "GET", k, nil, 200)
	add(barred, 422)
	add("unknown"+s.id, 422)
	add(recreated, 422)
	if _, err := s.st.RelinkUser(context.Background(), recreated, issuer, "sub-z"+s.id); err != nil {
		t.Fatal(err)
	}
	add(recreated, 303)
	if _, err := s.st.RelinkUser(context.Background(), owner, issuer, "sub-z"+s.id); err == nil {
		t.Fatal("one identity was linked to two users")
	}
	s.down = true
	add(fresh, 502)
}
