package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/sync/singleflight"

	"github.com/snskArora/koshpal/internal/config"
	"github.com/snskArora/koshpal/internal/secretbox"
	"github.com/snskArora/koshpal/internal/store"
	"github.com/snskArora/koshpal/internal/store/db"
)

const (
	CallbackPath = "/oauth2/callback"

	sessionLifetime = 24 * time.Hour
	maxRefreshAge   = 5 * time.Minute
	loginLifetime   = 15 * time.Minute

	purposeLogin   = "login-state"
	purposeRefresh = "refresh-token"
	purposeIDToken = "id-token"
)

// Fail renders an error page for a person.
type Fail func(w http.ResponseWriter, r *http.Request, status int, title, message string)

type OIDC struct {
	cfg       config.OIDC
	publicURL string
	secure    bool
	store     *store.Store
	box       *secretbox.Box
	fail      Fail
	http      *http.Client
	flight    singleflight.Group

	mu     sync.Mutex
	client *client
}

type client struct {
	oauth2.Config
	verifier   *oidc.IDTokenVerifier
	endSession string
}

func NewOIDC(cfg config.Config, st *store.Store, box *secretbox.Box, fail Fail) *OIDC {
	return &OIDC{
		cfg: cfg.OIDC, publicURL: cfg.PublicURL, secure: strings.HasPrefix(cfg.PublicURL, "https://"),
		store: st, box: box, fail: fail, http: &http.Client{Timeout: 5 * time.Second},
	}
}

// provider is discovered on first use, so koshpal starts and serves public pages while the provider is down.
func (o *OIDC) provider() (*client, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.client != nil {
		return o.client, nil
	}
	p, err := oidc.NewProvider(oidc.ClientContext(context.Background(), o.http), o.cfg.Issuer)
	if err != nil {
		return nil, err
	}
	var extra struct {
		EndSession string `json:"end_session_endpoint"`
	}
	if err := p.Claims(&extra); err != nil {
		return nil, err
	}
	ep := p.Endpoint()
	ep.AuthStyle = oauth2.AuthStyleInHeader
	o.client = &client{
		Config: oauth2.Config{
			ClientID: o.cfg.ClientID, ClientSecret: o.cfg.ClientSecret, Endpoint: ep,
			RedirectURL: o.publicURL + CallbackPath,
			Scopes:      []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess, "profile"},
		},
		verifier:   p.Verifier(&oidc.Config{ClientID: o.cfg.ClientID}),
		endSession: extra.EndSession,
	}
	return o.client, nil
}

func (o *OIDC) cookieName(name string) string {
	if o.secure {
		return "__Host-" + name
	}
	return name
}

func (o *OIDC) setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	c := &http.Cookie{Name: o.cookieName(name), Value: value, Path: "/", HttpOnly: true, Secure: o.secure, SameSite: http.SameSiteLaxMode, MaxAge: int(maxAge.Seconds())}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

type loginState struct {
	State    string    `json:"s"`
	Nonce    string    `json:"n"`
	Verifier string    `json:"v"`
	ReturnTo string    `json:"r"`
	Fresh    bool      `json:"f"`
	Started  time.Time `json:"t"`
}

// Login starts a sign-in. With ?fresh=1 the provider must ask for credentials again.
func (o *OIDC) Login(w http.ResponseWriter, r *http.Request) {
	c, err := o.provider()
	if err != nil {
		o.unavailable(w, r, "discovery", err)
		return
	}
	st := loginState{
		State: secretbox.RandomToken(), Nonce: secretbox.RandomToken(), Verifier: oauth2.GenerateVerifier(),
		ReturnTo: localPath(r.URL.Query().Get("return_to")), Fresh: r.URL.Query().Get("fresh") == "1", Started: time.Now(),
	}
	raw, err := json.Marshal(st)
	if err != nil {
		o.unavailable(w, r, "login state", err)
		return
	}
	o.setCookie(w, "koshpal_login", base64.RawURLEncoding.EncodeToString(o.box.Seal(purposeLogin, raw)), loginLifetime)
	opts := []oauth2.AuthCodeOption{oidc.Nonce(st.Nonce), oauth2.S256ChallengeOption(st.Verifier)}
	if st.Fresh {
		opts = append(opts, oauth2.SetAuthURLParam("prompt", "login"))
	}
	http.Redirect(w, r, c.AuthCodeURL(st.State, opts...), http.StatusSeeOther)
}

