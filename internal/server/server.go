package server

import (
	"bytes"
	"context"
	"crypto/sha256"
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

	"github.com/aaronburt/traefik-manager/internal/alerts"
	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/counts"
	"github.com/aaronburt/traefik-manager/internal/history"
	"github.com/aaronburt/traefik-manager/internal/plugin"
	"github.com/aaronburt/traefik-manager/internal/signins"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/visits"
	"github.com/aaronburt/traefik-manager/web"
)

type Server struct {
	Config        *config.Manager
	Store         *store.Store
	PublicURL     *url.URL
	Trusted       []netip.Prefix
	AppCert       []byte
	Plugins       []plugin.Plugin
	StaticFile    string
	LogFile       string
	RestartSocket string
	Counts        *counts.Recorder
	Visits        *visits.Recorder
	Backup        string
	Alerts        *alerts.Monitor
	SignIns       *signins.Recorder
	History       *history.Reader
	Now           func() time.Time

	limit *auth.Limiter
	mu    sync.Mutex
	first string
	halfs map[string]*half
	sso   map[string]ssoState
	totp  map[string]string
	pairs map[string]pairing

	ceremonies map[string]ceremony

	again restartState

	keeping sync.Mutex

	updates      bool
	updatesAsked time.Time

	answers map[[sha256.Size]byte]string

	streams  map[string]*stream
	done     chan struct{}
	stopping sync.Once
}

type half struct {
	person string
	tries  int
	until  time.Time
}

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

const maxSettings = 16 << 20

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	return readUpTo(w, r, v, 1<<20)
}

