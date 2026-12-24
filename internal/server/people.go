package server

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/store"
)

type person struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	Role       string     `json:"role"`
	Ready      bool       `json:"ready"` // has set a password and TOTP
	LastActive *time.Time `json:"lastActive"`
}

func (s *Server) people(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	out := []person{}
	for _, p := range s.Store.Get().People {
		x := person{p.ID, p.Name, p.Email, p.Role, p.Password != "", nil}
		if !p.LastActive.IsZero() {
			x.LastActive = &p.LastActive
		}
		out = append(out, x)
	}
	reply(w, 200, out)
}

const linkLife = 72 * time.Hour

func (s *Server) link(p *store.Person) string {
	t := auth.Token()
	p.Setup, p.SetupUntil = auth.Digest(t), s.Now().UTC().Add(linkLife)
	return SetupLink(s.PublicURL.String(), t)
}

func (s *Server) addPerson(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct{ Name, Email, Role string }
	if !read(w, r, &in) {
		return
	}
	var id, link string
	s.edit(w, func(d *store.Data) string {
		p, msg := newPerson(d, in.Name, in.Email, in.Role)
		if msg != "" {
			return msg
		}
		link = s.link(&p)
		id = p.ID
		d.People = append(d.People, p)
		return ""
	}, func() { reply(w, http.StatusCreated, map[string]string{"id": id, "setupLink": link}) })
}

// edit changes the data unless f returns a reason not to.
func (s *Server) edit(w http.ResponseWriter, f func(*store.Data) string, done func()) {
	msg := ""
	err := s.Store.Update(func(d *store.Data) error {
		if msg = f(d); msg != "" {
			return errors.New(msg)
		}
		return nil
	})
	switch {
	case msg != "":
		problem(w, http.StatusUnprocessableEntity, "%s", msg)
	case err != nil:
		fail(w, err)
	default:
		done()
	}
}

const gone = "That person no longer exists."

func (s *Server) onPerson(w http.ResponseWriter, r *http.Request, f func(*store.Data, *store.Person) string, done func()) {
	s.edit(w, func(d *store.Data) string {
		i := slices.IndexFunc(d.People, func(p store.Person) bool { return p.ID == r.PathValue("id") })
		if i < 0 {
			return gone
		}
		if msg := f(d, &d.People[i]); msg != "" {
			return msg
		}
		if !slices.ContainsFunc(d.People, func(p store.Person) bool { return p.Role == store.Admin && p.Password != "" }) {
			return "At least one admin who can sign in has to stay."
		}
		return ""
	}, done)
}

func none(w http.ResponseWriter) func() { return func() { w.WriteHeader(http.StatusNoContent) } }

func (s *Server) changePerson(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct{ Role string }
	if !read(w, r, &in) {
		return
	}
	s.onPerson(w, r, func(_ *store.Data, p *store.Person) string {
		if rank[in.Role] == 0 {
			return "Choose a role."
		}
		p.Role = in.Role
		return ""
	}, none(w))
}

// resetPerson makes a new setup link. The old password and TOTP stop working
// when the person uses it.
func (s *Server) resetPerson(w http.ResponseWriter, r *http.Request, _ store.Person) {
	link := ""
	s.onPerson(w, r, func(_ *store.Data, p *store.Person) string { link = s.link(p); return "" },
		func() { reply(w, 200, map[string]string{"setupLink": link}) })
}

func (s *Server) removePerson(w http.ResponseWriter, r *http.Request, _ store.Person) {
	s.onPerson(w, r, func(d *store.Data, p *store.Person) string {
		id := p.ID
		d.People = slices.DeleteFunc(d.People, func(x store.Person) bool { return x.ID == id })
		dropSessions(d, id)
		return ""
	}, none(w))
}

func (s *Server) settings(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	d := s.Store.Get()
	reply(w, 200, map[string]any{
		"idleMinutes": d.IdleMinutes,
		"sso": map[string]any{
			"on": d.SSO.On, "issuer": d.SSO.Issuer, "clientId": d.SSO.ClientID, "hasSecret": d.SSO.Secret != "",
			"redirect": s.callback(),
		},
		"canRestart": s.RestartSocket != "",
	})
}

func (s *Server) setIdle(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct{ Minutes int }
	if !read(w, r, &in) {
		return
	}
	s.edit(w, func(d *store.Data) string {
		if in.Minutes < 5 || in.Minutes > 24*60 {
			return "Choose between 5 minutes and 24 hours."
		}
		d.IdleMinutes = in.Minutes
		return ""
	}, none(w))
}

func (s *Server) setSSO(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct {
		On                       bool
		Issuer, ClientID, Secret string
	}
	if !read(w, r, &in) {
		return
	}
	in.Issuer, in.ClientID = strings.TrimSpace(in.Issuer), strings.TrimSpace(in.ClientID)
	old := s.Store.Get().SSO
	if in.Secret == "" && in.Issuer == old.Issuer {
		in.Secret = old.Secret // never sent to a provider it was not made for
	}
	next := store.SSO{On: in.On, Issuer: in.Issuer, ClientID: in.ClientID, Secret: in.Secret}
	if in.On {
		u, err := url.Parse(in.Issuer)
		if err != nil || u.Scheme != "https" || u.Host == "" || in.ClientID == "" {
			problem(w, http.StatusUnprocessableEntity, "Enter the provider address, starting with https://, and the client ID.")
			return
		}
		if _, _, err := s.provider(r.Context(), next); err != nil {
			problem(w, http.StatusUnprocessableEntity, "The provider did not answer as expected: %s", err)
			return
		}
	}
	s.edit(w, func(d *store.Data) string { d.SSO = next; return "" }, none(w))
}
