package server

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/plugin"
	"github.com/aaronburt/traefik-manager/internal/store"
)

// A sign-in that has gone to the provider and not come back.
type ssoState struct {
	plugin string
	data   map[string]string
	until  time.Time
}

func (s *Server) plugin(id string) (plugin.Plugin, bool) {
	i := slices.IndexFunc(s.Plugins, func(p plugin.Plugin) bool { return p.ID == id })
	if i < 0 {
		return plugin.Plugin{}, false
	}
	return s.Plugins[i], true
}

func (s *Server) callback(id string) string {
	return strings.TrimSuffix(s.PublicURL.String(), "/") + "/auth/callback/" + id
}

type pluginInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Version   string `json:"version"`
	Reachable bool   `json:"reachable"`
	On        bool   `json:"on"`
}

// describe asks a plugin what it is. An unreachable one keeps its ID as a name.
func (s *Server) describe(ctx context.Context, p plugin.Plugin) (pluginInfo, *plugin.Manifest) {
	out := pluginInfo{ID: p.ID, Name: p.ID, On: s.Store.Get().Plugins[p.ID].On}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	m, err := p.Manifest(ctx)
	if err != nil {
		slog.Warn("a plugin did not answer", "plugin", p.ID, "error", err)
		return out, nil
	}
	out.Name, out.Type, out.Version, out.Reachable = m.Name, m.Type, m.Version, true
	return out, m
}

func (s *Server) listPlugins(w http.ResponseWriter, r *http.Request, _ store.Person) {
	out := make([]pluginInfo, len(s.Plugins))
	var wg sync.WaitGroup
	for i, p := range s.Plugins {
		wg.Go(func() { out[i], _ = s.describe(r.Context(), p) })
	}
	wg.Wait()
	reply(w, 200, out)
}

type pluginField struct {
	plugin.Field
	Value string `json:"value"` // empty for a secret, which is never sent back
	Saved bool   `json:"saved"`
}

func (s *Server) getPlugin(w http.ResponseWriter, r *http.Request, _ store.Person) {
	p, ok := s.plugin(r.PathValue("id"))
	if !ok {
		problem(w, http.StatusNotFound, "There is no such plugin.")
		return
	}
	info, m := s.describe(r.Context(), p)
	fields := []pluginField{}
	if m != nil {
		saved := s.Store.Get().Plugins[p.ID].Settings
		for _, f := range m.Fields {
			x := pluginField{Field: f, Value: saved[f.Key], Saved: saved[f.Key] != ""}
			if f.Kind == "secret" {
				x.Value = ""
			}
			fields = append(fields, x)
		}
	}
	reply(w, 200, map[string]any{"plugin": info, "fields": fields, "callback": s.callback(p.ID)})
}

func (s *Server) setPlugin(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct {
		On       bool
		Settings map[string]string
	}
	if !read(w, r, &in) {
		return
	}
	p, ok := s.plugin(r.PathValue("id"))
	if !ok {
		problem(w, http.StatusNotFound, "There is no such plugin.")
		return
	}
	old := s.Store.Get().Plugins[p.ID]
	_, m := s.describe(r.Context(), p)
	next := store.Plugin{On: in.On}
	switch {
	case m == nil && in.On:
		problem(w, http.StatusUnprocessableEntity, "The plugin is not reachable.")
		return
	case m == nil: // turning it off has to work, and leaves the settings alone
		next.Button, next.Settings = old.Button, old.Settings
	default:
		next.Button, next.Settings = m.Button, map[string]string{}
		sameAddresses := true
		for _, f := range m.Fields {
			next.Settings[f.Key] = strings.TrimSpace(in.Settings[f.Key])
			if f.Kind == "url" && next.Settings[f.Key] != old.Settings[f.Key] {
				sameAddresses = false
			}
		}
		for _, f := range m.Fields {
			// A saved secret is never sent to an address it was not made for.
			if f.Kind == "secret" && next.Settings[f.Key] == "" && sameAddresses {
				next.Settings[f.Key] = old.Settings[f.Key]
			}
			if in.On && f.Required && next.Settings[f.Key] == "" {
				problem(w, http.StatusUnprocessableEntity, "Enter the %s.", strings.ToLower(f.Label[:1])+f.Label[1:])
				return
			}
		}
		if in.On {
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			defer cancel()
			if err := p.Check(ctx, next.Settings); err != nil {
				var why plugin.Refused
				if !errors.As(err, &why) {
					slog.Warn("a plugin could not check its settings", "plugin", p.ID, "error", err)
					why = "The plugin could not check these settings. Its log has the details."
				}
				problem(w, http.StatusUnprocessableEntity, "%s", why)
				return
			}
		}
	}
	s.edit(w, func(d *store.Data) string {
		if d.Plugins == nil {
			d.Plugins = map[string]store.Plugin{}
		}
		d.Plugins[p.ID] = next
		return ""
	}, none(w))
}

