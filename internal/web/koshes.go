package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/snskArora/koshpal/internal/access"
	"github.com/snskArora/koshpal/internal/auth"
	"github.com/snskArora/koshpal/internal/directory"
	"github.com/snskArora/koshpal/internal/git"
	"github.com/snskArora/koshpal/internal/store"
	"github.com/snskArora/koshpal/internal/store/db"
)

type koshes struct {
	store  *store.Store
	repos  *git.Repos
	people *directory.Client
	issuer string
}

func (h koshes) routes(r chi.Router) {
	r.Get("/", h.home)
	r.Get("/new", signedIn(h.newForm))
	r.Post("/new", signedIn(h.create))
	r.Get("/{owner}", h.owner)
	r.Get("/{owner}/{kosh}", h.with(access.ContentRead, h.show))
	r.Get("/{owner}/{kosh}/settings", h.with(access.Settings, h.settings))
	r.Post("/{owner}/{kosh}/settings", h.with(access.Settings, h.update))
	r.Post("/{owner}/{kosh}/members", h.with(access.Members, h.setMember))
	r.Post("/{owner}/{kosh}/members/remove", h.with(access.Members, h.removeMember))
	r.Post("/{owner}/{kosh}/delete", h.with(access.Delete, h.delete))
}

func viewer(r *http.Request) uuid.UUID {
	if u := user(r); u != nil {
		return u.ID
	}
	return uuid.Nil
}

func signedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if user(r) == nil {
			toLogin(w, r)
			return
		}
		next(w, r)
	}
}

func toLogin(w http.ResponseWriter, r *http.Request) {
	back := "/"
	if r.Method == http.MethodGet {
		back = r.URL.RequestURI()
	}
	http.Redirect(w, r, "/login?return_to="+url.QueryEscape(back), http.StatusSeeOther)
}

func notFound(w http.ResponseWriter, r *http.Request) {
	text := "There is nothing at this address."
	if user(r) == nil {
		text += " If it is a private kosh, sign in first."
	}
	Message(w, r, http.StatusNotFound, "Not found", text)
}

func broken(w http.ResponseWriter, r *http.Request, where string, err error) {
	slog.Error(where, "path", r.URL.Path, "err", err)
	Message(w, r, http.StatusInternalServerError, "Something went wrong", "koshpal could not finish this. Please try again.")
}

type koshHandler func(w http.ResponseWriter, r *http.Request, k store.Kosh)

// with loads the kosh and checks one permission. A kosh the viewer may not read looks like one that does not exist.
func (h koshes) with(p access.Permission, next koshHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		owner, name := chi.URLParam(r, "owner"), chi.URLParam(r, "kosh")
		k, err := h.store.Kosh(r.Context(), owner, name, viewer(r))
		if errors.Is(err, store.ErrNotFound) {
			notFound(w, r)
			return
		}
		if err != nil {
			broken(w, r, "load kosh", err)
			return
		}
		if !k.Can(p) {
			if user(r) == nil {
				toLogin(w, r)
				return
			}
			Message(w, r, http.StatusForbidden, "Not allowed", "Your role on this kosh does not include this.")
			return
		}
		if r.Method == http.MethodGet && (owner != k.OwnerName || name != k.Name) {
			rest := strings.TrimPrefix(r.URL.Path, "/"+owner+"/"+name)
			http.Redirect(w, r, koshPath(k.OwnerName, k.Name)+rest, http.StatusMovedPermanently)
			return
		}
		next(w, r, k)
	}
}

func koshPath(owner, name string) string { return "/" + owner + "/" + name }

func (h koshes) home(w http.ResponseWriter, r *http.Request) {
	var list []store.KoshSummary
	var err error
	if u := user(r); u != nil {
		list, err = h.store.KoshesOfUser(r.Context(), u.ID)
	} else {
		list, err = h.store.PublicKoshes(r.Context())
	}
	if err != nil {
		broken(w, r, "list koshes", err)
		return
	}
	render(w, r, http.StatusOK, homePage(user(r), list))
}