func readUpTo(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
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

var rank = map[string]int{store.Viewer: 1, store.Admin: 2}

func (s *Server) Handler() http.Handler {
	s.limit = auth.NewLimiter()
	s.halfs, s.sso, s.totp = map[string]*half{}, map[string]ssoState{}, map[string]string{}
	s.pairs, s.ceremonies = map[string]pairing{}, map[string]ceremony{}
	s.streams, s.done = map[string]*stream{}, make(chan struct{})
	if s.Now == nil {
		s.Now = time.Now
	}
	if s.SignIns == nil {
		s.SignIns = &signins.Recorder{}
	}
	s.limit.Now = func() time.Time { return s.Now() }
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
	open("POST /api/sign-in/passkey/start", s.passkeyStart)
	open("POST /api/sign-in/passkey", s.passkeySignIn)
	open("POST /api/sign-out", s.signOut)
	open("POST /api/setup/start", s.setupStart)
	open("POST /api/setup/finish", s.setupFinish)
	open("POST /api/devices/claim", s.claimDevice)
	open("GET /.well-known/assetlinks.json", s.assetLinks)
	open("GET /auth/start/{id}", s.ssoStart)
	open("GET /error-pages/{page}/{status}", s.errorPage)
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
	as(store.Viewer, "GET /api/history", s.graph)
	as(store.Viewer, "GET /api/uptime", s.uptimes)
	as(store.Viewer, "GET /api/uptime/{name}", s.outages)

	as(store.Viewer, "GET /api/passkeys", s.listPasskeys)
	as(store.Viewer, "POST /api/passkeys/start", s.addPasskeyStart)
	as(store.Viewer, "POST /api/passkeys", s.addPasskey)
	as(store.Viewer, "DELETE /api/passkeys/{id}", s.removePasskey)

	as(store.Viewer, "GET /api/sessions", s.sessions)
	as(store.Viewer, "DELETE /api/sessions/{id}", s.endSession)
	as(store.Viewer, "POST /api/sessions/end", s.endSessions)
	as(store.Viewer, "POST /api/password", s.changePassword)

	as(store.Viewer, "GET /api/devices", s.devices)
	as(store.Viewer, "POST /api/devices/pair", s.pairDevice)
	as(store.Viewer, "DELETE /api/devices/{id}", s.removeDevice)
	as(store.Admin, "PUT /api/devices/current/push", s.setPush)
	as(store.Admin, "DELETE /api/devices/current/push", s.clearPush)
	as(store.Admin, "POST /api/devices/current/mute", s.mute)

	as(store.Admin, "POST /api/config/{proto}/{kind}/{name}", s.save(true))
	as(store.Admin, "PUT /api/config/{proto}/{kind}/{name}", s.save(false))
	as(store.Admin, "DELETE /api/config/{proto}/{kind}/{name}", s.remove)
	as(store.Admin, "POST /api/certificates", s.upload)
	as(store.Admin, "DELETE /api/changes/{proto}/{kind}/{name}", s.discard)
	as(store.Admin, "POST /api/hash", s.hash)
	as(store.Admin, "POST /api/yaml", s.readYAML)
	as(store.Admin, "POST /api/error-pages", s.addErrorPage)
	as(store.Admin, "GET /api/error-pages/{page}", s.getErrorPage)
	as(store.Admin, "POST /api/error-pages/preview", s.previewErrorPage)
	as(store.Admin, "POST /api/apply", s.apply)
	as(store.Admin, "POST /api/applied/{id}/confirm", s.confirm)
	as(store.Admin, "POST /api/applied/{id}/undo", s.undo)

	as(store.Admin, "GET /api/people", s.people)
	as(store.Admin, "POST /api/people", s.addPerson)
	as(store.Admin, "PATCH /api/people/{id}", s.changePerson)
	as(store.Admin, "POST /api/people/{id}/reset", s.resetPerson)
	as(store.Admin, "DELETE /api/people/{id}", s.removePerson)
	as(store.Admin, "GET /api/settings", s.settings)
	as(store.Admin, "PUT /api/settings/idle", s.setIdle)
	as(store.Admin, "PUT /api/settings/sign-in", s.setSignIn)
	as(store.Admin, "GET /api/sign-ins", s.listSignIns)
	as(store.Admin, "DELETE /api/sign-ins", s.clearSignIns)
	as(store.Admin, "GET /api/plugins", s.listPlugins)
	as(store.Admin, "GET /api/plugins/{id}", s.getPlugin)
	as(store.Admin, "PUT /api/plugins/{id}", s.setPlugin)
	as(store.Admin, "GET /api/webhooks", s.listWebhooks)
	as(store.Admin, "POST /api/webhooks", s.addWebhook)
	as(store.Admin, "POST /api/webhooks/{id}/test", s.testWebhook)
	as(store.Admin, "DELETE /api/webhooks/{id}", s.removeWebhook)
	as(store.Viewer, "GET /api/policies", s.listPolicies)
	as(store.Admin, "POST /api/policies", s.addPolicy)
	as(store.Admin, "PUT /api/policies", s.switchPolicies)
	as(store.Admin, "PUT /api/policies/{id}", s.changePolicy)
	as(store.Admin, "DELETE /api/policies/{id}", s.removePolicy)
	as(store.Admin, "POST /api/policies/check", s.checkPolicy)
	as(store.Admin, "POST /api/restart", s.restart)
	as(store.Admin, "GET /api/restart", s.restartStatus)
	as(store.Admin, "GET /api/counts/setup", s.countsPlan)
	as(store.Admin, "POST /api/counts/setup", s.countsOn)
	as(store.Admin, "GET /api/logs/traefik", s.traefikLog)
	as(store.Admin, "GET /api/logs/requests", s.requestLog)
	as(store.Admin, "POST /api/logs/explain", s.explain)
	as(store.Admin, "POST /api/assist/suggest", s.suggest)
	as(store.Admin, "GET /api/settings/assist", s.getAssist)
	as(store.Admin, "PUT /api/settings/assist", s.setAssist)
	as(store.Admin, "DELETE /api/settings/assist", s.forgetAssist)
	as(store.Admin, "GET /api/settings/history", s.getHistory)
	as(store.Admin, "PUT /api/settings/history", s.setHistory)
	as(store.Admin, "GET /api/versions", s.listVersions)
	as(store.Admin, "DELETE /api/versions", s.clearVersions)
	as(store.Admin, "GET /api/versions/{id}", s.getVersion)
	as(store.Admin, "GET /api/versions/{id}/restore", s.planRestore)
	as(store.Admin, "POST /api/versions/{id}/restore", s.restoreVersion)
	as(store.Admin, "POST /api/versions/{id}/put-back", s.putBack)
	as(store.Admin, "GET /api/config/{proto}/{kind}/{name}/versions", s.itemVersions)
	as(store.Admin, "GET /api/settings/versions", s.getVersions)
	as(store.Admin, "PUT /api/settings/versions", s.setVersions)
	as(store.Admin, "GET /api/visits", s.listVisits)
	as(store.Admin, "GET /api/visits/setup", s.visitsPlan)
	as(store.Admin, "POST /api/visits/setup", s.visitsOn)
	as(store.Admin, "GET /api/updates", s.listUpdates)
	as(store.Admin, "POST /api/updates/check", s.checkUpdates)
	as(store.Admin, "POST /api/updates/{id}", s.startUpdate)

	pages := http.FileServerFS(web.Files)
	for _, f := range web.Names {
		mux.HandleFunc("GET /"+f, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; connect-src 'self'; frame-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
			w.Header().Set("Cache-Control", "no-cache")
			pages.ServeHTTP(w, r)
		})
	}

	for name, f := range web.Editor {
		mux.HandleFunc("GET /editor/"+name, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", "default-src 'none'")
			w.Header().Set("Cache-Control", "no-cache")
			if strings.HasSuffix(name, ".ttf") {
				w.Header().Set("Content-Type", "font/ttf")
			}
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("ETag", f.Tag)
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(f.Body))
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

const longest = 24 * time.Hour

func expired(d *store.Data, x store.Session, now time.Time) bool {
	return now.Sub(x.Seen) > time.Duration(d.IdleMinutes)*time.Minute || now.Sub(x.Created) > longest
}

func (s *Server) person(r *http.Request) (store.Person, bool) {
	if t, ok := bearer(r); ok {
		return s.devicePerson(r, auth.Digest(t))
	}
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
	if now.Sub(x.Seen) > 30*time.Second && r.Header.Get("X-Background") == "" {
		_ = s.Store.Update(func(d *store.Data) error {
			if x, ok := d.Sessions[key]; ok {
				x.Seen, x.Agent, x.Address = now, short(r.UserAgent(), 300), s.ip(r)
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

func (s *Server) start(w http.ResponseWriter, r *http.Request, id string) error {
	t, now, known := auth.Token(), s.Now().UTC(), ""
	err := s.Store.Update(func(d *store.Data) error {
		for k, x := range d.Sessions {
			if expired(d, x, now) {
				delete(d.Sessions, k)
			}
		}
		known = s.remember(r, d, id)
		x := store.Session{Person: id, Created: now, Seen: now, Agent: short(r.UserAgent(), 300), Address: s.ip(r)}
		if known != "" {
			x.Browser = auth.Digest(known)
		}
		d.Sessions[auth.Digest(t)] = x
		for i := range d.People {
			if d.People[i].ID == id {
				d.People[i].LastActive = now
			}
		}
		return nil
	})
	if err == nil {
		http.SetCookie(w, s.cookie(s.cookieName(), t, int(longest.Seconds()), http.SameSiteLaxMode))
		if known != "" {
			http.SetCookie(w, s.cookie(s.browserCookie(), known, int(browserLife.Seconds()), http.SameSiteLaxMode))
		}
	}
	return err
}

func detached(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(r.Context()), d)
}
