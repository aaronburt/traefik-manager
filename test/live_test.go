//go:build live

// Package test runs the manager against a real Traefik in Docker:
//
//	go test -tags live ./test -traefik v3.8
//
// It needs Docker and the free ports 18000, 18443 and 18080.
package test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"math/big"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/restart"
	"github.com/aaronburt/traefik-manager/internal/server"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
)

var (
	tag = flag.String("traefik", "v3.8", "Traefik image tag")
	// Old Traefik releases can't talk to a new Docker.
	labels = flag.Bool("labels", true, "check routes from Docker labels too")
)

const static = `entryPoints:
  web:
    address: ":18000"
  websecure:
    address: ":18443"
  traefik:
    address: "127.0.0.1:18080"
api:
  insecure: true
  dashboard: false
providers:
  file:
    directory: /etc/traefik/dynamic
  docker:
    exposedByDefault: false
log:
  level: INFO
certificatesResolvers:
  letsencrypt-dns:
    acme: {email: a@b.example, storage: /tmp/acme.json, caServer: "https://127.0.0.1:1/dir", dnsChallenge: {provider: manual}}
`

const dynamic = `# Written by hand
http:
  routers:
    # the shop
    shop:   # main storefront
      rule: "Host(` + "`shop.test`" + `)"
      entryPoints: [web]
      service: shop
    panel:
      rule: "Host(` + "`panel.test`" + `)"
      service: panel
      entryPoints:
      - web

  services:
    shop:
      loadBalancer:
        servers:
          - url: "%s"   # first
    panel:
      loadBalancer:
        servers:
          - url: "%s"

  middlewares:
    login:
      basicAuth:
        users: ["sam:$apr1$x$y"]
`

type client struct {
	t    *testing.T
	base string
	c    *http.Client
}

func (c *client) do(method, path string, body, out any) int {
	c.t.Helper()
	var b io.Reader
	ct := "application/json"
	switch x := body.(type) {
	case nil:
	case *bytes.Buffer:
		b = x
	default:
		j, _ := json.Marshal(body)
		b = bytes.NewReader(j)
	}
	req, _ := http.NewRequest(method, c.base+path, b)
	if x, ok := body.(*bytes.Buffer); ok {
		ct = "multipart/form-data; boundary=" + strings.TrimPrefix(strings.SplitN(x.String(), "\r\n", 2)[0], "--")
	}
	req.Header.Set("Content-Type", ct)
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if s, ok := out.(*string); ok {
		*s = string(raw)
	} else if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, raw)
		}
	}
	return res.StatusCode
}

// want fails the test unless the call answers with code.
func (c *client) want(code int, method, path string, body, out any) {
	c.t.Helper()
	var raw string
	if got := c.do(method, path, body, &raw); got != code {
		c.t.Fatalf("%s %s: got %d, want %d: %s", method, path, got, code, raw)
	}
	if out != nil {
		if s, ok := out.(*string); ok {
			*s = raw
		} else if err := json.Unmarshal([]byte(raw), out); err != nil {
			c.t.Fatal(err, raw)
		}
	}
}

// visit asks Traefik for a page and returns what the backend said.
func visit(host, path string) string {
	req, _ := http.NewRequest("GET", "http://127.0.0.1:18000"+path, nil)
	req.Host = host
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err.Error()
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return strings.TrimSpace(string(b))
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for range 60 {
		if f() {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("never happened: " + what)
}

func docker(t *testing.T, args ...string) string {
	t.Helper()
	b, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %v: %v %s", args, err, b)
	}
	return strings.TrimSpace(string(b))
}

func pair(t *testing.T, name string) (cert, key []byte) {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), DNSNames: []string{name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(90 * 24 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	kb, _ := x509.MarshalPKCS8PrivateKey(k)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb})
}