func (s *Server) stateCookie() string {
	if s.PublicURL.Scheme == "https" {
		return "__Host-sso"
	}
	return "sso"
}

func (s *Server) ssoFailed(w http.ResponseWriter, r *http.Request, why string, err error) {
	slog.Warn("single sign-on failed", "why", why, "error", err)
	http.Redirect(w, r, "/#sign-in-failed-"+why, http.StatusFound)
}

// turnedOn finds a plugin that may sign people in, with its settings.
func (s *Server) turnedOn(id string) (plugin.Plugin, map[string]string, bool) {
	p, ok := s.plugin(id)
	c := s.Store.Get().Plugins[id]
	return p, c.Settings, ok && c.On
}

func (s *Server) ssoStart(w http.ResponseWriter, r *http.Request) {
	p, settings, ok := s.turnedOn(r.PathValue("id"))
	if !ok {
		problem(w, http.StatusNotFound, "That way of signing in is off.")
		return
	}
	s.mu.Lock()
	for k, v := range s.sso {
		if s.Now().After(v.until) {
			delete(s.sso, k)
		}
	}
	full := len(s.sso) >= 10_000
	s.mu.Unlock()
	if full {
		problem(w, http.StatusTooManyRequests, "Too many sign-ins at once. Try again in a few minutes.")
		return
	}
	state := auth.Token()
	out, err := p.Start(r.Context(), plugin.StartRequest{Settings: settings, RedirectURL: s.callback(p.ID), State: state})
	if err != nil {
		s.ssoFailed(w, r, plugin.FailedProvider, err)
		return
	}
	if u, err := url.Parse(out.URL); err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		s.ssoFailed(w, r, plugin.FailedProvider, errors.New("the plugin gave no web address"))
		return
	}
	s.mu.Lock()
	s.sso[state] = ssoState{p.ID, out.Data, s.Now().Add(10 * time.Minute)}
	s.mu.Unlock()
	http.SetCookie(w, s.cookie(s.stateCookie(), state, 600, http.SameSiteLaxMode))
	http.Redirect(w, r, out.URL, http.StatusFound)
}

func (s *Server) ssoCallback(w http.ResponseWriter, r *http.Request) {
	p, settings, on := s.turnedOn(r.PathValue("id"))
	state := r.URL.Query().Get("state")
	ck, err := r.Cookie(s.stateCookie())
	http.SetCookie(w, s.cookie(s.stateCookie(), "", -1, http.SameSiteLaxMode))
	s.mu.Lock()
	x, ok := s.sso[state]
	delete(s.sso, state)
	s.mu.Unlock()
	if !on || !ok || x.plugin != p.ID || err != nil || subtle.ConstantTimeCompare([]byte(ck.Value), []byte(state)) != 1 || s.Now().After(x.until) {
		s.ssoFailed(w, r, "expired", err)
		return
	}
	query := map[string]string{}
	for k := range r.URL.Query() {
		query[k] = r.URL.Query().Get(k)
	}
	out, err := p.Finish(r.Context(), plugin.FinishRequest{Settings: settings, RedirectURL: s.callback(p.ID), Query: query, Data: x.data})
	switch {
	case err != nil:
		s.ssoFailed(w, r, plugin.FailedProvider, err)
		return
	case out.Failure == plugin.FailedEmail:
		s.ssoFailed(w, r, plugin.FailedEmail, nil)
		return
	case out.Failure != "" || out.Email == "":
		s.ssoFailed(w, r, plugin.FailedProvider, nil)
		return
	}
	// Single sign-on only opens accounts that an admin has added.
	people := s.Store.Get().People
	i := slices.IndexFunc(people, func(p store.Person) bool { return strings.EqualFold(p.Email, out.Email) })
	if i < 0 {
		s.ssoFailed(w, r, "unknown", nil)
		return
	}
	if err := s.start(w, people[i].ID); err != nil {
		fail(w, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}
