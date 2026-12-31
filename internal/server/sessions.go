package server

import (
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/aaronburt/traefik-manager/internal/alerts"
	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/signins"
	"github.com/aaronburt/traefik-manager/internal/store"
)

const (
	browserLife = 90 * 24 * time.Hour
	maxBrowsers = 20
	shortID     = 16
)

func (s *Server) browserCookie() string {
	if s.PublicURL.Scheme == "https" {
		return "__Host-browser"
	}
	return "browser"
}

func (s *Server) browser(r *http.Request, d *store.Data, person string) string {
	c, err := r.Cookie(s.browserCookie())
	if err != nil || person == "" || !d.Rules().Remember {
		return ""
	}
	key := auth.Digest(c.Value)
	if x, ok := d.Browsers[key]; !ok || x.Person != person || s.Now().Sub(x.Used) > browserLife {
		return ""
	}
	return key
}

func (s *Server) remember(r *http.Request, d *store.Data, person string) string {
	if !d.Rules().Remember {
		return ""
	}
	now, token := s.Now().UTC(), auth.Token()
	if c, err := r.Cookie(s.browserCookie()); err == nil {
		if s.browser(r, d, person) != "" {
			token = c.Value
		} else {
			delete(d.Browsers, auth.Digest(c.Value))
		}
	}
	d.Browsers[auth.Digest(token)] = store.Browser{Person: person, Used: now}
	var mine []string
	for k, x := range d.Browsers {
		if now.Sub(x.Used) > browserLife {
			delete(d.Browsers, k)
		} else if x.Person == person {
			mine = append(mine, k)
		}
	}
	slices.SortFunc(mine, func(a, b string) int { return d.Browsers[b].Used.Compare(d.Browsers[a].Used) })
	for _, k := range mine[min(len(mine), maxBrowsers):] {
		delete(d.Browsers, k)
	}
	return token
}

func (s *Server) current(r *http.Request) string {
	if t, ok := bearer(r); ok {
		return auth.Digest(t)
	}
	if c, err := r.Cookie(s.cookieName()); err == nil {
		return auth.Digest(c.Value)
	}
	return ""
}

type sessionInfo struct {
	ID      string    `json:"id"`
	Agent   string    `json:"agent"`
	Address string    `json:"address"`
	Created time.Time `json:"created"`
	Seen    time.Time `json:"seen"`
	Current bool      `json:"current"`
}

func (s *Server) sessions(w http.ResponseWriter, r *http.Request, p store.Person) {
	d, now, mine, phones := s.Store.Get(), s.Now().UTC(), s.current(r), 0
	out := []sessionInfo{}
	for k, x := range d.Sessions {
		if x.Person == p.ID && !expired(d, x, now) {
			out = append(out, sessionInfo{k[:shortID], x.Agent, x.Address, x.Created, x.Seen, k == mine})
		}
	}
	for _, x := range d.Devices {
		if x.Person == p.ID && !unused(x, now) {
			phones++
		}
	}
	slices.SortFunc(out, func(a, b sessionInfo) int {
		if a.Current != b.Current {
			if a.Current {
				return -1
			}
			return 1
		}
		return b.Seen.Compare(a.Seen)
	})
	reply(w, 200, map[string]any{"sessions": out, "phones": phones, "password": p.Password != ""})
}

