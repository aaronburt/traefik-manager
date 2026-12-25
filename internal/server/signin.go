package server

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/store"
)

func (s *Server) signInOptions(w http.ResponseWriter, _ *http.Request) {
	d := s.Store.Get()
	on := []map[string]string{}
	for _, p := range s.Plugins {
		if c := d.Plugins[p.ID]; c.On {
			on = append(on, map[string]string{"id": p.ID, "button": c.Button})
		}
	}
	reply(w, 200, map[string]any{"plugins": on, "needsFirstAdmin": len(d.People) == 0})
}

const wrong = "That username or password is not right."

// Failures allowed in 15 minutes: per account from one address, per address,
// and per account from anywhere.
const perPair, perIP, perAccount = 5, 30, 50

func (s *Server) blocked(w http.ResponseWriter, account, ip string) bool {
	for _, d := range []time.Duration{s.limit.Blocked("pair "+account+" "+ip, perPair), s.limit.Blocked("ip "+ip, perIP), s.limit.Blocked("account "+account, perAccount)} {
		if d > 0 {
			w.Header().Set("Retry-After", "900")
			problem(w, http.StatusTooManyRequests, "Too many attempts. Try again in %d minutes.", int(d.Minutes())+1)
			return true
		}
	}
	return false
}

func (s *Server) failed(account, ip string) {
	s.limit.Fail("pair "+account+" "+ip, "ip "+ip, "account "+account)
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	var in struct{ User, Password string }
	if !read(w, r, &in) {
		return
	}
	user, ip := strings.ToLower(strings.TrimSpace(in.User)), s.ip(r)
	if len(user) > 254 {
		problem(w, http.StatusUnauthorized, wrong)
		return
	}
	if s.blocked(w, user, ip) {
		return
	}
	d := s.Store.Get()
	i := slices.IndexFunc(d.People, func(p store.Person) bool {
		return strings.EqualFold(p.Email, user) || strings.EqualFold(p.Name, user)
	})
	var p store.Person
	if i >= 0 {
		p = d.People[i]
	}
	if !auth.Verify(p.Password, in.Password) {
		s.failed(user, ip)
		problem(w, http.StatusUnauthorized, wrong)
		return
	}
	t := auth.Token()
	s.mu.Lock()
	for k, h := range s.halfs {
		if s.Now().After(h.until) {
			delete(s.halfs, k)
		}
	}
	s.halfs[auth.Digest(t)] = &half{person: p.ID, until: s.Now().Add(5 * time.Minute)}
	s.mu.Unlock()
	reply(w, 200, map[string]string{"next": "code", "token": t})
}

func (s *Server) signInCode(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Code string }
	if !read(w, r, &in) {
		return
	}
	key, ip := auth.Digest(in.Token), s.ip(r)
	s.mu.Lock()
	h := s.halfs[key]
	if h != nil {
		h.tries++
		if h.tries > 5 || s.Now().After(h.until) {
			delete(s.halfs, key)
			h = nil
		}
	}
	s.mu.Unlock()
	if h == nil {
		problem(w, http.StatusUnauthorized, "Enter your password again.")
		return
	}
	if s.blocked(w, h.person, ip) {
		return
	}
	bad := errors.New("bad code")
	err := s.Store.Update(func(d *store.Data) error {
		for i := range d.People {
			if p := &d.People[i]; p.ID == h.person {
				step, ok := auth.CheckTOTP(p.TOTP, in.Code, p.TOTPStep, s.Now())
				if ok {
					p.TOTPStep = step
					return nil
				}
			}
		}
		return bad
	})
	if errors.Is(err, bad) {
		s.failed(h.person, ip)
		problem(w, http.StatusUnauthorized, "That code is not right. Wait for the next one and try again.")
		return
	}
	s.mu.Lock()
	delete(s.halfs, key)
	s.mu.Unlock()
	if err == nil {
		err = s.start(w, h.person)
	}
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]string{"next": "done"})
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.cookieName()); err == nil {
		_ = s.Store.Update(func(d *store.Data) error { delete(d.Sessions, auth.Digest(c.Value)); return nil })
	}
	http.SetCookie(w, s.cookie(s.cookieName(), "", -1, http.SameSiteLaxMode))
	w.WriteHeader(http.StatusNoContent)
}

// FirstSetup returns the link for creating the first admin, or "" when
// somebody already has an account.
func (s *Server) FirstSetup() string {
	if len(s.Store.Get().People) > 0 {
		return ""
	}
	t := auth.Token()
	s.mu.Lock()
	s.first = auth.Digest(t)
	s.mu.Unlock()
	return SetupLink(s.PublicURL.String(), t)
}

