package web

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/snskArora/koshpal/internal/store"
)

func newKeyLine(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
}

func (s *site) kosh(owner, name string) store.Kosh {
	s.t.Helper()
	u, err := s.st.UserByName(context.Background(), owner)
	if err != nil {
		s.t.Fatal(err)
	}
	k, err := s.st.Kosh(context.Background(), owner, name, u.ID)
	if err != nil {
		s.t.Fatal(err)
	}
	return k
}

func TestRenameKosh(t *testing.T) {
	s := newSite(t, false)
	o := s.user("owner")
	for _, n := range []string{"one", "two"} {
		s.want(o, "POST", "/new", url.Values{"name": {n}}, 303)
	}
	p := "/" + o
	s.want(o, "POST", p+"/one/rename", url.Values{"name": {"two"}}, 422)
	s.want(o, "POST", p+"/one/rename", url.Values{"name": {"b/d"}}, 422)
	s.want(o, "POST", p+"/one/rename", url.Values{"name": {"uno"}}, 303)
	if to := s.want(o, "GET", p+"/one/settings", nil, 301); to != p+"/uno/settings" {
		t.Fatal(to)
	}
	s.want("", "GET", p+"/one", nil, 404)
	s.want(o, "POST", p+"/uno/rename", url.Values{"name": {"UNO"}}, 303)
	s.want(o, "GET", p+"/UNO", nil, 200)
	s.want(o, "POST", "/new", url.Values{"name": {"one"}}, 303)
	s.want(o, "GET", p+"/one", nil, 200)
	s.want(o, "POST", p+"/one/rename", url.Values{"name": {"three"}}, 303)
	if to := s.want(o, "GET", p+"/one", nil, 301); to != p+"/three" {
		t.Fatal(to)
	}
}

func TestTransfer(t *testing.T) {
	s := newSite(t, false)
	o, to, other := s.user("owner"), s.user("heir"), s.user("other")
	s.want(o, "POST", "/new", url.Values{"name": {"vault"}}, 303)
	p, id := "/"+o+"/vault", s.kosh(o, "vault").ID.String()
	answer := func(a string) url.Values { return url.Values{"kosh": {id}, "answer": {a}} }

	s.want(to, "POST", "/settings/transfers", answer("accept"), 404)
	s.want(o, "POST", p+"/transfer", url.Values{"username": {o}}, 422)
	s.want(o, "POST", p+"/transfer", url.Values{"username": {to}}, 303)
	s.want(to, "GET", p, nil, 404)
	s.want(other, "POST", "/settings/transfers", answer("accept"), 404)
	s.want(o, "POST", p+"/transfer/cancel", nil, 303)
	s.want(to, "POST", "/settings/transfers", answer("accept"), 404)

	s.want(o, "POST", p+"/transfer", url.Values{"username": {to}}, 303)
	s.want(to, "POST", "/new", url.Values{"name": {"Vault"}}, 303)
	s.want(to, "POST", "/settings/transfers", answer("accept"), 409)
	s.want(to, "POST", "/"+to+"/Vault/rename", url.Values{"name": {"mine"}}, 303)
	if !strings.Contains(s.want(to, "GET", "/", nil, 200), "offered to you") {
		t.Fatal("the failed attempt used up the offer")
	}
	s.want(to, "POST", "/settings/transfers", answer("accept"), 303)
	if got := s.want(o, "GET", p, nil, 301); got != "/"+to+"/vault" {
		t.Fatal(got)
	}
	s.want(to, "GET", "/"+to+"/vault/settings", nil, 200)
	s.want(o, "GET", "/"+to+"/vault", nil, 200)
	s.want(o, "GET", "/"+to+"/vault/settings", nil, 403)
}

func TestSiteAdmin(t *testing.T) {
	s := newSite(t, false)
	o, root := s.user("owner"), s.user("root")
	s.want(o, "POST", "/new", url.Values{"name": {"vault"}, "description": {"hush"}}, 303)
	id := s.kosh(o, "vault").ID.String()
	s.want("", "GET", "/admin", nil, 303)
	s.want(o, "GET", "/admin", nil, 404)
	s.want(o, "POST", "/admin/delete/"+id, url.Values{"confirm": {o + "/vault"}}, 404)
	if page := s.want(root, "GET", "/admin", nil, 200); !strings.Contains(page, id) || strings.Contains(page, "hush") {
		t.Fatal("the admin list should name the kosh and nothing more")
	}
	s.want(root, "GET", "/"+o+"/vault", nil, 404)
	s.want(root, "POST", "/admin/delete/"+id, url.Values{"confirm": {"x"}}, 422)
	s.want(root, "POST", "/admin/delete/"+id, url.Values{"confirm": {o + "/vault"}}, 303)
	if s.repos() != 0 {
		t.Fatal("the repository is still on disk")
	}
}

