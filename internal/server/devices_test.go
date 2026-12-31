package server

import (
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
)

func call(t *testing.T, c *http.Client, method, u, token string, in, out any) int {
	t.Helper()
	b := []byte{}
	if in != nil {
		b, _ = json.Marshal(in)
	}
	req, _ := http.NewRequest(method, u, strings.NewReader(string(b)))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		_ = json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

func paired(t *testing.T, s *Server, base string, browser *http.Client) string {
	t.Helper()
	w, c := &cookies{}, map[string]string{}
	if err := s.start(w, visitor(), "1"); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(base)
	browser.Jar.SetCookies(u, (&http.Response{Header: w.Header()}).Cookies())
	if got := call(t, browser, "POST", base+"/api/devices/pair", "", nil, &c); got != 200 {
		t.Fatal(got)
	}
	link, err := url.Parse(c["link"])
	if err != nil || link.Query().Get("server") != base {
		t.Fatal("bad link", c["link"])
	}
	claim, out := map[string]string{"code": link.Query().Get("code"), "name": "Pixel"}, map[string]string{}
	if got := call(t, http.DefaultClient, "POST", base+"/api/devices/claim", "", claim, &out); got != 200 || out["token"] == "" {
		t.Fatal(got, out)
	}
	if got := call(t, http.DefaultClient, "POST", base+"/api/devices/claim", "", claim, nil); got != 401 {
		t.Fatal("a code worked twice:", got)
	}
	return out["token"]
}

type cookies struct{ h http.Header }

func (c *cookies) Header() http.Header {
	if c.h == nil {
		c.h = http.Header{}
	}
	return c.h
}
func (c *cookies) Write(b []byte) (int, error) { return len(b), nil }
func (c *cookies) WriteHeader(int)             {}

func TestPhoneStaysSignedInUntilRemoved(t *testing.T) {
	s, h, browser := setup(t)
	now := time.Now()
	s.Now = func() time.Time { return now }
	token := paired(t, s, h.URL, browser)
	me := func() int { return call(t, http.DefaultClient, "GET", h.URL+"/api/me", token, nil, nil) }
	now = now.Add(48 * time.Hour)
	if me() != 200 {
		t.Fatal("ended like a browser session")
	}
	var list []deviceInfo
	call(t, http.DefaultClient, "GET", h.URL+"/api/devices", token, nil, &list)
	if len(list) != 1 || !list[0].Current || list[0].Name != "Pixel" {
		t.Fatal(list)
	}
	if got := call(t, http.DefaultClient, "DELETE", h.URL+"/api/devices/"+list[0].ID, token, nil, nil); got != 204 {
		t.Fatal(got)
	}
	if me() != 401 {
		t.Fatal("still signed in")
	}
	token = paired(t, s, h.URL, browser)
	now = now.Add(deviceIdle + time.Hour)
	if me() != 401 {
		t.Fatal("an unused phone stayed signed in")
	}
}

func TestResetSignsPhonesOut(t *testing.T) {
	s, h, browser := setup(t)
	token := paired(t, s, h.URL, browser)
	_ = s.Store.Update(func(d *store.Data) error { d.DropSessions("1", ""); return nil })
	if got := call(t, http.DefaultClient, "GET", h.URL+"/api/me", token, nil, nil); got != 401 {
		t.Fatal(got)
	}
}

func TestSignInFromThePhone(t *testing.T) {
	s, h, _ := setup(t)
	half := map[string]string{}
	call(t, http.DefaultClient, "POST", h.URL+"/api/sign-in", "", map[string]string{"user": "sam", "password": "correct horse battery"}, &half)
	code := totp(t, s.Store.Get().People[0].TOTP, time.Now())
	out := map[string]string{}
	if got := call(t, http.DefaultClient, "POST", h.URL+"/api/sign-in/code", "", map[string]string{"token": half["token"], "code": code, "device": "Pixel"}, &out); got != 200 || out["token"] == "" {
		t.Fatal(got, out)
	}
	if got := call(t, http.DefaultClient, "GET", h.URL+"/api/me", out["token"], nil, nil); got != 200 {
		t.Fatal(got)
	}
}

func TestOnlyAdminPhonesGetAlerts(t *testing.T) {
	s, h, browser := setup(t)
	token := paired(t, s, h.URL, browser)
	key, _ := ecdh.P256().GenerateKey(rand.Reader)
	b := base64.RawURLEncoding
	push := store.Push{URL: "https://ntfy.example/up1", P256dh: b.EncodeToString(key.PublicKey().Bytes()), Auth: b.EncodeToString(make([]byte, 16))}
	if got := call(t, http.DefaultClient, "PUT", h.URL+"/api/devices/current/push", token, push, nil); got != 204 {
		t.Fatal(got)
	}
	if got := call(t, http.DefaultClient, "POST", h.URL+"/api/devices/current/mute", token, map[string]any{"key": "route|http|a@file", "minutes": 60}, nil); got != 204 {
		t.Fatal(got)
	}
	hooks := s.Hooks()
	if len(hooks) != 1 || hooks[0].URL != push.URL || len(hooks[0].Muted) != 1 {
		t.Fatal(hooks)
	}
	_ = s.Store.Update(func(d *store.Data) error { d.People[0].Role = store.Viewer; return nil })
	if len(s.Hooks()) != 0 {
		t.Fatal("a viewer's phone would get alerts")
	}
}

func totp(t *testing.T, secret string, at time.Time) string {
	k, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	m := hmac.New(sha1.New, k)
	_ = binary.Write(m, binary.BigEndian, at.Unix()/30)
	h := m.Sum(nil)
	n := binary.BigEndian.Uint32(h[h[len(h)-1]&15:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1000000)
}

func TestPhoneNeedsAFreshCodeToAddAnotherWayIn(t *testing.T) {
	s, h, browser := setup(t)
	now := time.Now()
	s.Now = func() time.Time { return now }
	token := paired(t, s, h.URL, browser)
	ask := func(path string, body map[string]any) int {
		return call(t, http.DefaultClient, "POST", h.URL+path, token, body, nil)
	}
	password := func(code string) int {
		return ask("/api/password", map[string]any{"current": "correct horse battery", "password": "a much better password", "code": code})
	}
	if got := ask("/api/devices/pair", map[string]any{"code": "000000x"}); got != 422 {
		t.Fatal("paired with a wrong code:", got)
	}
	code := totp(t, s.Store.Get().People[0].TOTP, now)
	if got := ask("/api/devices/pair", map[string]any{"code": code}); got != 200 {
		t.Fatal(got)
	}
	if got := password(code); got != 422 {
		t.Fatal("a code worked twice:", got)
	}
	now = now.Add(time.Minute)
	if got := password(totp(t, s.Store.Get().People[0].TOTP, now)); got != 204 {
		t.Fatal(got)
	}
	if got := call(t, http.DefaultClient, "GET", h.URL+"/api/me", token, nil, nil); got != 200 {
		t.Fatal("the phone that changed the password was signed out:", got)
	}
}

func TestAppPasskeyTrust(t *testing.T) {
	s, h, _ := setup(t)
	links := func() int {
		return call(t, http.DefaultClient, "GET", h.URL+"/.well-known/assetlinks.json", "", nil, nil)
	}
	if got := links(); got != 404 {
		t.Fatal(got)
	}
	cert, err := ParseAppCert(strings.Repeat("AB:", 31) + "AB")
	if err != nil {
		t.Fatal(err)
	}
	s.AppCert = cert
	var out []map[string]any
	if got := call(t, http.DefaultClient, "GET", h.URL+"/.well-known/assetlinks.json", "", nil, &out); got != 200 || len(out) != 1 {
		t.Fatal(got, out)
	}
	if !strings.Contains(fmt.Sprint(out), "io.github.aaronburt.traefikmanager") {
		t.Fatal(out)
	}
	if _, err := ParseAppCert("abcd"); err == nil {
		t.Fatal("a short fingerprint was taken")
	}
}
