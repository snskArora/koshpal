package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/snskArora/koshpal/internal/auth"
	"github.com/snskArora/koshpal/internal/store"
	"github.com/snskArora/koshpal/internal/store/db"
)

const maxTokenDays = 90

// fresh asks for credentials again when the last time is too long ago. Every page behind it has its form
// at the same address, so the person lands on the form after signing in.
func fresh(next http.HandlerFunc) http.HandlerFunc {
	return signedIn(func(w http.ResponseWriter, r *http.Request) {
		if !user(r).Fresh() {
			http.Redirect(w, r, "/login?fresh=1&return_to="+url.QueryEscape(r.URL.Path), http.StatusSeeOther)
			return
		}
		next(w, r)
	})
}

func (h koshes) account(w http.ResponseWriter, r *http.Request) {
	keys, err := h.store.SSHKeys(r.Context(), user(r).ID)
	if err != nil {
		broken(w, r, "list keys", err)
		return
	}
	tokens, err := h.store.Tokens(r.Context(), user(r).ID)
	if err != nil {
		broken(w, r, "list tokens", err)
		return
	}
	render(w, r, http.StatusOK, accountPage(user(r), keys, tokens))
}

type keyForm struct {
	Title, Key, Problem string
	Write               bool
}

func (h koshes) keyForm(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusOK, keyPage(user(r), keyForm{Write: true}))
}

func (h koshes) addKey(w http.ResponseWriter, r *http.Request) {
	f := keyForm{Title: strings.TrimSpace(r.PostFormValue("title")), Key: r.PostFormValue("key"), Write: r.PostFormValue("access") == "write"}
	k, err := auth.ParsePublicKey(f.Key)
	if err == nil {
		if f.Title == "" {
			f.Title = k.Comment
		}
		err = checkTitle(f.Title)
	}
	if err == nil {
		err = h.store.AddSSHKey(r.Context(), db.AddSSHKeyParams{UserID: user(r).ID, Title: f.Title, PublicKey: k.Line, Fingerprint: k.Fingerprint, ReadOnly: !f.Write})
	}
	if errors.Is(err, auth.ErrKeyInvalid) || errors.Is(err, errTitle) || errors.Is(err, store.ErrKeyInUse) {
		f.Problem = err.Error()
		render(w, r, http.StatusUnprocessableEntity, keyPage(user(r), f))
		return
	}
	if err != nil {
		broken(w, r, "add key", err)
		return
	}
	h.audit(r.Context(), user(r), "key.add", f.Title, k.Fingerprint+" "+accessName(!f.Write))
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

var errTitle = errors.New("give it a title of at most 100 characters")

func checkTitle(t string) error {
	if n := len([]rune(t)); n == 0 || n > 100 {
		return errTitle
	}
	return nil
}

func accessName(readOnly bool) string {
	if readOnly {
		return "read-only"
	}
	return "read and write"
}

func (h koshes) removeCredential(action string, remove func(r *http.Request, id uuid.UUID) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PostFormValue("id"))
		if err != nil {
			notFound(w, r)
			return
		}
		title, err := remove(r, id)
		if errors.Is(err, store.ErrNotFound) {
			notFound(w, r)
			return
		}
		if err != nil {
			broken(w, r, action, err)
			return
		}
		h.audit(r.Context(), user(r), action, title, "")
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
	}
}

type tokenForm struct {
	Title, Problem string
	Days           int
	Write          bool
	Koshes         []store.KoshSummary
	Chosen         []uuid.UUID
}

func (h koshes) tokenForm(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.KoshesOfUser(r.Context(), user(r).ID)
	if err != nil {
		broken(w, r, "list koshes", err)
		return
	}
	render(w, r, http.StatusOK, tokenPage(user(r), tokenForm{Days: 30, Koshes: list}))
}

func (h koshes) addToken(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.KoshesOfUser(r.Context(), user(r).ID)
	if err != nil {
		broken(w, r, "list koshes", err)
		return
	}
	f := tokenForm{Title: strings.TrimSpace(r.PostFormValue("title")), Write: r.PostFormValue("access") == "write", Koshes: list}
	f.Days, _ = strconv.Atoi(r.PostFormValue("days"))
	var names []string
	for _, k := range list {
		if slices.Contains(r.PostForm["kosh"], k.ID.String()) {
			f.Chosen = append(f.Chosen, k.ID)
			names = append(names, k.OwnerName+"/"+k.Name)
		}
	}
	switch {
	case checkTitle(f.Title) != nil:
		f.Problem = errTitle.Error()
	case f.Days < 1 || f.Days > maxTokenDays:
		f.Problem = "a token lasts 1 to 90 days"
	case len(f.Chosen) == 0 || len(f.Chosen) != len(r.PostForm["kosh"]):
		f.Problem = "choose at least one of your koshes"
	}
	if f.Problem != "" {
		render(w, r, http.StatusUnprocessableEntity, tokenPage(user(r), f))
		return
	}
	token, hash := auth.NewToken()
	if err := h.store.AddToken(r.Context(), store.NewToken{UserID: user(r).ID, Title: f.Title, Hash: hash, ReadOnly: !f.Write, Expires: time.Now().AddDate(0, 0, f.Days), Koshes: f.Chosen}); err != nil {
		broken(w, r, "add token", err)
		return
	}
	h.audit(r.Context(), user(r), "token.create", f.Title, accessName(!f.Write)+", "+strconv.Itoa(f.Days)+" days: "+strings.Join(names, ", "))
	render(w, r, http.StatusOK, tokenCreatedPage(user(r), token))
}

func siteAdmin(next http.HandlerFunc) http.HandlerFunc {
	return signedIn(func(w http.ResponseWriter, r *http.Request) {
		if !user(r).SiteAdmin {
			notFound(w, r)
			return
		}
		next(w, r)
	})
}

func (h koshes) adminList(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.AllKoshes(r.Context())
	if err != nil {
		broken(w, r, "list all koshes", err)
		return
	}
	render(w, r, http.StatusOK, adminPage(user(r), list))
}