func (h koshes) owner(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "owner")
	o, err := h.store.UserByName(r.Context(), name)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w, r)
		return
	}
	if err != nil {
		broken(w, r, "load owner", err)
		return
	}
	if name != o.Name {
		http.Redirect(w, r, "/"+o.Name, http.StatusMovedPermanently)
		return
	}
	list, err := h.store.KoshesOfOwner(r.Context(), o.ID, viewer(r))
	if err != nil {
		broken(w, r, "list koshes", err)
		return
	}
	render(w, r, http.StatusOK, ownerPage(user(r), o.Name, o.DisplayName, list))
}

type newKosh struct {
	Name, Description, Problem string
	Public                     bool
}

func (h koshes) newForm(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusOK, newPage(user(r), newKosh{}))
}

func (h koshes) create(w http.ResponseWriter, r *http.Request) {
	u := user(r)
	f := newKosh{Name: strings.TrimSpace(r.PostFormValue("name")), Description: strings.TrimSpace(r.PostFormValue("description")), Public: r.PostFormValue("visibility") == "public"}
	var created uuid.UUID
	err := h.store.CreateKosh(r.Context(), db.CreateKoshParams{OwnerID: u.ID, Name: f.Name, Description: f.Description, Private: !f.Public}, func(id uuid.UUID) error {
		created = id
		return h.repos.Init(r.Context(), id, "main")
	})
	if err != nil && created != uuid.Nil {
		if rmErr := h.repos.Remove(created); rmErr != nil {
			slog.Error("remove the repository of a failed kosh", "id", created, "err", rmErr)
		}
	}
	if errors.Is(err, store.ErrKoshExists) || errors.Is(err, store.ErrKoshInvalid) {
		f.Problem = err.Error()
		render(w, r, http.StatusUnprocessableEntity, newPage(u, f))
		return
	}
	if err != nil {
		broken(w, r, "create kosh", err)
		return
	}
	h.audit(r.Context(), u, "kosh.create", u.Name+"/"+f.Name, visibility(!f.Public))
	http.Redirect(w, r, koshPath(u.Name, f.Name), http.StatusSeeOther)
}

func (h koshes) show(w http.ResponseWriter, r *http.Request, k store.Kosh) {
	render(w, r, http.StatusOK, koshPage(user(r), k))
}

func (h koshes) settings(w http.ResponseWriter, r *http.Request, k store.Kosh) {
	h.renderSettings(w, r, http.StatusOK, k, "")
}

func (h koshes) renderSettings(w http.ResponseWriter, r *http.Request, status int, k store.Kosh, problem string) {
	members, err := h.store.Members(r.Context(), k.ID)
	if err != nil {
		broken(w, r, "list members", err)
		return
	}
	render(w, r, status, settingsPage(user(r), k, members, problem))
}

func (h koshes) update(w http.ResponseWriter, r *http.Request, k store.Kosh) {
	v := r.PostFormValue("visibility")
	if v != "public" && v != "private" {
		h.renderSettings(w, r, http.StatusUnprocessableEntity, k, "choose public or private")
		return
	}
	err := h.store.UpdateKosh(r.Context(), k.ID, strings.TrimSpace(r.PostFormValue("description")), v == "private")
	if errors.Is(err, store.ErrKoshInvalid) {
		h.renderSettings(w, r, http.StatusUnprocessableEntity, k, err.Error())
		return
	}
	if err != nil {
		broken(w, r, "update kosh", err)
		return
	}
	h.audit(r.Context(), user(r), "kosh.update", k.OwnerName+"/"+k.Name, v)
	http.Redirect(w, r, koshPath(k.OwnerName, k.Name)+"/settings", http.StatusSeeOther)
}

var errNoAccess = errors.New("this person may not use koshpal")

