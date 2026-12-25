// Package server is the manager's HTTP API.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/plugin"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/web"
)

// Server answers the API.
type Server struct {
	Config        *config.Manager
	Store         *store.Store
	PublicURL     *url.URL        // where people open the manager
	Trusted       []netip.Prefix  // proxies whose X-Forwarded-For is believed
	Plugins       []plugin.Plugin // named in the configuration, never added from the page
	StaticFile    string          // Traefik's main config file, for resolver names
	LogFile       string          // Traefik's log, for renewal errors
	RestartSocket string          // the restart helper; empty when it isn't set up
	Now           func() time.Time

	limit *auth.Limiter
	mu    sync.Mutex
	first string           // digest of the first admin's setup token
	halfs map[string]*half // sign-ins waiting for a code
	sso   map[string]ssoState
	totp  map[string]string // new TOTP secrets, by setup token digest
	again restartState

	streams  map[string]*stream
	done     chan struct{}
	stopping sync.Once
}

type half struct {
	person string
	tries  int
	until  time.Time
}

// problem is the error shape of the API.
func problem(w http.ResponseWriter, code int, f string, a ...any) {
	reply(w, code, map[string]string{"error": fmt.Sprintf(f, a...)})
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	var e *config.Error
	if errors.As(err, &e) {
		code := http.StatusUnprocessableEntity
		if e.Conflict {
			code = http.StatusConflict
		}
		reply(w, code, e)
		return
	}
	slog.Error("request failed", "error", err)
	problem(w, http.StatusInternalServerError, "Something went wrong. The manager's log has the details.")
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		problem(w, http.StatusBadRequest, "The request is not valid: %s", err)
		return false
	}
	if _, err := d.Token(); err != io.EOF {
		problem(w, http.StatusBadRequest, "The request has extra data after its JSON.")
		return false
	}
	return true
}

type handler func(w http.ResponseWriter, r *http.Request, p store.Person)

var rank = map[string]int{store.Viewer: 1, store.Editor: 2, store.Admin: 3}

// Handler builds the routes.
func (s *Server) Handler() http.Handler {
	s.limit = auth.NewLimiter()
	s.halfs, s.sso, s.totp = map[string]*half{}, map[string]ssoState{}, map[string]string{}
	s.streams, s.done = map[string]*stream{}, make(chan struct{})
	if s.Now == nil {
		s.Now = time.Now
	}
	mux := http.NewServeMux()
	open := func(p string, h http.HandlerFunc) { mux.HandleFunc(p, h) }
	as := func(role, p string, h handler) {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			who, ok := s.person(r)
			if !ok {
				problem(w, http.StatusUnauthorized, "Sign in first.")
				return
			}
			if rank[who.Role] < rank[role] {
				problem(w, http.StatusForbidden, "Your role can't do this.")
				return
			}
			h(w, r, who)
		})
	}

	open("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	open("GET /api/sign-in", s.signInOptions)
	open("POST /api/sign-in", s.signIn)
	open("POST /api/sign-in/code", s.signInCode)
	open("POST /api/sign-out", s.signOut)
	open("POST /api/setup/start", s.setupStart)
	open("POST /api/setup/finish", s.setupFinish)
	open("GET /auth/start/{id}", s.ssoStart)
	open("GET /auth/callback/{id}", s.ssoCallback)

	as(store.Viewer, "GET /api/me", s.me)
	as(store.Viewer, "GET /api/state", s.state)
	as(store.Viewer, "GET /api/events", s.events)
	as(store.Viewer, "POST /api/events/{id}/sync", s.syncEvents)
	as(store.Viewer, "GET /api/overview", s.overview)
	as(store.Viewer, "GET /api/notifications", s.notifications)
	as(store.Viewer, "GET /api/certificates", s.certificates)
	as(store.Viewer, "GET /api/config/{proto}/{kind}", s.list)
	as(store.Viewer, "GET /api/config/{proto}/{kind}/{name}", s.get)
	as(store.Viewer, "POST /api/test-address", s.testAddress)
	as(store.Viewer, "GET /api/changes", s.changes)

	as(store.Editor, "POST /api/config/{proto}/{kind}/{name}", s.save(true))
	as(store.Editor, "PUT /api/config/{proto}/{kind}/{name}", s.save(false))
	as(store.Editor, "DELETE /api/config/{proto}/{kind}/{name}", s.remove)
	as(store.Editor, "POST /api/certificates", s.upload)
	as(store.Editor, "DELETE /api/changes/{proto}/{kind}/{name}", s.discard)
	as(store.Editor, "POST /api/hash", s.hash)
	as(store.Editor, "POST /api/yaml", s.readYAML)
	as(store.Editor, "POST /api/apply", s.apply)
	as(store.Editor, "POST /api/applied/{id}/confirm", s.confirm)
	as(store.Editor, "POST /api/applied/{id}/undo", s.undo)

	as(store.Admin, "GET /api/people", s.people)
	as(store.Admin, "POST /api/people", s.addPerson)
	as(store.Admin, "PATCH /api/people/{id}", s.changePerson)
	as(store.Admin, "POST /api/people/{id}/reset", s.resetPerson)
	as(store.Admin, "DELETE /api/people/{id}", s.removePerson)
	as(store.Admin, "GET /api/settings", s.settings)
	as(store.Admin, "PUT /api/settings/idle", s.setIdle)
	as(store.Admin, "GET /api/plugins", s.listPlugins)
	as(store.Admin, "GET /api/plugins/{id}", s.getPlugin)
	as(store.Admin, "PUT /api/plugins/{id}", s.setPlugin)
	as(store.Admin, "POST /api/restart", s.restart)
	as(store.Admin, "GET /api/restart", s.restartStatus)

	pages := http.FileServerFS(web.Files)
	for _, f := range web.Names {
		mux.HandleFunc("GET /"+f, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
			w.Header().Set("Cache-Control", "no-cache")
			pages.ServeHTTP(w, r)
		})
	}

	cross := http.NewCrossOriginProtection()
	return cross.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	}))
}

