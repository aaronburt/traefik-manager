package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc/oidctest"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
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
	for range perPair {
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
	if err := s.start(w, "1"); err != nil {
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
	for range 3 { // activity keeps it alive past the idle limit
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
		{"10.0.0.2:1", "1.1.1.1, 2.2.2.2", "2.2.2.2"}, // the first one was made up by the visitor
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
		res, err := c.Get(h.URL + "/auth/start")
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
		d.SSO = store.SSO{On: true, Issuer: p.URL, ClientID: "panel", Secret: "x"}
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
	res, err := c.Get(h.URL + "/auth/callback?code=c&state=made-up")
	if err != nil || res.Request.URL.Fragment != "sign-in-failed-expired" {
		t.Fatal(err, res.Request.URL)
	}
}