func (o *OIDC) readLogin(r *http.Request) (loginState, bool) {
	var st loginState
	ck, err := r.Cookie(o.cookieName("koshpal_login"))
	if err != nil {
		return st, false
	}
	sealed, err := base64.RawURLEncoding.DecodeString(ck.Value)
	if err != nil {
		return st, false
	}
	raw, err := o.box.Open(purposeLogin, sealed)
	if err != nil || json.Unmarshal(raw, &st) != nil {
		return st, false
	}
	return st, time.Since(st.Started) < loginLifetime
}

func (o *OIDC) Callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	st, ok := o.readLogin(r)
	if !ok || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(st.State)) != 1 {
		o.fail(w, r, http.StatusBadRequest, "This sign-in has expired", "Please start again from the sign-in button.")
		return
	}
	o.setCookie(w, "koshpal_login", "", 0)
	if code := q.Get("error"); code != "" {
		slog.Warn("sign-in refused by the provider", "error", code)
		o.fail(w, r, http.StatusForbidden, "Sign-in refused", "The sign-in service did not let this account into koshpal.")
		return
	}

	c, err := o.provider()
	if err != nil {
		o.unavailable(w, r, "discovery", err)
		return
	}
	ctx := oidc.ClientContext(r.Context(), o.http)
	tok, err := c.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(st.Verifier))
	if err != nil {
		if refused(err) {
			o.fail(w, r, http.StatusForbidden, "Sign-in refused", "The sign-in service did not finish this sign-in. Please try again.")
			return
		}
		o.unavailable(w, r, "code exchange", err)
		return
	}
	cl, raw, err := verify(ctx, c, tok)
	if err == nil && subtle.ConstantTimeCompare([]byte(cl.nonce), []byte(st.Nonce)) != 1 {
		err = errors.New("nonce mismatch")
	}
	if err == nil && tok.RefreshToken == "" {
		err = errors.New("the provider returned no refresh token")
	}
	if err == nil && st.Fresh && cl.authTime.Before(st.Started.Add(-time.Minute)) {
		err = errors.New("the provider did not ask for credentials again")
	}
	if err != nil {
		o.unavailable(w, r, "tokens", err)
		return
	}
	if !o.mayLogin(cl.Groups) {
		o.audit(ctx, store.Event{ActorName: cl.Username, Action: "login.refused", Detail: "not in an allowed group"})
		o.fail(w, r, http.StatusForbidden, "No access to koshpal", "Your account is not in a group that may use koshpal.")
		return
	}
	u, err := o.store.SyncUser(ctx, o.identity(cl))
	if errors.Is(err, store.ErrNameReserved) || errors.Is(err, store.ErrNameTaken) {
		o.audit(ctx, store.Event{ActorName: cl.Username, Action: "login.refused", Detail: err.Error()})
		o.fail(w, r, http.StatusConflict, "This username cannot be used", "Sign-in worked, but "+err.Error()+". Ask the administrator.")
		return
	}
	if err != nil {
		o.unavailable(w, r, "sync user", err)
		return
	}

	id := secretbox.RandomToken()
	if err := o.store.CreateSession(ctx, db.CreateSessionParams{
		IDHash: hash(id), UserID: u.ID, ExpiresAt: time.Now().Add(sessionLifetime), RefreshDue: refreshDue(tok), AuthTime: cl.authTime,
		RefreshToken: o.box.Seal(purposeRefresh, []byte(tok.RefreshToken)), IDToken: o.box.Seal(purposeIDToken, []byte(raw)),
	}); err != nil {
		o.unavailable(w, r, "create session", err)
		return
	}
	if old, err := r.Cookie(o.cookieName("koshpal_session")); err == nil {
		if err := o.store.DeleteSession(ctx, hash(old.Value)); err != nil {
			slog.Error("delete replaced session", "err", err)
		}
	}
	o.audit(ctx, store.Event{ActorID: u.ID, ActorName: u.Name, Action: "login"})
	o.setCookie(w, "koshpal_session", id, sessionLifetime)
	http.Redirect(w, r, st.ReturnTo, http.StatusSeeOther)
}

