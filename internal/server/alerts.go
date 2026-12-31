package server

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/aaronburt/traefik-manager/internal/alerts"
	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
)

const (
	watchEvery  = 30 * time.Second
	certSoon    = 14 * 24 * time.Hour
	maxWebhooks = 10
)

func (s *Server) Watch(ctx context.Context) {
	if s.Alerts == nil {
		return
	}
	t := time.NewTicker(watchEvery)
	defer t.Stop()
	save := func() { s.SignIns.Save(s.Now(), s.Store.Get().Rules().KeepDays) }
	defer save()
	for {
		save()
		s.check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) restarting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.again.State == "restarting"
}

func (s *Server) check(ctx context.Context) {
	switch {
	case !s.Alerts.Watching():
		s.Alerts.Reset()
		return
	case s.restarting():
		s.Alerts.Pause()
	default:
		look := s.lookForProblems(ctx)
		if ctx.Err() != nil {
			return
		}
		s.signInProblems(&look)
		s.Alerts.Observe(look)
	}
	s.Alerts.Deliver(ctx)
}

const unreachableKey = "traefik"

func (s *Server) lookForProblems(ctx context.Context) alerts.Look {
	live, err := s.Config.Traefik.Health(ctx)
	if err != nil {
		return alerts.Look{Partial: true, Problems: []alerts.Problem{{
			Key: unreachableKey, Level: alerts.Critical, Title: "Traefik can't be reached",
			Text: "The manager can't read Traefik's API.", Fixed: "Traefik can be reached again",
		}}}
	}
	out := alerts.Look{Known: map[string]bool{unreachableKey: true}}
	routeProblems(&out, live)
	files, _, _, err := s.Config.Sets()
	if err != nil {
		out.Partial = true
		return out
	}
	s.policyProblems(ctx, &out, files)
	s.certProblems(&out, s.allCerts(view{files: files, draft: files, live: live}))
	return out
}

func short(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func routeProblems(out *alerts.Look, live *traefik.State) {
	for _, proto := range []string{"http", "tcp", "udp"} {
		for _, it := range live.Items[proto+"/routers"] {
			if it.Provider == "internal" {
				continue
			}
			key, name := "route|"+proto+"|"+it.Name, strings.TrimSuffix(it.Name, "@file")
			out.Known[key] = true
			if it.Status == "disabled" {
				out.Problems = append(out.Problems, alerts.Problem{
					Key: key, Level: alerts.Critical, Title: fmt.Sprintf("Route %s is not working", name),
					Text: short(strings.Join(it.Errors, " "), 500), Fixed: fmt.Sprintf("Route %s is working again", name), Gone: fmt.Sprintf("Route %s was removed", name),
				})
			}
		}
		for _, it := range live.Items[proto+"/services"] {
			if it.Provider == "internal" {
				continue
			}
			key, name := "service|"+proto+"|"+it.Name, strings.TrimSuffix(it.Name, "@file")
			out.Known[key] = true
			var down []string
			for u, state := range it.ServerStatus {
				if state != "UP" {
					down = append(down, place(u))
				}
			}
			if len(down) == 0 {
				continue
			}
			slices.Sort(down)
			p := alerts.Problem{
				Key: key, Level: alerts.Warning, Title: fmt.Sprintf("%d of %d %s servers are down", len(down), len(it.ServerStatus), name),
				Text:  short(strings.Join(down, ", ")+" failed the health check.", 500),
				Fixed: fmt.Sprintf("The %s servers are up again", name), Gone: fmt.Sprintf("Service %s was removed", name),
			}
			if len(down) == len(it.ServerStatus) {
				p.Level, p.Title = alerts.Critical, fmt.Sprintf("All %s servers are down", name)
			}
			out.Problems = append(out.Problems, p)
		}
	}
}

func (s *Server) policyProblems(ctx context.Context, out *alerts.Look, files config.Set) {
	policies := s.Store.Get().ActivePolicies()
	var live *traefik.State
	if len(policies) > 0 {
		if live = s.Config.Live(ctx); live == nil {
			out.Partial = true
			return
		}
	}
	for _, proto := range []string{"http", "tcp", "udp"} {
		for _, e := range files.Entries(proto + "/routers") {
			out.Known["policy|"+e.Key()] = true
		}
	}
	at := map[string]int{}
	for _, b := range files.Breaches(live, policies) {
		key := "policy|" + b.Kind + "/" + b.Route
		if i, ok := at[key]; ok {
			out.Problems[i].Text = short(out.Problems[i].Text+" "+b.Message, 500)
			continue
		}
		at[key] = len(out.Problems)
		out.Problems = append(out.Problems, alerts.Problem{
			Key: key, Level: alerts.Warning, Title: fmt.Sprintf("Route %s breaks a policy", b.Route), Text: short(b.Message, 500),
			Fixed: fmt.Sprintf("Route %s no longer breaks a policy", b.Route), Gone: fmt.Sprintf("Route %s was removed", b.Route),
		})
	}
}

func (s *Server) certProblems(out *alerts.Look, certs []cert) {
	newest := map[string]cert{}
	for _, c := range certs {
		names := strings.Join(slices.Sorted(slices.Values(c.Domains)), ", ")
		if names == "" {
			names = c.ID
		}
		if old, ok := newest[names]; !ok || c.Until.After(old.Until) {
			newest[names] = c
		}
	}
	for _, names := range slices.Sorted(maps.Keys(newest)) {
		c := newest[names]
		label := short(names, 150)
		p := alerts.Problem{
			Key: "certificate|" + names, Level: alerts.Warning, Text: short(c.Error, 500),
			Fixed: "The certificate for " + label + " is fine again", Gone: "The certificate for " + label + " was removed",
		}
		out.Known[p.Key] = true
		left := c.Until.Sub(s.Now())
		switch {
		case c.Until.IsZero() && c.Error == "":
			continue
		case c.Until.IsZero():
			p.Level, p.Title = alerts.Critical, "No certificate for "+label
		case left <= 0:
			p.Level, p.Title = alerts.Critical, "The certificate for "+label+" has expired"
		case left < certSoon:
			p.Title = fmt.Sprintf("The certificate for %s expires in %d days", label, int(left.Hours()/24))
		case c.Error != "":
			p.Title = "The certificate for " + label + " is not renewing"
		default:
			continue
		}
		out.Problems = append(out.Problems, p)
	}
}

type webhookInfo struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Format  string     `json:"format"`
	Address string     `json:"address"`
	Sent    *time.Time `json:"sent,omitempty"`
	Error   string     `json:"error,omitempty"`
}

