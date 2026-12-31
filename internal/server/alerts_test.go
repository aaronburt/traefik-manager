package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aaronburt/traefik-manager/internal/alerts"
	"github.com/aaronburt/traefik-manager/internal/store"
)

func TestAlerts(t *testing.T) {
	s, h, c := setup(t)
	now := time.Now()
	s.Now = func() time.Time { return now }

	var mu sync.Mutex
	var got []string
	broken, fail := false, false
	traefikAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case fail:
			w.WriteHeader(500)
		case r.URL.Path == "/api/version":
			io.WriteString(w, `{"Version":"3.8.0"}`)
		case broken && r.URL.Path == "/api/http/routers":
			io.WriteString(w, `[{"name":"app@file","provider":"file","status":"disabled","error":["no such middleware"]}]`)
		case broken && r.URL.Path == "/api/http/services":
			io.WriteString(w, `[{"name":"app@file","provider":"file","status":"enabled","serverStatus":{"http://u:secret@10.0.0.1":"DOWN","http://10.0.0.2":"UP"}}]`)
		case r.URL.Path == "/api/http/routers":
			io.WriteString(w, `[{"name":"app@file","provider":"file","status":"enabled"}]`)
		case r.URL.Path == "/api/http/services":
			io.WriteString(w, `[{"name":"app@file","provider":"file","status":"enabled","serverStatus":{"http://10.0.0.2":"UP"}}]`)
		case r.URL.Path == "/api/certificates":
			until := now.Add(60 * 24 * time.Hour)
			if broken {
				until = now.Add(5 * 24 * time.Hour)
			}
			json.NewEncoder(w).Encode([]map[string]any{{"sans": []string{"a.example"}, "notAfter": until}})
		default:
			io.WriteString(w, `[]`)
		}
	}))
	defer traefikAPI.Close()
	s.Config.Traefik.Base = traefikAPI.URL

	down := false
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if down {
			w.WriteHeader(502)
			return
		}
		var m struct{ Status, Title, Message string }
		_ = json.NewDecoder(r.Body).Decode(&m)
		if strings.Contains(m.Message, "secret") {
			t.Error("a password was sent")
		}
		got = append(got, m.Status+": "+m.Title)
	}))
	defer hook.Close()

	state := filepath.Join(t.TempDir(), "alerts.json")
	open := func() {
		m, err := alerts.Open(state, h.URL, func() []store.Webhook { return s.Store.Get().Webhooks })
		if err != nil {
			t.Fatal(err)
		}
		m.Now = s.Now
		s.Alerts = m
	}
	open()

	w := httptest.NewRecorder()
	if err := s.start(w, visitor(), "1"); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(h.URL)
	c.Jar.SetCookies(u, w.Result().Cookies())
	if code := post(t, c, h.URL+"/api/webhooks", map[string]string{"format": "json", "url": "ftp://x"}); code != 422 {
		t.Fatal("bad address taken:", code)
	}
	if code := post(t, c, h.URL+"/api/webhooks", map[string]string{"format": "json", "url": hook.URL + "/private-path"}); code != 201 {
		t.Fatal(code)
	}
	res, err := c.Get(h.URL + "/api/webhooks")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if strings.Contains(string(b), "private-path") {
		t.Fatal("address given back:", string(b))
	}

	look := func(after time.Duration) []string {
		mu.Lock()
		now = now.Add(after)
		got = nil
		mu.Unlock()
		s.check(context.Background())
		return got
	}
	expect := func(after time.Duration, want ...string) {
		t.Helper()
		if have := look(after); !slices.Equal(have, want) {
			t.Fatalf("got %q, want %q", have, want)
		}
	}
	set := func(b, f bool) { mu.Lock(); broken, fail = b, f; mu.Unlock() }

	expect(0)
	set(true, false)
	expect(0)
	expect(30 * time.Second)
	expect(30*time.Second, "problem: 1 of 2 app servers are down", "problem: Route app is not working", "problem: The certificate for a.example expires in 5 days")
	expect(time.Hour)
	open()
	expect(30 * time.Second)
	expect(time.Hour)

	set(true, true)
	expect(0)
	expect(time.Minute, "problem: Traefik can't be reached")
	set(true, false)
	expect(0)
	expect(time.Minute, "resolved: Traefik can be reached again")

	set(false, false)
	expect(0)
	set(true, false)
	expect(30 * time.Second)
	set(false, false)
	expect(30 * time.Second)
	mu.Lock()
	down = true
	mu.Unlock()
	expect(time.Minute)
	mu.Lock()
	down = false
	mu.Unlock()
	expect(30*time.Second, "resolved: Route app is working again", "resolved: The app servers are up again", "resolved: The certificate for a.example is fine again")

	yaml := "http:\n  routers:\n    app: {rule: Host(`a.example`), service: app%s}\n  services:\n    app: {loadBalancer: {servers: [{url: \"http://x\"}]}}\n  middlewares:\n    login: {forwardAuth: {address: \"http://auth\"}}\n"
	route := func(extra string) {
		if err := os.WriteFile(filepath.Join(s.Config.Dir, "a.yml"), []byte(fmt.Sprintf(yaml, extra)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	route("")
	_ = s.Store.Update(func(d *store.Data) error {
		d.Policies = []store.Policy{{ID: "p", Name: "Protected", All: true, Middlewares: []string{"login"}}}
		return nil
	})
	expect(0)
	expect(time.Minute, "problem: Route app breaks a policy")
	route(", middlewares: [login]")
	expect(0)
	expect(time.Minute, "resolved: Route app no longer breaks a policy")
}
