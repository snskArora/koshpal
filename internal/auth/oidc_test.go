package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/jackc/pgx/v5"

	"github.com/snskArora/koshpal/internal/auth"
	"github.com/snskArora/koshpal/internal/config"
	"github.com/snskArora/koshpal/internal/secretbox"
	"github.com/snskArora/koshpal/internal/store"
	"github.com/snskArora/koshpal/internal/web"
)

// provider imitates Hydra: rotating refresh tokens, and a clear refusal or an outage on demand.
type provider struct {
	*httptest.Server
	key *rsa.PrivateKey

	mu        sync.Mutex
	sub, name string
	groups    []string
	nonce     string
	prompt    string
	badNonce  bool
	refresh   string
	refreshes int
	status    int
	logout    url.Values
}

func newProvider(t *testing.T) *provider {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &provider{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"issuer": p.URL, "authorization_endpoint": p.URL + "/auth", "token_endpoint": p.URL + "/token",
			"jwks_uri": p.URL + "/jwks", "end_session_endpoint": p.URL + "/logout", "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), KeyID: "k", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("GET /auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		p.mu.Lock()
		p.nonce, p.prompt = q.Get("nonce"), q.Get("prompt")
		p.mu.Unlock()
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=c&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.FormValue("grant_type") == "refresh_token" {
			p.refreshes++
			if p.status != 0 {
				w.WriteHeader(p.status)
				if p.status < 500 {
					io.WriteString(w, `{"error":"invalid_grant"}`)
				}
				return
			}
			if r.FormValue("refresh_token") != p.refresh {
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"error":"invalid_grant"}`)
				return
			}
			time.Sleep(50 * time.Millisecond)
		} else if r.FormValue("code_verifier") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		p.refresh = secretbox.RandomToken()
		json.NewEncoder(w).Encode(map[string]any{"access_token": "a", "token_type": "bearer", "expires_in": 300, "refresh_token": p.refresh, "id_token": p.idToken(t)})
	})
	mux.HandleFunc("GET /logout", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.logout = r.URL.Query()
		p.mu.Unlock()
		http.Redirect(w, r, r.URL.Query().Get("post_logout_redirect_uri"), http.StatusFound)
	})
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

func (p *provider) idToken(t *testing.T) string {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: p.key}, (&jose.SignerOptions{}).WithHeader("kid", "k"))
	if err != nil {
		t.Error(err)
		return ""
	}
	nonce := p.nonce
	if p.badNonce {
		nonce = "other"
	}
	now := time.Now().Unix()
	body, _ := json.Marshal(map[string]any{"iss": p.URL, "sub": p.sub, "aud": "koshpal", "iat": now, "exp": now + 300, "auth_time": now, "nonce": nonce, "preferred_username": p.name, "name": "N", "groups": p.groups})
	sig, err := signer.Sign(body)
	if err != nil {
		t.Error(err)
		return ""
	}
	out, _ := sig.CompactSerialize()
	return out
}

func (p *provider) set(fn func()) { p.mu.Lock(); defer p.mu.Unlock(); fn() }

type env struct {
	t    *testing.T
	p    *provider
	app  *httptest.Server
	st   *store.Store
	conn *pgx.Conn
}

func setup(t *testing.T) *env {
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
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(ctx) })

	p := newProvider(t)
	p.sub, p.name, p.groups = "sub-"+suffix(), "u"+suffix(), []string{"koshpal"}
	var h http.Handler
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) }))
	t.Cleanup(app.Close)
	box, err := secretbox.New(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	login := auth.NewOIDC(config.Config{PublicURL: app.URL, OIDC: config.OIDC{
		Issuer: p.URL, ClientID: "koshpal", ClientSecret: "s", LoginGroups: []string{"koshpal", "admins"}, AdminGroups: []string{"admins"},
	}}, st, box, web.Message)
	h = web.Router(web.Deps{DB: st, Auth: login.Middleware, Login: login, Issuer: p.URL})
	return &env{t: t, p: p, app: app, st: st, conn: conn}
}

func suffix() string {
	return strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(secretbox.RandomToken())[:12])
}

func browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func (e *env) get(c *http.Client, path string) (int, string, *url.URL) {
	e.t.Helper()
	resp, err := c.Get(e.app.URL + path)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Request.URL
}

func (e *env) me(c *http.Client) (auth.User, bool) {
	e.t.Helper()
	code, body, _ := e.get(c, "/api/v1/user")
	var u auth.User
	if code == http.StatusOK {
		if err := json.Unmarshal([]byte(body), &u); err != nil {
			e.t.Fatal(err)
		}
	}
	return u, code == http.StatusOK
}

func (e *env) makeDue() {
	e.t.Helper()
	if _, err := e.conn.Exec(context.Background(), `update sessions set refresh_due = now() - interval '1 second' where user_id = (select id from users where oidc_subject = $1)`, e.p.sub); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) count(query string, args ...any) (n int) {
	e.t.Helper()
	if err := e.conn.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestLoginRefreshLogout(t *testing.T) {
	e := setup(t)
	c := browser()
	if _, ok := e.me(c); ok {
		t.Fatal("anonymous request has a user")
	}
	if _, _, at := e.get(c, "/login?return_to=/healthz"); at.Path != "/healthz" {
		t.Fatalf("landed on %s", at)
	}
	u, ok := e.me(c)
	if !ok || u.Name != e.p.name || u.SiteAdmin {
		t.Fatalf("after login: %+v %v", u, ok)
	}

	e.p.set(func() { e.p.groups = []string{"admins"} })
	e.makeDue()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			resp, err := c.Get(e.app.URL + "/api/v1/user")
			if err != nil {
				t.Error(err)
				return
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("during refresh: %d", resp.StatusCode)
			}
		})
	}
	wg.Wait()
	if e.p.refreshes != 1 {
		t.Fatalf("20 parallel requests made %d refreshes", e.p.refreshes)
	}
	if u, _ := e.me(c); !u.SiteAdmin {
		t.Fatal("the new group did not arrive with the refresh")
	}

	e.p.set(func() { e.p.status = http.StatusBadGateway })
	e.makeDue()
	if _, ok := e.me(c); ok {
		t.Fatal("an overdue session was trusted while the provider is down")
	}
	e.p.set(func() { e.p.status = 0 })
	if _, ok := e.me(c); !ok {
		t.Fatal("an outage ended the session")
	}

	resp, err := c.PostForm(e.app.URL+"/logout", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if e.p.logout.Get("id_token_hint") == "" || e.p.logout.Get("post_logout_redirect_uri") != e.app.URL+"/" {
		t.Fatalf("single sign-out request: %v", e.p.logout)
	}
	if _, ok := e.me(c); ok {
		t.Fatal("still signed in after logout")
	}
	for _, action := range []string{"login", "logout"} {
		if n := e.count(`select count(*) from audit_events where actor_name = $1 and action = $2`, u.Name, action); n != 1 {
			t.Fatalf("%d audit events for %s", n, action)
		}
	}
}

func TestSessionEnds(t *testing.T) {
	for name, breakIt := range map[string]func(p *provider){
		"refused":        func(p *provider) { p.status = http.StatusBadRequest },
		"group removed":  func(p *provider) { p.groups = []string{"other"} },
		"other identity": func(p *provider) { p.sub = "someone-else" },
	} {
		t.Run(name, func(t *testing.T) {
			e := setup(t)
			c := browser()
			e.get(c, "/login")
			e.makeDue()
			e.p.set(func() { breakIt(e.p) })
			if _, ok := e.me(c); ok {
				t.Fatal("still signed in")
			}
			if n := e.count(`select count(*) from sessions s join owners o on o.id = s.user_id where o.name = $1`, e.p.name); n != 0 {
				t.Fatal("the session row is still there")
			}
		})
	}
	t.Run("expired", func(t *testing.T) {
		e := setup(t)
		c := browser()
		e.get(c, "/login")
		if _, err := e.conn.Exec(context.Background(), `update sessions set expires_at = now() where user_id = (select id from users where oidc_subject = $1)`, e.p.sub); err != nil {
			t.Fatal(err)
		}
		if _, ok := e.me(c); ok {
			t.Fatal("still signed in after 24 hours")
		}
	})
}

func TestLoginRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		breakIt func(p *provider)
		status  int
	}{
		"no group":      {func(p *provider) { p.groups = nil }, http.StatusForbidden},
		"reserved name": {func(p *provider) { p.name = "api" }, http.StatusConflict},
		"wrong nonce":   {func(p *provider) { p.badNonce = true }, http.StatusBadGateway},
	} {
		t.Run(name, func(t *testing.T) {
			e := setup(t)
			e.p.set(func() { tc.breakIt(e.p) })
			c := browser()
			if code, _, _ := e.get(c, "/login"); code != tc.status {
				t.Fatalf("status %d, want %d", code, tc.status)
			}
			if _, ok := e.me(c); ok {
				t.Fatal("signed in")
			}
		})
	}
	t.Run("forged callback", func(t *testing.T) {
		e := setup(t)
		if code, _, _ := e.get(browser(), auth.CallbackPath+"?code=c&state=x"); code != http.StatusBadRequest {
			t.Fatalf("status %d", code)
		}
	})
	t.Run("cross-site logout", func(t *testing.T) {
		e := setup(t)
		c := browser()
		e.get(c, "/login")
		req, _ := http.NewRequest(http.MethodPost, e.app.URL+"/logout", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if _, ok := e.me(c); resp.StatusCode != http.StatusForbidden || !ok {
			t.Fatalf("status %d, still signed in %v", resp.StatusCode, ok)
		}
	})
}

func TestReturnToStaysLocal(t *testing.T) {
	e := setup(t)
	for _, target := range []string{"https://evil.example", "//evil.example", `/\evil.example`, "javascript:alert(1)"} {
		_, _, at := e.get(browser(), "/login?return_to="+url.QueryEscape(target))
		if at.String() != e.app.URL+"/" {
			t.Errorf("%q led to %s", target, at)
		}
	}
}

func TestFreshLogin(t *testing.T) {
	e := setup(t)
	c := browser()
	e.get(c, "/login")
	if e.p.prompt != "" {
		t.Fatalf("plain login sent prompt=%s", e.p.prompt)
	}
	e.get(c, "/login?fresh=1")
	if e.p.prompt != "login" {
		t.Fatalf("fresh login sent prompt=%q", e.p.prompt)
	}
	if n := e.count(`select count(*) from sessions s join users u on u.id = s.user_id where u.oidc_subject = $1`, e.p.sub); n != 1 {
		t.Fatalf("%d sessions after a fresh login, want the old one replaced", n)
	}
}

func TestRename(t *testing.T) {
	e := setup(t)
	c := browser()
	old, renamed := e.p.name, "r"+suffix()
	e.get(c, "/login")
	e.p.set(func() { e.p.name = renamed })
	e.makeDue()
	before, ok := e.me(c)
	if !ok || before.Name != renamed {
		t.Fatalf("after rename: %+v", before)
	}
	u, err := e.st.UserByName(context.Background(), old)
	if err != nil || u.ID != before.ID || u.Name != renamed {
		t.Fatalf("the old name leads to %+v, %v", u, err)
	}

	e.p.set(func() { e.p.sub, e.p.name = "sub-"+suffix(), old })
	if code, _, _ := e.get(browser(), "/login"); code != http.StatusConflict {
		t.Fatalf("someone else took the old name: status %d", code)
	}
}