// Logout ends the koshpal session, then sends the browser to the provider to end the whole SSO session.
func (o *OIDC) Logout(w http.ResponseWriter, r *http.Request) {
	ck, err := r.Cookie(o.cookieName("koshpal_session"))
	if err != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s, err := o.store.Session(r.Context(), hash(ck.Value))
	if errors.Is(err, store.ErrNotFound) {
		o.setCookie(w, "koshpal_session", "", 0)
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err == nil {
		err = o.store.DeleteSession(r.Context(), s.IDHash)
	}
	if err != nil {
		o.unavailable(w, r, "end session", err)
		return
	}
	o.setCookie(w, "koshpal_session", "", 0)
	o.audit(r.Context(), store.Event{ActorID: s.UserID, ActorName: s.Name, Action: "logout"})

	idToken, openErr := o.box.Open(purposeIDToken, s.IDToken)
	c, err := o.provider()
	if err = errors.Join(openErr, err); err == nil && c.endSession == "" {
		err = errors.New("the provider has no end_session_endpoint")
	}
	if err != nil {
		slog.Error("single sign-out", "err", err)
		o.fail(w, r, http.StatusBadGateway, "Signed out of koshpal only", "The sign-in service could not be reached, so you may still be signed in there.")
		return
	}
	target, err := url.Parse(c.endSession)
	if err != nil {
		o.unavailable(w, r, "end session address", err)
		return
	}
	q := target.Query()
	q.Set("id_token_hint", string(idToken))
	q.Set("post_logout_redirect_uri", o.publicURL+"/")
	target.RawQuery = q.Encode()
	http.Redirect(w, r, target.String(), http.StatusSeeOther)
}

// Middleware attaches the user of a valid session. Without one the request goes on as anonymous.
func (o *OIDC) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ck, err := r.Cookie(o.cookieName("koshpal_session"))
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		s, err := o.session(r.Context(), hash(ck.Value))
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				slog.Error("session check, treating the request as anonymous", "err", err)
			}
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), User{ID: s.UserID, Name: s.Name, SiteAdmin: s.SiteAdmin, AuthTime: s.AuthTime})))
	})
}

func (o *OIDC) session(ctx context.Context, idHash []byte) (db.GetSessionRow, error) {
	s, err := o.store.Session(ctx, idHash)
	if err != nil || time.Now().Before(s.RefreshDue) {
		return s, err
	}
	// The provider rotates refresh tokens, so there is one refresh per session at a time, and it
	// must finish even when the browser that caused it goes away.
	v, err, _ := o.flight.Do(string(idHash), func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return o.refresh(ctx, idHash)
	})
	if err != nil {
		return s, err
	}
	return v.(db.GetSessionRow), nil
}

