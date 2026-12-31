package server

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc/oidctest"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/oauthplugin"
	"github.com/aaronburt/traefik-manager/internal/plugin"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
	"github.com/aaronburt/traefik-manager/web"
)

func setup(t *testing.T) (*Server, *httptest.Server, *http.Client) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	h := httptest.NewUnstartedServer(nil)
	h.Start()
	t.Cleanup(h.Close)
	u, _ := url.Parse(h.URL)
	s := &Server{Store: st, PublicURL: u, Config: &config.Manager{Dir: t.TempDir(), Store: st, Traefik: &traefik.Client{Base: "http://127.0.0.1:1", HTTP: http.DefaultClient}}}
	h.Config.Handler = s.Handler()
	_ = st.Update(func(d *store.Data) error {
		d.People = []store.Person{{ID: "1", Name: "Sam", Email: "sam@x.example", Role: store.Admin, Password: auth.Hash("correct horse battery"), TOTP: auth.NewTOTP()}}
		return nil
	})
	j, _ := cookiejar.New(nil)
	return s, h, &http.Client{Jar: j}
}

func visitor() *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("User-Agent", "test")
	return r
}

func post(t *testing.T, c *http.Client, u string, v any) int {
	b, _ := json.Marshal(v)
	res, err := c.Post(u, "application/json", strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func TestGuessingIsStopped(t *testing.T) {
	_, h, c := setup(t)
	for range 5 {
		if got := post(t, c, h.URL+"/api/sign-in", map[string]string{"user": "sam", "password": "x"}); got != 401 {
			t.Fatal(got)
		}
	}
	if got := post(t, c, h.URL+"/api/sign-in", map[string]string{"user": "sam", "password": "correct horse battery"}); got != 429 {
		t.Fatal("still allowed:", got)
	}
}

func TestSessionEnds(t *testing.T) {
	s, h, c := setup(t)
	now := time.Now()
	s.Now = func() time.Time { return now }
	w := httptest.NewRecorder()
	if err := s.start(w, visitor(), "1"); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(h.URL)
	c.Jar.SetCookies(u, w.Result().Cookies())
	me := func() int {
		r, err := c.Get(h.URL + "/api/me")
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	for range 3 {
		now = now.Add(20 * time.Minute)
		if me() != 200 {
			t.Fatal("ended early")
		}
	}
	now = now.Add(31 * time.Minute)
	if me() != 401 {
		t.Fatal("outlived the idle limit")
	}
}

func TestVisitorAddress(t *testing.T) {
	s := &Server{Trusted: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}
	for _, c := range [][3]string{
		{"10.0.0.2:1", "1.1.1.1, 2.2.2.2", "2.2.2.2"},
		{"10.0.0.2:1", "2.2.2.2, 10.0.0.9", "2.2.2.2"},
		{"3.3.3.3:1", "1.1.1.1", "3.3.3.3"},
		{"10.0.0.2:1", "", "10.0.0.2"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c[0]
		r.Header.Set("X-Forwarded-For", c[1])
		if got := s.ip(r); got != c[2] {
			t.Errorf("%v: %s", c, got)
		}
	}
}

func TestSingleSignOn(t *testing.T) {
	s, h, c := setup(t)
	plug := httptest.NewServer(oauthplugin.Handler(time.Now))
	defer plug.Close()
	s.Plugins = []plugin.Plugin{{ID: "oauth", URL: plug.URL}}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	email, verified, nonce := "", true, ""
	idp := &oidctest.Server{Algorithms: []string{"ES256"}, PublicKeys: []oidctest.PublicKey{{PublicKey: key.Public(), KeyID: "k", Algorithm: "ES256"}}}
	var p *httptest.Server
	p = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth":
			q := r.URL.Query()
			nonce = q.Get("nonce")
			if q.Get("code_challenge_method") != "S256" {
				t.Error("no PKCE")
			}
			http.Redirect(w, r, q.Get("redirect_uri")+"?code=c&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
		case "/token":
			raw := oidctest.SignIDToken(key, "k", "ES256", fmt.Sprintf(`{"iss":%q,"aud":"panel","sub":"s","exp":%d,"nonce":%q,"email":%q,"email_verified":%t}`, p.URL, time.Now().Add(time.Minute).Unix(), nonce, email, verified))
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"access_token":"a","token_type":"Bearer","id_token":%q}`, raw)
		default:
			idp.ServeHTTP(w, r)
		}
	}))
	defer p.Close()
	idp.SetIssuer(p.URL)

	try := func() (int, string) {
		c.Jar, _ = cookiejar.New(nil)
		res, err := c.Get(h.URL + "/auth/start/oauth")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		me, _ := c.Get(h.URL + "/api/me")
		me.Body.Close()
		return me.StatusCode, res.Request.URL.Fragment
	}
	email = "sam@x.example"
	if code, _ := try(); code != 401 {
		t.Fatal("worked while switched off")
	}
	_ = s.Store.Update(func(d *store.Data) error {
		d.Plugins = map[string]store.Plugin{"oauth": {On: true, Settings: map[string]string{"issuer": p.URL, "clientId": "panel", "clientSecret": "x"}}}
		return nil
	})
	if code, why := try(); code != 200 {
		t.Fatal(code, why)
	}
	verified = false
	if code, why := try(); code != 401 || why != "sign-in-failed-email" {
		t.Fatal("unverified email:", code, why)
	}
	verified, email = true, "stranger@x.example"
	if code, why := try(); code != 401 || why != "sign-in-failed-unknown" {
		t.Fatal("stranger:", code, why)
	}
	c.Jar, _ = cookiejar.New(nil)
	res, err := c.Get(h.URL + "/auth/callback/oauth?code=c&state=made-up")
	if err != nil || res.Request.URL.Fragment != "sign-in-failed-expired" {
		t.Fatal(err, res.Request.URL)
	}
}

func TestPluginSettings(t *testing.T) {
	s, h, c := setup(t)
	plug := httptest.NewServer(oauthplugin.Handler(time.Now))
	defer plug.Close()
	s.Plugins = []plugin.Plugin{{ID: "oauth", URL: plug.URL}}
	w := httptest.NewRecorder()
	if err := s.start(w, visitor(), "1"); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(h.URL)
	c.Jar.SetCookies(u, w.Result().Cookies())
	call := func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, h.URL+path, strings.NewReader(body))
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	saved := func() store.Plugin { return s.Store.Get().Plugins["oauth"] }
	put := func(body string) (int, string) { return call("PUT", "/api/plugins/oauth", body) }

	if code, b := call("GET", "/api/plugins", ""); code != 200 || !strings.Contains(b, `"name":"OAuth sign-in"`) || !strings.Contains(b, `"reachable":true,"on":false`) {
		t.Fatal(code, b)
	}
	if code, b := put(`{"on":false,"settings":{"issuer":"https://a.example","clientId":"id","clientSecret":"hush"}}`); code != 204 {
		t.Fatal(code, b)
	}
	if code, b := call("GET", "/api/plugins/oauth", ""); code != 200 || strings.Contains(b, "hush") || !strings.Contains(b, "/auth/callback/oauth") {
		t.Fatal("the secret was sent back:", code, b)
	}
	put(`{"on":false,"settings":{"issuer":"https://a.example","clientId":"other","clientSecret":""}}`)
	if saved().Settings["clientSecret"] != "hush" {
		t.Error("an empty secret did not keep the saved one")
	}
	put(`{"on":false,"settings":{"issuer":"https://b.example","clientId":"other","clientSecret":""}}`)
	if saved().Settings["clientSecret"] != "" {
		t.Error("the secret went to another provider")
	}
	if code, b := put(`{"on":true,"settings":{"issuer":"http://a.example","clientId":"id"}}`); code != 422 || !strings.Contains(b, "https://") || saved().On {
		t.Error("turned on over http:", code, b)
	}

	_ = s.Store.Update(func(d *store.Data) error {
		d.Plugins["oauth"] = store.Plugin{On: true, Settings: map[string]string{"issuer": "https://a.example"}}
		return nil
	})
	plug.Close()
	if code, b := call("GET", "/api/plugins", ""); code != 200 || !strings.Contains(b, `"reachable":false,"on":true`) {
		t.Error(code, b)
	}
	if code, b := put(`{"on":false}`); code != 204 || saved().On || saved().Settings["issuer"] != "https://a.example" {
		t.Error("turning off an unreachable plugin:", code, b, saved())
	}
}

func TestPageAndState(t *testing.T) {
	s, h, c := setup(t)
	get := func(path string) (*http.Response, string) {
		r, err := c.Get(h.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r, string(b)
	}
	for path, want := range map[string]string{"/": "text/html", "/app.js": "javascript", "/views.js": "javascript", "/model.js": "javascript", "/app.css": "text/css", "/ui/ui.css": "text/css", "/ui/ui.js": "javascript", "/ui/live.js": "javascript", "/overpass.woff2": "font/woff2"} {
		r, b := get(path)
		if r.StatusCode != 200 || b == "" || !strings.Contains(r.Header.Get("Content-Type"), want) || !strings.Contains(r.Header.Get("Content-Security-Policy"), "script-src 'self'") {
			t.Error(path, r.StatusCode, r.Header)
		}
	}
	if len(web.Editor) > 0 {
		for name, want := range map[string]string{"editor.js": "javascript", "editor.css": "text/css", "editor.worker.js": "javascript", "html.worker.js": "javascript", "codicon.ttf": "font/ttf"} {
			if r, b := get("/editor/" + name); r.StatusCode != 200 || len(b) < 1000 || !r.Uncompressed || !strings.Contains(r.Header.Get("Content-Type"), want) {
				t.Error(name, r.StatusCode, r.Header)
			}
		}
	}
	if r, _ := get("/api/state"); r.StatusCode != 401 {
		t.Fatal("state without signing in:", r.StatusCode)
	}

	const users = "http:\n  routers:\n    a: {rule: Host(`a.example`), service: s}\n  services:\n    s: {loadBalancer: {servers: [{url: 'http://x'}]}}\n  middlewares:\n    login: {basicAuth: {users: ['sam:$2a$secrethash']}}\n"
	if err := os.WriteFile(filepath.Join(s.Config.Dir, "a.yml"), []byte(users), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{store.Admin, store.Viewer} {
		_ = s.Store.Update(func(d *store.Data) error { d.People[0].Role = role; return nil })
		w := httptest.NewRecorder()
		if err := s.start(w, visitor(), "1"); err != nil {
			t.Fatal(err)
		}
		u, _ := url.Parse(h.URL)
		c.Jar.SetCookies(u, w.Result().Cookies())
		r, b := get("/api/state")
		if r.StatusCode != 200 || !strings.Contains(b, `"host":"a.example"`) {
			t.Fatal(r.StatusCode, b)
		}
		if strings.Contains(b, "secrethash") != (role == store.Admin) {
			t.Error("password hashes for", role)
		}
	}
	if got := post(t, c, h.URL+"/api/hash", map[string]string{"password": "x"}); got != 403 {
		t.Error("a viewer can hash:", got)
	}
}

func TestMiddlewareCode(t *testing.T) {
	for y, ok := range map[string]bool{"compress: {}": true, "compress: {}\nheaders: {frameDeny: true}": false, "- a": false} {
		if _, err := (input{YAML: y}).value("http/middlewares"); (err == nil) != ok {
			t.Errorf("%q: %v", y, err)
		}
	}
}

func TestEvents(t *testing.T) {
	s, h, c := setup(t)
	defer s.Stop()
	rules := func(name, host string) {
		y := "http:\n  routers:\n    " + name + ": {rule: Host(`" + host + "`), service: s}\n    z: {rule: Host(`z.example`), service: s}\n  services:\n    s: {loadBalancer: {servers: [{url: 'http://x'}]}}\n"
		if err := os.WriteFile(filepath.Join(s.Config.Dir, "a.yml"), []byte(y), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rules("a", "a.example")
	w := httptest.NewRecorder()
	if err := s.start(w, visitor(), "1"); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(h.URL)
	c.Jar.SetCookies(u, w.Result().Cookies())

	res, err := c.Get(h.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, 1<<20)
	next := func() string {
		for lines.Scan() {
			if d, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				return d
			}
		}
		t.Fatal("the stream ended:", lines.Err())
		return ""
	}
	first := next()
	var hello struct {
		ID    string
		State map[string]any
	}
	if err := json.Unmarshal([]byte(first), &hello); err != nil || hello.ID == "" || hello.State["draft"] == nil {
		t.Fatal(err, first)
	}
	ask := func(n int) string {
		if code := post(t, c, h.URL+"/api/events/"+hello.ID+"/sync", map[string]int{"n": n}); code != 204 {
			t.Fatal("sync:", code)
		}
		for {
			if m := next(); strings.Contains(m, fmt.Sprintf(`"sync":%d`, n)) {
				return m
			}
		}
	}
	if m := ask(1); strings.Contains(m, "a.example") {
		t.Error("sent again what had not changed:", m)
	}
	rules("a", "b.example")
	if m := ask(2); !strings.Contains(m, "b.example") || strings.Contains(m, "z.example") {
		t.Error("an edit:", m)
	}
	rules("renamed", "b.example")
	if m := ask(3); !strings.Contains(m, `"remove":["a"]`) || !strings.Contains(m, `"name":"renamed"`) || strings.Contains(m, "z.example") {
		t.Error("a rename:", m)
	}
	_ = s.Store.Update(func(d *store.Data) error { d.Sessions = map[string]store.Session{}; return nil })
	for next() != `{"gone":true}` {
	}
}

func TestSameNames(t *testing.T) {
	if !sameNames([]string{"b", "a"}, []string{"a", "b"}) || sameNames([]string{"a"}, []string{"a", "b"}) {
		t.Fatal("names compared wrongly")
	}
}

func TestOnlyAdminsChangeThings(t *testing.T) {
	s, h, _ := setup(t)
	_ = s.Store.Update(func(d *store.Data) error {
		d.People = append(d.People, store.Person{ID: "2", Name: "Vi", Email: "vi@x.example", Role: store.Viewer})
		return nil
	})
	w := httptest.NewRecorder()
	if err := s.start(w, visitor(), "2"); err != nil {
		t.Fatal(err)
	}
	call := func(method, path string) int {
		r, _ := http.NewRequest(method, h.URL+path, strings.NewReader("{}"))
		r.AddCookie(w.Result().Cookies()[0])
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	for _, x := range [][2]string{
		{"POST", "/api/config/http/routers/a"}, {"PUT", "/api/config/http/routers/a"}, {"DELETE", "/api/config/http/routers/a"},
		{"POST", "/api/certificates"}, {"DELETE", "/api/changes/http/routers/a"}, {"POST", "/api/hash"}, {"POST", "/api/yaml"},
		{"POST", "/api/apply"}, {"POST", "/api/applied/1/confirm"}, {"POST", "/api/applied/1/undo"},
		{"GET", "/api/people"}, {"PUT", "/api/settings/idle"}, {"PUT", "/api/plugins/oauth"}, {"POST", "/api/restart"},
	} {
		if got := call(x[0], x[1]); got != http.StatusForbidden {
			t.Errorf("a viewer got %d from %s %s", got, x[0], x[1])
		}
	}
	if got := call("GET", "/api/state"); got != 200 {
		t.Error("a viewer can't look:", got)
	}
	if _, why := newPerson(s.Store.Get(), "Ed", "ed@x.example", "editor"); why == "" {
		t.Error("the editor role still exists")
	}
}

func TestResetSignsOut(t *testing.T) {
	s, h, _ := setup(t)
	_ = s.Store.Update(func(d *store.Data) error {
		d.People = append(d.People, store.Person{ID: "2", Name: "Vi", Email: "vi@x.example", Role: store.Viewer, Password: "x"})
		return nil
	})
	session := func(id string) *http.Cookie {
		w := httptest.NewRecorder()
		if err := s.start(w, visitor(), id); err != nil {
			t.Fatal(err)
		}
		return w.Result().Cookies()[0]
	}
	call := func(c *http.Cookie, method, path string) int {
		r, _ := http.NewRequest(method, h.URL+path, nil)
		r.AddCookie(c)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	admin, elsewhere, vi, viToo := session("1"), session("1"), session("2"), session("2")
	if got := call(admin, "POST", "/api/people/2/reset"); got != 200 {
		t.Fatal(got)
	}
	if a, b := call(vi, "GET", "/api/me"), call(viToo, "GET", "/api/me"); a != 401 || b != 401 {
		t.Error("still signed in after a reset:", a, b)
	}
	if got := call(elsewhere, "GET", "/api/me"); got != 200 {
		t.Error("someone else was signed out:", got)
	}
	if got := call(admin, "POST", "/api/people/1/reset"); got != 200 {
		t.Fatal(got)
	}
	if a, b := call(admin, "GET", "/api/me"), call(elsewhere, "GET", "/api/me"); a != 200 || b != 401 {
		t.Error("after resetting yourself:", a, b)
	}
}

func TestOutsideIncludesServicesAndMiddlewares(t *testing.T) {
	live := &traefik.State{Items: map[string][]traefik.Item{
		"http/routers":     {{Name: "photos@docker", Provider: "docker"}, {Name: "app@file", Provider: "file"}, {Name: "api@internal", Provider: "internal"}},
		"http/services":    {{Name: "photos@docker", Provider: "docker"}, {Name: "orphan-svc@docker", Provider: "docker"}},
		"http/middlewares": {{Name: "auth@docker", Provider: "docker"}, {Name: "redirect@internal", Provider: "internal"}},
		"tcp/services":     {{Name: "db@docker", Provider: "docker"}},
		"udp/services":     {{Name: "dns@docker", Provider: "docker"}},
	}}
	got := outside(live)
	want := []string{"auth@docker", "db@docker", "dns@docker", "orphan-svc@docker", "photos@docker"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
}