func (s *Server) endSession(w http.ResponseWriter, r *http.Request, p store.Person) {
	mine, here := s.current(r), false
	s.edit(w, func(d *store.Data) string {
		for k, x := range d.Sessions {
			if x.Person == p.ID && k[:shortID] == r.PathValue("id") {
				delete(d.Sessions, k)
				delete(d.Browsers, x.Browser)
				here = k == mine
				return ""
			}
		}
		return "That browser was already signed out."
	}, func() {
		if here {
			s.dropCookie(w)
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func (s *Server) dropCookie(w http.ResponseWriter) {
	http.SetCookie(w, s.cookie(s.cookieName(), "", -1, http.SameSiteLaxMode))
}

func (s *Server) endSessions(w http.ResponseWriter, r *http.Request, p store.Person) {
	var in struct{ Here, Phones bool }
	if !read(w, r, &in) {
		return
	}
	keep := s.current(r)
	if in.Here {
		keep = ""
	}
	s.edit(w, func(d *store.Data) string {
		d.DropBrowsers(p.ID, keep)
		if in.Phones {
			d.DropDevices(p.ID, keep)
		}
		return ""
	}, func() {
		if in.Here {
			s.dropCookie(w)
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

const (
	shortest    = 12
	badPassword = "Use a password of at least 12 characters."
)

func allowed(password string) bool {
	return len([]rune(password)) >= shortest && len(password) <= 1024
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, p store.Person) {
	var in struct {
		Current, Password string
		Phones            bool
	}
	if _, ok := bearer(r); ok {
		problem(w, http.StatusForbidden, "Change your password from the web panel.")
		return
	}
	if !read(w, r, &in) {
		return
	}
	if !allowed(in.Password) {
		problem(w, http.StatusUnprocessableEntity, badPassword)
		return
	}
	rules := s.Store.Get().Rules()
	undo, ok := s.take(w, rules, auth.Limit{Key: "change " + p.ID, Max: rules.Tries})
	if !ok {
		s.missed(s.ip(r), p.Email, p.ID, stopped)
		return
	}
	if !auth.Verify(p.Password, in.Current) {
		s.missed(s.ip(r), p.Email, p.ID, wrongPassword)
		problem(w, http.StatusUnprocessableEntity, "Your current password is not right.")
		return
	}
	undo()
	hash, keep := auth.Hash(in.Password), s.current(r)
	s.edit(w, func(d *store.Data) string {
		i := slices.IndexFunc(d.People, func(x store.Person) bool { return x.ID == p.ID })
		if i < 0 {
			return gone
		}
		if d.People[i].Password != p.Password {
			return "Your password was just changed somewhere else."
		}
		d.People[i].Password = hash
		d.DropBrowsers(p.ID, keep)
		if in.Phones {
			d.DropDevices(p.ID, keep)
		}
		return ""
	}, func() {
		s.mu.Lock()
		for k, h := range s.halfs {
			if h.person == p.ID {
				delete(s.halfs, k)
			}
		}
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
}

func (s *Server) setSignIn(w http.ResponseWriter, r *http.Request, _ store.Person) {
	in := s.Store.Get().Rules()
	if !read(w, r, &in) {
		return
	}
	why := ""
	switch {
	case in.Tries < 3 || in.Tries > 20:
		why = "Choose between 3 and 20 tries."
	case in.WaitMinutes < 1 || in.WaitMinutes > int(auth.LongestWait.Minutes()):
		why = "Choose between 1 and 60 minutes."
	case in.KeepDays < 0 || in.KeepDays > 90:
		why = "Choose up to 90 days."
	case in.AlertAfter != 0 && (in.AlertAfter < 5 || in.AlertAfter > 1000):
		why = "Choose between 5 and 1000 failed sign-ins."
	}
	if why != "" {
		problem(w, http.StatusUnprocessableEntity, "%s", why)
		return
	}
	s.edit(w, func(d *store.Data) string {
		d.SignIn = &in
		if !in.Remember {
			clear(d.Browsers)
		}
		return ""
	}, func() {
		if in.KeepDays == 0 {
			s.SignIns.Clear()
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func (s *Server) listSignIns(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	reply(w, 200, s.SignIns.List(s.Now(), s.Store.Get().Rules().KeepDays))
}

func (s *Server) clearSignIns(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	s.SignIns.Clear()
	w.WriteHeader(http.StatusNoContent)
}

const signInsKey = "sign-ins"

func (s *Server) signInProblems(out *alerts.Look) {
	if out.Known == nil {
		out.Known = map[string]bool{}
	}
	out.Known[signInsKey] = true
	n, addresses, busiest := s.SignIns.Recent(s.Now())
	if most := s.Store.Get().Rules().AlertAfter; most == 0 || n < most {
		return
	}
	text := fmt.Sprintf("%d in the last %d minutes, all from %s.", n, int(signins.Window.Minutes()), busiest)
	if addresses > 1 {
		text = fmt.Sprintf("%d in the last %d minutes, from %d addresses. Most came from %s.", n, int(signins.Window.Minutes()), addresses, busiest)
	}
	out.Problems = append(out.Problems, alerts.Problem{Key: signInsKey, Level: alerts.Warning, Title: "Many failed sign-ins to the panel", Text: text, Fixed: "Failed sign-ins to the panel have slowed down"})
}

type addressInfo struct {
	Yours   string `json:"yours"`
	Problem string `json:"problem,omitempty"`
}

var dockerNetworks = netip.MustParsePrefix("172.16.0.0/12")

func (s *Server) address(r *http.Request) addressInfo {
	out := addressInfo{Yours: s.ip(r)}
	a, err := netip.ParseAddr(out.Yours)
	if err != nil {
		return out
	}
	a = a.Unmap()
	peer, _ := netip.ParseAddrPort(r.RemoteAddr)
	trusted := slices.ContainsFunc(s.Trusted, func(p netip.Prefix) bool { return p.Contains(peer.Addr().Unmap()) })
	behind, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("Cf-Connecting-Ip")))
	switch {
	case !trusted && r.Header.Get("X-Forwarded-For") != "":
		out.Problem = "untrusted"
	case err == nil && behind.Unmap() != a:
		out.Problem = "proxy"
	case dockerNetworks.Contains(a) && a.As4()[3] == 1:
		out.Problem = "docker"
	}
	return out
}
