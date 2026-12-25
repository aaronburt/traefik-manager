package server

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
)

// Every value with SECRET in it is somewhere a credential can be.
const secrets = `http:
  routers:
    plain: {rule: "Host(` + "`plain.example`) && PathPrefix(`/shop`)" + `", service: web, middlewares: [login], entryPoints: [websecure], tls: {certResolver: le, domains: [{main: SECRET1.example}]}}
    keyed: {rule: "Host(` + "`keyed.example`) && Header(`X-Key`, `SECRET2`)" + `", service: web}
  services:
    web:
      loadBalancer:
        healthCheck: {path: "/healthz?key=SECRET3", headers: {Authorization: SECRET4}, hostname: SECRET5}
        sticky: {cookie: {name: SECRET6}}
        servers: [{url: "http://sam:SECRET7@10.0.0.1:80/SECRET8?t=SECRET9"}, {url: "http://sam:1/SECRET10@10.0.0.2"}]
    split: {weighted: {services: [{name: web, weight: 1}], sticky: {cookie: {name: SECRET11}}}}
  middlewares:
    login: {basicAuth: {users: ["sam:SECRET12"], realm: SECRET13}}
    ask: {forwardAuth: {address: "http://sam:SECRET14@auth"}}
    move: {redirectRegex: {regex: a, replacement: "https://x.example/?t=SECRET15"}}
    head: {headers: {customRequestHeaders: {X-Key: SECRET16}, contentSecurityPolicy: SECRET17}}
    plug: {plugin: {some: {token: SECRET18}}}
  serversTransports:
    st: {serverName: SECRET19, certificates: [{certFile: SECRET20, keyFile: SECRET21}]}
tcp:
  routers:
    db: {rule: "HostSNI(` + "`db.example`" + `)", service: db}
  services:
    db: {loadBalancer: {servers: [{address: "10.0.0.3:5432"}]}}
tls:
  options:
    strict: {minVersion: VersionTLS13, clientAuth: {caFiles: [SECRET22], clientAuthType: RequireAndVerifyClientCert}}
  stores:
    default: {defaultCertificate: {certFile: SECRET23, keyFile: SECRET24}}
  certificates:
    - {certFile: /elsewhere/SECRET25.crt, keyFile: SECRET26}
`