func (o *OIDC) refresh(ctx context.Context, idHash []byte) (db.GetSessionRow, error) {
	s, err := o.store.Session(ctx, idHash)
	if err != nil || time.Now().Before(s.RefreshDue) {
		return s, err
	}
	end := func(reason string) (db.GetSessionRow, error) {
		if err := o.store.DeleteSession(ctx, idHash); err != nil {
			return s, err
		}
		o.audit(ctx, store.Event{ActorID: s.UserID, ActorName: s.Name, Action: "session.ended", Detail: reason})
		return s, store.ErrNotFound
	}
	old, err := o.box.Open(purposeRefresh, s.RefreshToken)
	if err != nil {
		return end("the stored token cannot be read")
	}
	c, err := o.provider()
	if err != nil {
		return s, err
	}
	ctx = oidc.ClientContext(ctx, o.http)
	tok, err := c.TokenSource(ctx, &oauth2.Token{RefreshToken: string(old)}).Token()
	if refused(err) {
		return end("the sign-in service refused a refresh")
	}
	if err != nil {
		return s, fmt.Errorf("refresh: %w", err)
	}
	// Save the rotated token before anything else can fail: the old one is spent.
	p := db.RefreshSessionParams{IDHash: idHash, RefreshDue: s.RefreshDue, RefreshToken: o.box.Seal(purposeRefresh, []byte(tok.RefreshToken)), IDToken: s.IDToken}
	if err := o.store.RefreshSession(ctx, p); err != nil {
		return s, err
	}
	cl, raw, err := verify(ctx, c, tok)
	if err != nil {
		return s, fmt.Errorf("refresh: %w", err)
	}
	if s.OidcSubject == nil || cl.subject != *s.OidcSubject {
		return end("the refreshed token belongs to someone else")
	}
	if !o.mayLogin(cl.Groups) {
		return end("no longer in an allowed group")
	}
	if _, err := o.store.SyncUser(ctx, o.identity(cl)); err != nil {
		return s, err
	}
	p.RefreshDue, p.IDToken = refreshDue(tok), o.box.Seal(purposeIDToken, []byte(raw))
	if err := o.store.RefreshSession(ctx, p); err != nil {
		return s, err
	}
	return o.store.Session(ctx, idHash)
}

type claims struct {
	Username string   `json:"preferred_username"`
	Name     string   `json:"name"`
	Groups   []string `json:"groups"`
	AuthTime int64    `json:"auth_time"`

	issuer, subject, nonce string
	authTime               time.Time
}

func verify(ctx context.Context, c *client, tok *oauth2.Token) (claims, string, error) {
	var cl claims
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return cl, "", errors.New("the provider returned no ID token")
	}
	t, err := c.verifier.Verify(ctx, raw)
	if err != nil {
		return cl, "", err
	}
	if err := t.Claims(&cl); err != nil {
		return cl, "", err
	}
	cl.issuer, cl.subject, cl.nonce = t.Issuer, t.Subject, t.Nonce
	if cl.subject == "" || cl.Username == "" {
		return cl, "", errors.New("the ID token lacks sub or preferred_username")
	}
	cl.authTime = time.Unix(cl.AuthTime, 0)
	return cl, raw, nil
}

func (o *OIDC) identity(cl claims) store.Identity {
	return store.Identity{Issuer: cl.issuer, Subject: cl.subject, Username: cl.Username, DisplayName: cl.Name, SiteAdmin: anyOf(cl.Groups, o.cfg.AdminGroups)}
}

func (o *OIDC) mayLogin(groups []string) bool {
	return slices.Contains(o.cfg.LoginGroups, "*") || anyOf(groups, o.cfg.LoginGroups)
}

func anyOf(have, want []string) bool {
	return slices.ContainsFunc(have, func(g string) bool { return slices.Contains(want, g) })
}

// refused separates a clear no from an outage: only a clear no may end a session.
func refused(err error) bool {
	var re *oauth2.RetrieveError
	return errors.As(err, &re) && (re.ErrorCode == "invalid_grant" || re.ErrorCode == "access_denied")
}

func refreshDue(tok *oauth2.Token) time.Time {
	due := time.Now().Add(maxRefreshAge)
	if !tok.Expiry.IsZero() && tok.Expiry.Before(due) {
		return tok.Expiry
	}
	return due
}

func hash(id string) []byte {
	h := sha256.Sum256([]byte(id))
	return h[:]
}

// localPath keeps redirects after sign-in on this site.
func localPath(p string) string {
	u, err := url.Parse(p)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\\r\n\t") {
		return "/"
	}
	return p
}

func (o *OIDC) audit(ctx context.Context, e store.Event) {
	if err := o.store.Audit(context.WithoutCancel(ctx), e); err != nil {
		slog.Error("audit", "action", e.Action, "actor", e.ActorName, "err", err)
	}
}

func (o *OIDC) unavailable(w http.ResponseWriter, r *http.Request, where string, err error) {
	slog.Error("sign-in", "step", where, "err", err)
	o.fail(w, r, http.StatusBadGateway, "Something went wrong", "koshpal could not finish this step with the sign-in service. Please try again.")
}