func TestFreshSignIn(t *testing.T) {
	s := newSite(t, false)
	o, root := s.user("owner"), s.user("root")
	s.want(o, "POST", "/new", url.Values{"name": {"vault"}}, 303)
	id := s.kosh(o, "vault").ID.String()
	s.age = 11 * time.Minute
	for path, who := range map[string]string{
		"/settings/keys": o, "/settings/tokens": o, "/" + o + "/vault/delete": o, "/" + o + "/vault/transfer": o, "/admin/delete/" + id: root,
	} {
		for _, method := range []string{"GET", "POST"} {
			if to := s.want(who, method, path, url.Values{"confirm": {o + "/vault"}}, 303); to != "/login?fresh=1&return_to="+url.QueryEscape(path) {
				t.Errorf("%s %s led to %s", method, path, to)
			}
		}
	}
	s.want(o, "GET", "/settings", nil, 200)
	s.want(o, "GET", "/"+o+"/vault/settings", nil, 200)
}

func TestKeysAndTokens(t *testing.T) {
	s := newSite(t, false)
	o, other := s.user("owner"), s.user("other")
	s.want(o, "POST", "/new", url.Values{"name": {"vault"}}, 303)
	s.want(other, "POST", "/new", url.Values{"name": {"theirs"}}, 303)
	mine, theirs := s.kosh(o, "vault").ID.String(), s.kosh(other, "theirs").ID.String()

	key := newKeyLine(t)
	s.want(o, "POST", "/settings/keys", url.Values{"key": {"ssh-ed25519 AAAA"}}, 422)
	s.want(o, "POST", "/settings/keys", url.Values{"key": {key}}, 422)
	s.want(o, "POST", "/settings/keys", url.Values{"key": {key + " laptop"}, "access": {"read"}}, 303)
	s.want(other, "POST", "/settings/keys", url.Values{"key": {key}, "title": {"x"}}, 422)
	if page := s.want(o, "GET", "/settings", nil, 200); !strings.Contains(page, "laptop") || !strings.Contains(page, "read-only") {
		t.Fatal("the key is not listed")
	}

	form := func(days, kosh string) url.Values { return url.Values{"title": {"ci"}, "days": {days}, "kosh": {kosh}} }
	s.want(o, "POST", "/settings/tokens", form("91", mine), 422)
	s.want(o, "POST", "/settings/tokens", form("", mine), 422)
	s.want(o, "POST", "/settings/tokens", form("30", theirs), 422)
	s.want(o, "POST", "/settings/tokens", url.Values{"title": {"ci"}, "days": {"30"}}, 422)
	page := s.want(o, "POST", "/settings/tokens", form("90", mine), 200)
	token := regexp.MustCompile(`kosh_[\w-]{43}`).FindString(page)
	if token == "" {
		t.Fatal("no token shown")
	}
	if strings.Contains(s.want(o, "GET", "/settings", nil, 200), token) {
		t.Fatal("the token is shown again")
	}
	ctx := context.Background()
	u, _ := s.st.UserByName(ctx, o)
	v, _ := s.st.UserByName(ctx, other)
	list, err := s.st.Tokens(ctx, u.ID)
	if err != nil || len(list) != 1 || !list[0].ReadOnly || list[0].Koshes != o+"/vault" {
		t.Fatalf("%+v %v", list, err)
	}
	if _, err := s.st.RemoveToken(ctx, list[0].ID, v.ID); err != store.ErrNotFound {
		t.Fatalf("someone else revoked the token: %v", err)
	}
	s.want(other, "POST", "/settings/tokens/remove", url.Values{"id": {list[0].ID.String()}}, 404)

	if _, err := s.st.RelinkUser(ctx, o, issuer, "relinked-"+o); err != nil {
		t.Fatal(err)
	}
	keys, _ := s.st.SSHKeys(ctx, u.ID)
	list, _ = s.st.Tokens(ctx, u.ID)
	if len(keys)+len(list) != 0 {
		t.Fatal("credentials survived a relink")
	}
}