func TestViewersGetNoSecrets(t *testing.T) {
	s, h, _ := setup(t)
	// Traefik's own answers quote settings too.
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := map[string]string{
			"/api/version":       `{"Version":"3.8.0"}`,
			"/api/entrypoints":   `[{"name":"websecure","address":":443"}]`,
			"/api/http/routers":  `[{"name":"plain@file","provider":"file","status":"disabled","error":["bad SECRET30"],"service":"web"},{"name":"keyed@file","provider":"file","status":"warning","error":["odd SECRET31"],"service":"web"}]`,
			"/api/http/services": `[{"name":"web@file","provider":"file","status":"enabled","serverStatus":{"http://sam:SECRET7@10.0.0.1:80/SECRET8?t=SECRET9":"DOWN","http://sam:1/SECRET10@10.0.0.2":"UP"}}]`,
		}[r.URL.Path]
		if answer == "" {
			answer = "[]"
		}
		_, _ = io.WriteString(w, answer)
	}))
	defer api.Close()
	s.Config.Traefik = &traefik.Client{Base: api.URL, HTTP: http.DefaultClient}

	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(s.Config.Dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.yml", secrets)
	write("broken.yml", "http:\n  middlewares:\n    x: {rateLimit: {average: SECRET40}}\n")
	_ = s.Store.Update(func(d *store.Data) error {
		d.People = append(d.People, store.Person{ID: "2", Name: "Vi", Email: "vi@x.example", Role: store.Viewer})
		mw := func(v string) map[string]any {
			return map[string]any{"basicAuth": map[string]any{"users": []any{v}}}
		}
		d.Drafts = map[string]store.Draft{
			"http/middlewares/login": {Kind: "http/middlewares", Name: "login", File: "a.yml", Base: mw("sam:SECRET12"), Value: mw("sam:SECRET50"), By: "Sam", At: time.Now()},
			"http/middlewares/ask":   {Kind: "http/middlewares", Name: "ask", File: "a.yml", Base: mw("SECRET51"), By: "Sam", At: time.Now()},
		}
		return nil
	})

	ask := func(id, method, path, body string) string {
		w := httptest.NewRecorder()
		if err := s.start(w, id); err != nil {
			t.Fatal(err)
		}
		r, _ := http.NewRequest(method, h.URL+path, strings.NewReader(body))
		r.AddCookie(w.Result().Cookies()[0])
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(path, res.StatusCode)
		}
		if path == "/api/events" { // it stays open; the first message has everything
			first, _ := bufio.NewReader(res.Body).ReadString('\n')
			return first
		}
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	for _, x := range [][3]string{
		{"GET", "/api/state"}, {"GET", "/api/events"}, {"GET", "/api/changes"}, {"GET", "/api/notifications"}, {"GET", "/api/certificates"}, {"GET", "/api/overview"},
		{"GET", "/api/config/http/routers"}, {"GET", "/api/config/http/routers/keyed"}, {"GET", "/api/config/http/services"}, {"GET", "/api/config/http/middlewares"},
		{"GET", "/api/config/http/serversTransports"}, {"GET", "/api/config/tls/options"}, {"GET", "/api/config/tls/stores"}, {"GET", "/api/config/tls/certificates"},
		{"POST", "/api/test-address", `{"url":"http://plain.example/shop"}`},
	} {
		got := ask("2", x[0], x[1], x[2])
		if i := strings.Index(got, "SECRET"); i >= 0 {
			t.Errorf("a viewer sees a secret in %s: ...%s", x[1], got[max(0, i-60):min(len(got), i+20)])
		}
	}
	// The test is only worth something if admins do get them.
	all := ask("1", "GET", "/api/state", "")
	for _, x := range []string{"SECRET2`", "SECRET4", "SECRET7", "SECRET14", "SECRET15", "SECRET25", "SECRET30", "SECRET50"} {
		if !strings.Contains(all, x) {
			t.Error("an admin doesn't see", x)
		}
	}

	// What viewers are there to see is still there.
	var st struct {
		Live          map[string][]item
		Notifications []note
	}
	if err := json.Unmarshal([]byte(ask("2", "GET", "/api/state", "")), &st); err != nil {
		t.Fatal(err)
	}
	find := func(kind, name string) item {
		for _, it := range st.Live[kind] {
			if it.Name == name {
				return it
			}
		}
		t.Fatal("no", name)
		return item{}
	}
	plain := find("http/routers", "plain")
	if len(plain.Rule) != 1 || plain.Rule[0].Path != "/shop" || plain.Def["service"] != "web" || len(plain.Def["middlewares"].([]any)) != 1 || plain.Status.Text != "Not working" {
		t.Errorf("%+v", plain)
	}
	if r := find("http/routers", "keyed").Def["rule"]; r != "keyed.example, with other conditions" {
		t.Error(r)
	}
	web := find("http/services", "web")
	if web.Servers["http://10.0.0.1:80"] != "DOWN" || web.Servers[hidden] != "UP" {
		t.Error(web.Servers)
	}
	if len(st.Notifications) < 4 {
		t.Errorf("notifications went missing: %+v", st.Notifications)
	}
}

func TestPlace(t *testing.T) {
	for in, want := range map[string]string{
		"http://10.0.0.1:80": "http://10.0.0.1:80", "https://a:b@c.example/d?e#f": "https://c.example", "h2c://a": "h2c://a",
		"10.0.0.1:53": "10.0.0.1:53", "a:b@10.0.0.1:53": hidden, "http://a:1/b@c": hidden, "http://": hidden, "http://a:b c@d": hidden,
	} {
		if got := place(in); got != want {
			t.Errorf("%s: %s, not %s", in, got, want)
		}
	}
}