// person turns a username into a user. With a directory it also finds people who never signed in.
func (h koshes) person(ctx context.Context, name string) (store.User, error) {
	if h.people == nil {
		u, err := h.store.UserByName(ctx, name)
		return store.User{ID: u.ID, Name: u.Name}, err
	}
	p, err := h.people.ByUsername(ctx, name)
	if err != nil {
		return store.User{}, err
	}
	if !p.Allowed {
		return store.User{}, errNoAccess
	}
	return h.store.EnsurePerson(ctx, h.issuer, p.Sub, p.Username)
}

func (h koshes) setMember(w http.ResponseWriter, r *http.Request, k store.Kosh) {
	role := access.Role(r.PostFormValue("role"))
	if !role.Valid() {
		h.renderSettings(w, r, http.StatusUnprocessableEntity, k, "choose a role")
		return
	}
	name := strings.TrimSpace(r.PostFormValue("username"))
	p, err := h.person(r.Context(), name)
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, directory.ErrUnknown):
		h.renderSettings(w, r, http.StatusUnprocessableEntity, k, "nobody is called "+name)
		return
	case errors.Is(err, directory.ErrUnavailable):
		slog.Error("find person", "err", err)
		h.renderSettings(w, r, http.StatusBadGateway, k, "the sign-in service could not be asked about this person, try again later")
		return
	case errors.Is(err, errNoAccess), errors.Is(err, store.ErrNameTaken), errors.Is(err, store.ErrNameReserved):
		h.renderSettings(w, r, http.StatusUnprocessableEntity, k, err.Error())
		return
	case err != nil:
		broken(w, r, "find person", err)
		return
	}
	if p.ID == k.OwnerID {
		h.renderSettings(w, r, http.StatusUnprocessableEntity, k, "the owner already has every permission")
		return
	}
	if err := h.store.SetMember(r.Context(), k.ID, p.ID, role); err != nil {
		broken(w, r, "set member", err)
		return
	}
	h.audit(r.Context(), user(r), "member.set", k.OwnerName+"/"+k.Name, p.Name+" "+string(role))
	http.Redirect(w, r, koshPath(k.OwnerName, k.Name)+"/settings", http.StatusSeeOther)
}

func (h koshes) removeMember(w http.ResponseWriter, r *http.Request, k store.Kosh) {
	id, err := uuid.Parse(r.PostFormValue("user"))
	if err == nil {
		err = h.store.RemoveMember(r.Context(), k.ID, id)
	} else {
		err = store.ErrNotFound
	}
	if errors.Is(err, store.ErrNotFound) {
		h.renderSettings(w, r, http.StatusUnprocessableEntity, k, "this person is not a member")
		return
	}
	if err != nil {
		broken(w, r, "remove member", err)
		return
	}
	h.audit(r.Context(), user(r), "member.remove", k.OwnerName+"/"+k.Name, id.String())
	to := koshPath(k.OwnerName, k.Name) + "/settings"
	if id == viewer(r) {
		to = "/"
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func (h koshes) delete(w http.ResponseWriter, r *http.Request, k store.Kosh) {
	if r.PostFormValue("confirm") != k.OwnerName+"/"+k.Name {
		h.renderSettings(w, r, http.StatusUnprocessableEntity, k, "type the full name to delete this kosh")
		return
	}
	if err := h.store.DeleteKosh(r.Context(), k.ID); err != nil {
		broken(w, r, "delete kosh", err)
		return
	}
	if err := h.repos.Remove(k.ID); err != nil {
		slog.Error("the kosh is gone but its repository is still on disk", "id", k.ID, "err", err)
	}
	h.audit(r.Context(), user(r), "kosh.delete", k.OwnerName+"/"+k.Name, "")
	http.Redirect(w, r, "/"+k.OwnerName, http.StatusSeeOther)
}

func (h koshes) audit(ctx context.Context, u *auth.User, action, target, detail string) {
	if err := h.store.Audit(context.WithoutCancel(ctx), store.Event{ActorID: u.ID, ActorName: u.Name, Action: action, Target: target, Detail: detail}); err != nil {
		slog.Error("audit", "action", action, "target", target, "actor", u.Name, "err", err)
	}
}

func visibility(private bool) string {
	if private {
		return "private"
	}
	return "public"
}
