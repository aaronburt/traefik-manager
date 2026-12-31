package server

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/signins"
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
	_, passkeys := s.passkeys()
	passkeys = passkeys && slices.ContainsFunc(d.People, func(p store.Person) bool { return len(p.Passkeys) > 0 })
	reply(w, 200, map[string]any{"plugins": on, "passkeys": passkeys, "needsFirstAdmin": len(d.People) == 0})
}

const wrong = "That username or password is not right."

const perAccount = 50

const (
	wrongPassword = "password"
	wrongCode     = "code"
	wrongPasskey  = "passkey"
	wrongPairing  = "pairing"
	noAccount     = "account"
	stopped       = "blocked"
)

func network(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if a = a.Unmap().WithZone(""); a.Is4() {
		return a.String()
	}
	p, _ := a.Prefix(64)
	return p.String()
}

func (s *Server) missed(ip, name, person, why string) {
	s.SignIns.Add(signins.Attempt{Address: ip, Name: short(name, 100), Known: person != "", Why: why}, s.Now(), s.Store.Get().Rules().KeepDays > 0)
}

func (s *Server) take(w http.ResponseWriter, rules store.SignInRules, limits ...auth.Limit) (func(), bool) {
	undo, wait := s.limit.Take(time.Duration(rules.WaitMinutes)*time.Minute, limits...)
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		n, unit := int((wait+time.Minute-1)/time.Minute), "minutes"
		if n == 1 {
			unit = "minute"
		}
		problem(w, http.StatusTooManyRequests, "Too many attempts. Try again in %d %s.", n, unit)
	}
	return undo, wait == 0
}

func (s *Server) takeFrom(w http.ResponseWriter, what, ip string) (func(), bool) {
	r := s.Store.Get().Rules()
	undo, ok := s.take(w, r, auth.Limit{Key: what + " " + network(ip), Max: 6 * r.Tries})
	if !ok {
		s.missed(ip, "", "", stopped)
	}
	return undo, ok
}

func (s *Server) guesses(r *http.Request, d *store.Data, person, account, ip string, always bool) []auth.Limit {
	rules := d.Rules()
	if key := s.browser(r, d, person); key != "" {
		return []auth.Limit{{Key: "browser " + key, Max: rules.Tries}}
	}
	from := network(ip)
	out := []auth.Limit{{Key: "pair " + from + " " + account, Max: rules.Tries}, {Key: "ip " + from, Max: 6 * rules.Tries}}
	if always || rules.LimitPerson {
		out = append(out, auth.Limit{Key: "account " + account, Max: perAccount})
	}
	return out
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
	d := s.Store.Get()
	i := slices.IndexFunc(d.People, func(p store.Person) bool {
		return strings.EqualFold(p.Email, user) || strings.EqualFold(p.Name, user)
	})
	var p store.Person
	if i >= 0 {
		p = d.People[i]
	}
	undo, ok := s.take(w, d.Rules(), s.guesses(r, d, p.ID, user, ip, false)...)
	if !ok {
		s.missed(ip, user, p.ID, stopped)
		return
	}
	if !auth.Verify(p.Password, in.Password) {
		s.missed(ip, user, p.ID, wrongPassword)
		problem(w, http.StatusUnauthorized, wrong)
		return
	}
	undo()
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
	var in struct{ Token, Code, Device string }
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
	d := s.Store.Get()
	email := ""
	if i := slices.IndexFunc(d.People, func(p store.Person) bool { return p.ID == h.person }); i >= 0 {
		email = d.People[i].Email
	}
	undo, ok := s.take(w, d.Rules(), s.guesses(r, d, h.person, h.person, ip, true)...)
	if !ok {
		s.missed(ip, email, h.person, stopped)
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
		s.missed(ip, email, h.person, wrongCode)
		problem(w, http.StatusUnauthorized, "That code is not right. Wait for the next one and try again.")
		return
	}
	undo()
	if b := s.browser(r, d, h.person); b != "" {
		s.limit.Clear("browser " + b)
	}
	s.mu.Lock()
	delete(s.halfs, key)
	s.mu.Unlock()
	if err != nil {
		fail(w, err)
		return
	}
	s.signedIn(w, r, h.person, in.Device)
}

func (s *Server) signedIn(w http.ResponseWriter, r *http.Request, person, device string) {
	out := map[string]string{"next": "done"}
	var err error
	if device != "" {
		out["token"], err = s.addDevice(person, device)
	} else {
		err = s.start(w, r, person)
	}
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, out)
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	if t, ok := bearer(r); ok {
		_ = s.Store.Update(func(d *store.Data) error { delete(d.Devices, auth.Digest(t)); return nil })
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if c, err := r.Cookie(s.cookieName()); err == nil {
		_ = s.Store.Update(func(d *store.Data) error { delete(d.Sessions, auth.Digest(c.Value)); return nil })
	}
	s.dropCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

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

func SetupLink(base, token string) string {
	return strings.TrimSuffix(base, "/") + "/#setup-" + token
}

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
	var in struct{ Token, Name, Email, Password, Code, Device string }
	if !read(w, r, &in) {
		return
	}
	if !allowed(in.Password) {
		problem(w, http.StatusUnprocessableEntity, badPassword)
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
		p.Passkeys = nil
		d.DropSessions(id, "")
		return nil
	})
	if refused != "" {
		problem(w, http.StatusUnprocessableEntity, "%s", refused)
		return
	}
	s.mu.Lock()
	delete(s.totp, key)
	s.mu.Unlock()
	if err != nil {
		fail(w, err)
		return
	}
	s.signedIn(w, r, id, in.Device)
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