func (s *Server) listWebhooks(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	out := []webhookInfo{}
	for _, h := range s.Store.Get().Webhooks {
		x := webhookInfo{ID: h.ID, Name: h.Name, Format: h.Format}
		if u, err := url.Parse(h.URL); err == nil {
			x.Address = u.Scheme + "://" + u.Host + "/…"
		}
		if s.Alerts != nil {
			if last := s.Alerts.Status(h.ID); !last.At.IsZero() {
				x.Sent, x.Error = &last.At, last.Error
			}
		}
		out = append(out, x)
	}
	reply(w, 200, out)
}

func (s *Server) addWebhook(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct{ Name, Format, URL, Token string }
	if !read(w, r, &in) {
		return
	}
	h := store.Webhook{ID: auth.Token()[:16], Name: strings.TrimSpace(in.Name), Format: in.Format, URL: strings.TrimSpace(in.URL), Token: strings.TrimSpace(in.Token)}
	u, err := url.Parse(h.URL)
	why := ""
	switch {
	case h.Format != alerts.JSON && h.Format != alerts.Discord && h.Format != alerts.Ntfy:
		why = "Choose a type."
	case err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || len(h.URL) > 2000:
		why = "Enter the full web address, starting with https:// or http://."
	case strings.ContainsFunc(h.Token, func(c rune) bool { return c < '!' || c > '~' }) || len(h.Token) > 500:
		why = "The access token has characters that can't be sent."
	case len([]rune(h.Name)) > 60:
		why = "Use a shorter name."
	}
	if why != "" {
		problem(w, http.StatusUnprocessableEntity, "%s", why)
		return
	}
	if h.Name == "" {
		h.Name = u.Hostname()
	}
	if h.Format == alerts.Discord {
		h.Token = ""
	}
	s.edit(w, func(d *store.Data) string {
		if len(d.Webhooks) >= maxWebhooks {
			return "Remove a webhook first. There can be 10."
		}
		d.Webhooks = append(d.Webhooks, h)
		return ""
	}, func() { reply(w, http.StatusCreated, map[string]string{"id": h.ID}) })
}

func (s *Server) testWebhook(w http.ResponseWriter, r *http.Request, _ store.Person) {
	hooks := s.Store.Get().Webhooks
	i := slices.IndexFunc(hooks, func(h store.Webhook) bool { return h.ID == r.PathValue("id") })
	if i < 0 {
		problem(w, http.StatusNotFound, "That webhook no longer exists.")
		return
	}
	err := alerts.Send(r.Context(), hooks[i], alerts.Message{
		Status: "test", Title: "Test from Traefik Manager", Text: "Alerts will arrive here.", Time: s.Now().UTC(), Panel: s.PublicURL.String(),
	})
	if s.Alerts != nil {
		s.Alerts.Record(hooks[i].ID, err)
	}
	if err != nil {
		problem(w, http.StatusUnprocessableEntity, "The test was not sent: %s.", strings.TrimSuffix(err.Error(), "."))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) removeWebhook(w http.ResponseWriter, r *http.Request, _ store.Person) {
	s.edit(w, func(d *store.Data) string {
		n := len(d.Webhooks)
		d.Webhooks = slices.DeleteFunc(d.Webhooks, func(h store.Webhook) bool { return h.ID == r.PathValue("id") })
		if len(d.Webhooks) == n {
			return "That webhook no longer exists."
		}
		return ""
	}, none(w))
}