// SetupLink is the page where a person sets a password and TOTP. The token
// sits after the #, so it never reaches a server log.
func SetupLink(base, token string) string {
	return strings.TrimSuffix(base, "/") + "/#setup-" + token
}

// find returns the person a setup token belongs to. A blank person means the
// first admin.
func (s *Server) find(d *store.Data, token string) (int, bool) {
	key := auth.Digest(token)
	s.mu.Lock()
	first := s.first
	s.mu.Unlock()
	if len(d.People) == 0 && first != "" && key == first {
		return -1, true
	}
	i := slices.IndexFunc(d.People, func(p store.Person) bool { return p.Setup == key && s.Now().Before(p.SetupUntil) })
	return i, i >= 0
}

const badLink = "This setup link has expired or was already used. Ask an admin for a new one."

func (s *Server) setupStart(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if !read(w, r, &in) {
		return
	}
	d := s.Store.Get()
	i, ok := s.find(d, in.Token)
	if !ok {
		problem(w, http.StatusNotFound, badLink)
		return
	}
	out := map[string]any{"first": i < 0}
	account := "admin"
	if i >= 0 {
		account = d.People[i].Email
		out["name"], out["email"] = d.People[i].Name, account
	}
	secret := auth.NewTOTP()
	link := auth.TOTPLink(secret, account)
	img, err := qr.Encode(link, qr.M)
	if err != nil {
		fail(w, err)
		return
	}
	s.mu.Lock()
	s.totp[auth.Digest(in.Token)] = secret
	s.mu.Unlock()
	out["secret"], out["link"] = secret, link
	out["qr"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(img.PNG())
	reply(w, 200, out)
}

func (s *Server) setupFinish(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Name, Email, Password, Code string }
	if !read(w, r, &in) {
		return
	}
	if len([]rune(in.Password)) < 12 || len(in.Password) > 1024 {
		problem(w, http.StatusUnprocessableEntity, "Use a password of at least 12 characters.")
		return
	}
	key := auth.Digest(in.Token)
	s.mu.Lock()
	secret := s.totp[key]
	s.mu.Unlock()
	step, ok := auth.CheckTOTP(secret, in.Code, 0, s.Now())
	if !ok {
		problem(w, http.StatusUnprocessableEntity, "That code is not right. Wait for the next one and try again.")
		return
	}
	hash, id, refused := auth.Hash(in.Password), auth.Token()[:12], ""
	err := s.Store.Update(func(d *store.Data) error {
		i, ok := s.find(d, in.Token)
		if !ok {
			refused = badLink
			return errors.New(refused)
		}
		if i < 0 {
			p, msg := newPerson(d, in.Name, in.Email, store.Admin)
			if msg != "" {
				refused = msg
				return errors.New(msg)
			}
			d.People = append(d.People, p)
			i = 0
		} else {
			id = d.People[i].ID
		}
		p := &d.People[i]
		p.ID, p.Password, p.TOTP, p.TOTPStep, p.Setup, p.SetupUntil = id, hash, secret, step, "", time.Time{}
		dropSessions(d, id)
		return nil
	})
	if refused != "" {
		problem(w, http.StatusUnprocessableEntity, "%s", refused)
		return
	}
	s.mu.Lock()
	delete(s.totp, key)
	s.mu.Unlock()
	if err == nil {
		err = s.start(w, id)
	}
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]string{"next": "done"})
}

func dropSessions(d *store.Data, id string) {
	for k, x := range d.Sessions {
		if x.Person == id {
			delete(d.Sessions, k)
		}
	}
}

func newPerson(d *store.Data, name, email, role string) (store.Person, string) {
	name, email = strings.TrimSpace(name), strings.ToLower(strings.TrimSpace(email))
	a, err := mail.ParseAddress(email)
	switch {
	case name == "" || len(name) > 100:
		return store.Person{}, "Enter a name."
	case err != nil || a.Address != email:
		return store.Person{}, "Enter a valid email address."
	case rank[role] == 0:
		return store.Person{}, "Choose a role."
	}
	for _, p := range d.People {
		// Both work for signing in, so neither can match someone else's.
		for _, x := range []string{p.Name, p.Email} {
			if strings.EqualFold(x, name) || strings.EqualFold(x, email) {
				return store.Person{}, "Someone already has that name or email."
			}
		}
	}
	return store.Person{ID: auth.Token()[:12], Name: name, Email: email, Role: role}, ""
}

func (s *Server) me(w http.ResponseWriter, _ *http.Request, p store.Person) {
	reply(w, 200, map[string]string{"id": p.ID, "name": p.Name, "email": p.Email, "role": p.Role})
}