// ip is the visitor's address. X-Forwarded-For counts only when it comes from
// a trusted proxy, since anyone can send that header.
func (s *Server) ip(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	trusted := func(h string) bool {
		a, err := netip.ParseAddr(h)
		return err == nil && slices.ContainsFunc(s.Trusted, func(p netip.Prefix) bool { return p.Contains(a.Unmap()) })
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && trusted(host); i-- {
		h := strings.TrimSpace(hops[i])
		if _, err := netip.ParseAddr(h); err != nil {
			break
		}
		host = h
	}
	return host
}

func (s *Server) cookieName() string {
	if s.PublicURL.Scheme == "https" {
		return "__Host-session"
	}
	return "session"
}

func (s *Server) cookie(name, value string, age int, same http.SameSite) *http.Cookie {
	return &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: age, HttpOnly: true, Secure: s.PublicURL.Scheme == "https", SameSite: same}
}

const longest = 24 * time.Hour // a session ends after this, however busy

func expired(d *store.Data, x store.Session, now time.Time) bool {
	return now.Sub(x.Seen) > time.Duration(d.IdleMinutes)*time.Minute || now.Sub(x.Created) > longest
}

// person finds who is signed in, and keeps the session alive.
func (s *Server) person(r *http.Request) (store.Person, bool) {
	c, err := r.Cookie(s.cookieName())
	if err != nil {
		return store.Person{}, false
	}
	key, now, d := auth.Digest(c.Value), s.Now().UTC(), s.Store.Get()
	x, ok := d.Sessions[key]
	if !ok || expired(d, x, now) {
		return store.Person{}, false
	}
	i := slices.IndexFunc(d.People, func(p store.Person) bool { return p.ID == x.Person })
	if i < 0 {
		return store.Person{}, false
	}
	// Pages poll in the background. Those requests say so, and don't count as activity.
	if now.Sub(x.Seen) > 30*time.Second && r.Header.Get("X-Background") == "" {
		_ = s.Store.Update(func(d *store.Data) error {
			if x, ok := d.Sessions[key]; ok {
				x.Seen = now
				d.Sessions[key] = x
			}
			for j := range d.People {
				if d.People[j].ID == x.Person {
					d.People[j].LastActive = now
				}
			}
			return nil
		})
	}
	return d.People[i], true
}

// start signs a person in.
func (s *Server) start(w http.ResponseWriter, id string) error {
	t, now := auth.Token(), s.Now().UTC()
	err := s.Store.Update(func(d *store.Data) error {
		for k, x := range d.Sessions {
			if expired(d, x, now) {
				delete(d.Sessions, k)
			}
		}
		d.Sessions[auth.Digest(t)] = store.Session{Person: id, Created: now, Seen: now}
		for i := range d.People {
			if d.People[i].ID == id {
				d.People[i].LastActive = now
			}
		}
		return nil
	})
	if err == nil {
		http.SetCookie(w, s.cookie(s.cookieName(), t, int(longest.Seconds()), http.SameSiteLaxMode))
	}
	return err
}

// detached lets work finish after the browser goes away, which happens when a
// change cuts the connection that asked for it.
func detached(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(r.Context()), d)
}