func form(cert, key []byte, replace string) *bytes.Buffer {
	b := &bytes.Buffer{}
	w := multipart.NewWriter(b)
	f, _ := w.CreateFormFile("certificate", "a.crt")
	_, _ = f.Write(cert)
	f, _ = w.CreateFormFile("key", "a.key")
	_, _ = f.Write(key)
	_ = w.WriteField("replace", replace)
	w.Close()
	return b
}

type m = map[string]any

// signUp follows a setup link and leaves the client signed in.
func signUp(c *client, link string, extra m) string {
	token := link[strings.Index(link, "#setup-")+7:]
	var s struct{ Secret, QR string }
	c.want(200, "POST", "/api/setup/start", m{"token": token}, &s)
	body := m{"token": token, "password": "correct horse battery", "code": auth.Code(s.Secret, time.Now())}
	for k, v := range extra {
		body[k] = v
	}
	c.want(200, "POST", "/api/setup/finish", body, nil)
	return s.Secret
}

func TestLive(t *testing.T) {
	dir := t.TempDir()
	dyn := filepath.Join(dir, "dynamic")
	_ = os.Mkdir(dyn, 0o755)
	_ = os.Chmod(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "traefik.yml"), []byte(static), 0o644)

	say := func(s string) *httptest.Server {
		x := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, s, r.URL.Path) }))
		t.Cleanup(x.Close)
		return x
	}
	one, two := say("one"), say("two")

	st, err := store.Open(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	mgr := &config.Manager{Dir: dyn, TraefikDir: "/etc/traefik/dynamic", DefaultFile: "manager.yml", Store: st, ConfirmTime: 4 * time.Second, LandTime: 10 * time.Second,
		Traefik: &traefik.Client{Base: "http://127.0.0.1:18080", HTTP: http.DefaultClient}}
	public, _ := url.Parse("http://panel.test:18000")
	sock := filepath.Join(dir, "restarter.sock")
	srv := &server.Server{Config: mgr, Store: st, PublicURL: public, StaticFile: filepath.Join(dir, "traefik.yml"), LogFile: filepath.Join(dir, "none.log"), RestartSocket: sock}
	api := httptest.NewServer(srv.Handler())
	defer api.Close()

	hand := filepath.Join(dyn, "hand.yml")
	original := fmt.Sprintf(dynamic, one.URL, api.URL)
	_ = os.WriteFile(hand, []byte(original), 0o644)
	file := func() string { b, _ := os.ReadFile(hand); return string(b) }

	name := "tm-live-" + strings.ReplaceAll(*tag, ".", "-")
	_ = exec.Command("docker", "rm", "-f", name, name+"-label").Run()
	docker(t, "run", "-d", "--name", name, "--network", "host", "-v", dir+"/traefik.yml:/etc/traefik/traefik.yml:ro", "-v", dyn+":/etc/traefik/dynamic:ro",
		"-v", "/var/run/docker.sock:/var/run/docker.sock:ro", "traefik:"+*tag)
	docker(t, "run", "-d", "--name", name+"-label", "-l", "traefik.enable=true", "-l", "traefik.http.routers.hello.rule=Host(`hello.test`)", "-l", "traefik.http.routers.hello.entrypoints=web", "traefik/whoami")
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(docker(t, "logs", "--tail", "40", name))
		}
		_ = exec.Command("docker", "rm", "-f", name, name+"-label").Run()
	})
	go func() { _ = restart.Serve(sock, "/var/run/docker.sock", name) }()
	eventually(t, "Traefik starts", func() bool { return visit("shop.test", "/") == "one/" })

	newClient := func(base string) *client {
		j, _ := cookiejar.New(nil)
		return &client{t, base, &http.Client{Jar: j}}
	}
	c := newClient(api.URL)
	c.want(401, "GET", "/api/overview", nil, nil)

	// The first admin, then a normal sign-in.
	secret := signUp(c, srv.FirstSetup(), m{"name": "Sam", "email": "sam@x.example"})
	c.want(200, "GET", "/api/me", nil, nil)
	c.want(204, "POST", "/api/sign-out", nil, nil)
	c.want(401, "GET", "/api/me", nil, nil)
	c.want(401, "POST", "/api/sign-in", m{"user": "sam", "password": "wrong"}, nil)
	var half struct{ Token string }
	c.want(200, "POST", "/api/sign-in", m{"user": "Sam@x.example", "password": "correct horse battery"}, &half)
	c.want(401, "GET", "/api/me", nil, nil)
	c.want(401, "POST", "/api/sign-in/code", m{"token": half.Token, "code": auth.Code(secret, time.Now().Add(-time.Hour))}, nil)
	c.want(200, "POST", "/api/sign-in/code", m{"token": half.Token, "code": auth.Code(secret, time.Now().Add(30*time.Second))}, nil)

	// What Traefik says.
	var o struct {
		Connected   bool
		Version     string
		EntryPoints []traefik.EntryPoint
		Resolvers   []struct{ Name, Challenge string }
	}
	c.want(200, "GET", "/api/overview", nil, &o)
	if !o.Connected || !strings.HasPrefix(o.Version, "3.") || len(o.EntryPoints) != 3 || len(o.Resolvers) != 1 || o.Resolvers[0].Challenge != "dns" {
		t.Fatalf("overview: %+v", o)
	}
	t.Log("Traefik", o.Version)
	if *labels {
		var hello struct {
			Source, ReadOnly string
			Status           struct{ Level string }
		}
		eventually(t, "the Docker route shows", func() bool { return c.do("GET", "/api/config/http/routers/hello@docker", nil, &hello) == 200 })
		if hello.Source != "docker" || hello.ReadOnly == "" || hello.Status.Level != "ok" {
			t.Fatalf("docker route: %+v", hello)
		}
		c.want(422, "DELETE", "/api/config/http/routers/hello@docker", nil, nil)
	}

	// Refusals: a misspelled setting, a bad rule, a missing service, a name in use.
	r := "/api/config/http/routers/"
	lb := func(u string) m { return m{"loadBalancer": m{"servers": []m{{"url": u}}}} }
	good := m{"service": "shop", "entryPoints": []string{"web"}, "rule": "Host(`new.test`)"}
	for want, body := range map[string]m{
		"entryPoint":              {"definition": m{"service": "shop", "rule": "Host(`a`)", "entryPoint": []string{"web"}}},
		"Hots":                    {"definition": m{"service": "shop", "rule": "Hots(`a`)"}},
		"nope":                    {"definition": m{"service": "nope", "rule": "Host(`a`)"}},
		"lost":                    {"definition": m{"service": "shop", "rule": "Host(`a`)", "entryPoints": []string{"lost"}}},
		"fields above":            {"definition": good, "extra": "service: x"},
		"Line 1|line 1|yaml|YAML": {"yaml": "a: [1"},
	} {
		var raw string
		c.want(422, "POST", r+"new", body, &raw)
		ok := false
		for _, w := range strings.Split(want, "|") {
			ok = ok || strings.Contains(raw, w)
		}
		if !ok {
			t.Errorf("wanted %q in %s", want, raw)
		}
	}
	if traefik.Minor(o.Version) < 8 {
		var raw string
		c.want(422, "POST", r+"new", m{"definition": good, "extra": "respondingTimeouts: {readTimeout: 5s}"}, &raw)
		if !strings.Contains(raw, "needs Traefik 3.8") {
			t.Error(raw)
		}
	}
	c.want(409, "POST", r+"shop", m{"definition": good}, nil)
	c.want(409, "DELETE", "/api/config/http/services/shop", nil, nil)
	if file() != original {
		t.Fatal("a refused change reached the file")
	}

	// A change waits until it is applied, then only its own line differs.
	c.want(200, "PUT", r+"shop", m{"definition": m{"service": "shop", "entryPoints": []string{"web"}}, "addresses": []m{{"host": "store.test", "match": "prefix", "path": "/a"}}}, nil)
	c.want(200, "POST", "/api/config/http/services/two", m{"definition": lb(two.URL)}, nil)
	c.want(200, "POST", r+"two", m{"definition": m{"service": "two", "entryPoints": []string{"web"}}, "addresses": []m{{"host": "two.test", "match": "all"}}, "extra": "priority: 77\n"}, nil)
	if visit("shop.test", "/") != "one/" || file() != original {
		t.Fatal("a saved change took effect before it was applied")
	}
	var tested struct{ Matches []struct{ Name string } }
	c.want(200, "POST", "/api/test-address", m{"url": "http://store.test/a/b"}, &tested)
	if len(tested.Matches) != 1 || tested.Matches[0].Name != "shop" {
		t.Fatalf("test address: %+v", tested)
	}
	var res config.Result
	c.want(200, "POST", "/api/apply", nil, &res)
	if !res.Landed || len(res.Problems) > 0 || res.ConfirmBy != nil || res.Applied != 3 {
		t.Fatalf("apply: %+v", res)
	}
	if want := strings.Replace(original, "Host(`shop.test`)", "Host(`store.test`) && PathPrefix(`/a`)", 1); file() != want {
		t.Fatalf("file:\n%s", file())
	}
	if a, b, d := visit("store.test", "/a"), visit("two.test", "/"), visit("shop.test", "/"); a != "one/a" || b != "two/" || !strings.Contains(d, "404") {
		t.Fatal(a, b, d)
	}
	c.want(204, "POST", "/api/applied/"+res.ID+"/undo", nil, nil)
	if file() != original {
		t.Fatal("undo left a trace")
	}
	eventually(t, "undo reaches Traefik", func() bool {
		return visit("shop.test", "/") == "one/" && strings.Contains(visit("two.test", "/"), "404")
	})

	// An edit made by hand meanwhile is never overwritten.
	c.want(200, "PUT", "/api/config/http/services/shop", m{"definition": lb(two.URL)}, nil)
	_ = os.WriteFile(hand, []byte(strings.Replace(original, one.URL, one.URL+"/", 1)), 0o644)
	c.want(409, "POST", "/api/apply", nil, nil)
	_ = os.WriteFile(hand, []byte(original), 0o644)
	c.want(204, "DELETE", "/api/changes/http/services/shop", nil, nil)

	// A change to the manager's own route is undone unless it is confirmed.
	p := newClient(api.URL)
	p.c.Jar = c.c.Jar
	panel := m{"definition": m{"service": "panel", "entryPoints": []string{"web"}, "rule": "Host(`moved.test`)"}}
	c.want(200, "PUT", r+"panel", panel, nil)
	c.want(200, "POST", "/api/apply", nil, &res)
	if res.ConfirmBy == nil || visit("moved.test", "/healthz") != "" {
		t.Fatalf("own route: %+v %q", res, visit("moved.test", "/healthz"))
	}
	eventually(t, "the unconfirmed change is undone", func() bool { return file() == original })
	c.want(200, "PUT", r+"panel", panel, nil)
	c.want(200, "POST", "/api/apply", nil, &res)
	c.want(204, "POST", "/api/applied/"+res.ID+"/confirm", nil, nil)
	time.Sleep(4500 * time.Millisecond)
	if file() == original {
		t.Fatal("a confirmed change was undone")
	}
	c.want(204, "POST", "/api/applied/"+res.ID+"/undo", nil, nil)

	// An uploaded certificate is served, and so is its replacement.
	served := func() string {
		x, err := tls.DialWithDialer(&net.Dialer{Timeout: time.Second}, "tcp", "127.0.0.1:18443", &tls.Config{ServerName: "tls.test", InsecureSkipVerify: true})
		if err != nil {
			return err.Error()
		}
		defer x.Close()
		return x.ConnectionState().PeerCertificates[0].SerialNumber.String()
	}
	id := ""
	for range 2 {
		cert, key := pair(t, "tls.test")
		_, other := pair(t, "tls.test")
		c.want(422, "POST", "/api/certificates", form(cert, other, id), nil)
		var up struct{ ID string }
		c.want(201, "POST", "/api/certificates", form(cert, key, id), &up)
		c.want(200, "POST", "/api/apply", nil, &res)
		if !res.Landed {
			t.Fatalf("certificate: %+v", res)
		}
		b, _ := pem.Decode(cert)
		x, _ := x509.ParseCertificate(b.Bytes)
		eventually(t, "the certificate is served", func() bool { return served() == x.SerialNumber.String() })
		id = up.ID
	}
	var certs []struct {
		ID, Source, Error string
		Domains           []string
	}
	c.want(200, "GET", "/api/certificates", nil, &certs)
	found := 0
	for _, x := range certs {
		if len(x.Domains) == 1 && x.Domains[0] == "tls.test" {
			found++
			if x.ID != id || x.Source != "file" || x.Error != "" {
				t.Errorf("certificate: %+v", x)
			}
		}
	}
	if found != 1 {
		t.Errorf("certificates: %+v", certs)
	}

	// A viewer can look, without credentials, and change nothing.
	var added struct{ ID, SetupLink string }
	c.want(201, "POST", "/api/people", m{"name": "Vi", "email": "vi@x.example", "role": "viewer"}, &added)
	v := newClient(api.URL)
	signUp(v, added.SetupLink, nil)
	var raw string
	v.want(200, "GET", "/api/config/http/middlewares", nil, &raw)
	if strings.Contains(raw, "apr1") || !strings.Contains(raw, "login") {
		t.Fatal(raw)
	}
	for _, x := range [][2]string{{"POST", "/api/apply"}, {"POST", "/api/restart"}, {"GET", "/api/people"}, {"GET", "/api/settings"}, {"DELETE", r + "shop"}} {
		v.want(403, x[0], x[1], nil, nil)
	}
	c.want(422, "PATCH", "/api/people/"+st.Get().People[0].ID, m{"role": "viewer"}, nil)
	c.want(204, "DELETE", "/api/people/"+added.ID, nil, nil)
	v.want(401, "GET", "/api/me", nil, nil)
	req, _ := http.NewRequest("POST", api.URL+"/api/apply", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if x, _ := c.c.Do(req); x.StatusCode != 403 {
		t.Fatal("another site could apply changes:", x.StatusCode)
	}

	// Restarting is refused while a file is broken, since routes would be lost.
	started := docker(t, "inspect", "-f", "{{.State.StartedAt}}", name)
	broken := filepath.Join(dyn, "broken.yml")
	_ = os.WriteFile(broken, []byte("http:\n  routers:\n    x: {rul: a}\n"), 0o644)
	c.want(409, "POST", "/api/restart", nil, &raw)
	if !strings.Contains(raw, "broken.yml") {
		t.Fatal(raw)
	}
	c.want(200, "GET", "/api/notifications", nil, &raw)
	if !strings.Contains(raw, "broken.yml is broken") {
		t.Fatal(raw)
	}
	_ = os.Remove(broken)
	c.want(202, "POST", "/api/restart", nil, nil)
	var again struct{ State, Error string }
	eventually(t, "the restart finishes", func() bool {
		c.want(200, "GET", "/api/restart", nil, &again)
		return again.State != "restarting"
	})
	if again.State != "running" {
		t.Fatal(again)
	}
	if docker(t, "inspect", "-f", "{{.State.StartedAt}}", name) == started {
		t.Fatal("Traefik did not restart")
	}
	eventually(t, "routes are back", func() bool { return visit("shop.test", "/") == "one/" })

	// Deleting everything leaves files that Traefik still loads.
	for _, x := range []string{"routers/shop", "routers/panel", "middlewares/login", "services/shop", "services/panel"} {
		c.want(204, "DELETE", "/api/config/http/"+x, nil, nil)
	}
	c.want(200, "POST", "/api/apply", nil, &res)
	if !res.Landed || file() != "# Written by hand\n" {
		t.Fatalf("%+v\n%s", res, file())
	}
	eventually(t, "the route is gone", func() bool { return strings.Contains(visit("shop.test", "/"), "404") })
}
