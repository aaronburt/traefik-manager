package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"
	"time"

	"github.com/aaronburt/traefik-manager/internal/alerts"
	"github.com/aaronburt/traefik-manager/internal/signins"
	"github.com/aaronburt/traefik-manager/internal/store"
)

const pass = "correct horse battery"

func signedIn(t *testing.T, s *Server, base string) *http.Client {
	t.Helper()
	w := httptest.NewRecorder()
	if err := s.start(w, visitor(), "1"); err != nil {
		t.Fatal(err)
	}
	j, _ := cookiejar.New(nil)
	u, _ := url.Parse(base)
	j.SetCookies(u, w.Result().Cookies())
	return &http.Client{Jar: j}
}

func cookiesOf(c *http.Client, base string) *http.Request {
	r := httptest.NewRequest("GET", base, nil)
	u, _ := url.Parse(base)
	for _, x := range c.Jar.Cookies(u) {
		r.AddCookie(x)
	}
	return r
}

func from(t *testing.T, c *http.Client, base, ip, user, password string) int {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"user": user, "password": password})
	r := httptest.NewRequest("POST", base+"/api/sign-in", bytes.NewReader(b))
	r.RequestURI = ""
	r.Header.Set("X-Forwarded-For", ip)
	res, err := c.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func TestStrangersCantLockOutAKnownBrowser(t *testing.T) {
	s, h, _ := setup(t)
	s.Trusted = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	mine := signedIn(t, s, h.URL)
	for i := range perAccount {
		if got := from(t, http.DefaultClient, h.URL, fmt.Sprintf("8.8.%d.1", i), "sam", "x"); got != 401 {
			t.Fatal(i, got)
		}
	}
	if got := from(t, http.DefaultClient, h.URL, "9.9.9.9", "sam", pass); got != 429 {
		t.Fatal("an attack from many addresses was not slowed:", got)
	}
	if got := from(t, mine, h.URL, "8.8.0.1", "sam", pass); got != 200 {
		t.Fatal("a known browser was locked out:", got)
	}
	for range 5 {
		from(t, mine, h.URL, "7.7.7.7", "sam", "x")
	}
	if got := from(t, mine, h.URL, "7.7.7.7", "sam", pass); got != 429 {
		t.Fatal("a known browser can guess forever:", got)
	}
	_ = s.Store.Update(func(d *store.Data) error { r := d.Rules(); r.LimitPerson = false; d.SignIn = &r; return nil })
	if got := from(t, http.DefaultClient, h.URL, "9.9.9.9", "sam", pass); got != 200 {
		t.Fatal("the limit for each person can't be turned off:", got)
	}
}

func TestKnownBrowserIsOnlyKnownForItsPerson(t *testing.T) {
	s, h, _ := setup(t)
	mine := signedIn(t, s, h.URL)
	for range 5 {
		from(t, mine, h.URL, "", "root", "x")
	}
	if got := from(t, mine, h.URL, "", "root", "x"); got != 429 {
		t.Fatal(got)
	}
	if got := from(t, mine, h.URL, "", "sam", pass); got != 200 {
		t.Fatal(got)
	}
}

func TestOneNetworkIsOneGuesser(t *testing.T) {
	s, h, _ := setup(t)
	s.Trusted = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	for i := range 5 {
		from(t, http.DefaultClient, h.URL, fmt.Sprintf("2001:db8:1:2::%d", i), "sam", "x")
	}
	if got := from(t, http.DefaultClient, h.URL, "2001:db8:1:2:ffff::9", "sam", pass); got != 429 {
		t.Fatal("the same network got more tries:", got)
	}
	if got := from(t, http.DefaultClient, h.URL, "2001:db8:1:3::1", "sam", pass); got != 200 {
		t.Fatal("a neighbour was stopped:", got)
	}
}

func TestPasskeysWorkWhilePasswordsAreStopped(t *testing.T) {
	s, h, _, v := passkeySetup(t)
	for i := range 40 {
		from(t, http.DefaultClient, h.URL, "", fmt.Sprint("passkey", i%8), "x")
	}
	if got := from(t, http.DefaultClient, h.URL, "", "sam", pass); got != 429 {
		t.Fatal(got)
	}
	j, _ := cookiejar.New(nil)
	if got, _ := v.signIn(t, h.URL, &http.Client{Jar: j}); got != 200 {
		t.Fatal("passkeys were stopped too:", got)
	}
	if s.SignIns.List(s.Now(), 30)[0].Why != stopped {
		t.Fatal("the stop is not listed")
	}
}

func TestFailedSignInsAreListed(t *testing.T) {
	s, h, _ := setup(t)
	mine := signedIn(t, s, h.URL)
	from(t, http.DefaultClient, h.URL, "", "Sam", "x")
	from(t, http.DefaultClient, h.URL, "", "root", "x")
	half := map[string]string{}
	call(t, http.DefaultClient, "POST", h.URL+"/api/sign-in", "", map[string]string{"user": "sam", "password": pass}, &half)
	call(t, http.DefaultClient, "POST", h.URL+"/api/sign-in/code", "", map[string]string{"token": half["token"], "code": "x"}, nil)
	var l []signins.Attempt
	if got := call(t, mine, "GET", h.URL+"/api/sign-ins", "", nil, &l); got != 200 || len(l) != 3 {
		t.Fatal(got, l)
	}
	if l[0].Why != wrongCode || l[0].Name != "sam@x.example" || l[1].Name != "root" || l[1].Known || l[2].Name != "sam" || !l[2].Known || l[2].Address != "127.0.0.1" {
		t.Fatal(l)
	}
	if got := call(t, mine, "PUT", h.URL+"/api/settings/sign-in", "", map[string]any{"keepDays": 0}, nil); got != 204 {
		t.Fatal(got)
	}
	from(t, http.DefaultClient, h.URL, "", "root", "x")
	if l := s.SignIns.List(s.Now(), 30); len(l) != 0 {
		t.Fatal("kept while off", l)
	}
	if r := s.Store.Get().Rules(); r.Tries != 5 || !r.Remember {
		t.Fatal("changing one rule changed others", r)
	}
	if got := call(t, mine, "PUT", h.URL+"/api/settings/sign-in", "", map[string]any{"tries": 0}, nil); got != 422 {
		t.Fatal(got)
	}
	_ = s.Store.Update(func(d *store.Data) error { d.People[0].Role = store.Viewer; return nil })
	if got := call(t, mine, "GET", h.URL+"/api/sign-ins", "", nil, nil); got != 403 {
		t.Fatal("a viewer saw them:", got)
	}
}

func TestBurstOfFailedSignInsIsAProblem(t *testing.T) {
	s, _, _ := setup(t)
	look := func() alerts.Look { l := alerts.Look{}; s.signInProblems(&l); return l }
	for range 19 {
		s.missed("8.8.8.8", "sam", "1", wrongPassword)
	}
	if len(look().Problems) != 0 {
		t.Fatal("too soon")
	}
	s.missed("9.9.9.9", "sam", "1", wrongPassword)
	if l := look(); len(l.Problems) != 1 || l.Problems[0].Text != "20 in the last 15 minutes, from 2 addresses. Most came from 8.8.8.8." {
		t.Fatal(l)
	}
	_ = s.Store.Update(func(d *store.Data) error { r := d.Rules(); r.AlertAfter = 0; d.SignIn = &r; return nil })
	if l := look(); len(l.Problems) != 0 || !l.Known[signInsKey] {
		t.Fatal(l)
	}
}

type sessionList struct {
	Sessions []sessionInfo
	Phones   int
	Password bool
}

func TestEndingSessions(t *testing.T) {
	s, h, _ := setup(t)
	a, b, c := signedIn(t, s, h.URL), signedIn(t, s, h.URL), signedIn(t, s, h.URL)
	phone := paired(t, s, h.URL, signedIn(t, s, h.URL))
	_ = s.Store.Update(func(d *store.Data) error {
		d.People = append(d.People, store.Person{ID: "2", Name: "Vi", Email: "vi@x.example", Role: store.Viewer})
		d.Sessions["0123456789abcdef-other"] = store.Session{Person: "2", Created: time.Now(), Seen: time.Now()}
		return nil
	})
	me := func(c *http.Client, token string) int { return call(t, c, "GET", h.URL+"/api/me", token, nil, nil) }
	var l sessionList
	call(t, b, "GET", h.URL+"/api/sessions", "", nil, &l)
	if len(l.Sessions) < 4 || !l.Sessions[0].Current || l.Sessions[0].Agent == "" || l.Phones != 1 || !l.Password {
		t.Fatal(l)
	}
	if got := call(t, a, "DELETE", h.URL+"/api/sessions/"+l.Sessions[0].ID, "", nil, nil); got != 204 || me(b, "") != 401 || me(a, "") != 200 {
		t.Fatal("ending one:", got, me(b, ""), me(a, ""))
	}
	if got := from(t, b, h.URL, "", "sam", "x"); got != 401 || s.browser(cookiesOf(b, h.URL), s.Store.Get(), "1") != "" {
		t.Fatal("an ended browser is still known")
	}
	if got := call(t, a, "DELETE", h.URL+"/api/sessions/0123456789abcdef", "", nil, nil); got != 422 {
		t.Fatal("ended someone else's:", got)
	}
	if got := call(t, a, "POST", h.URL+"/api/sessions/end", "", map[string]bool{}, nil); got != 204 || me(c, "") != 401 || me(a, "") != 200 || me(http.DefaultClient, phone) != 200 {
		t.Fatal("ending the others:", got)
	}
	if got := call(t, a, "POST", h.URL+"/api/sessions/end", "", map[string]bool{"here": true, "phones": true}, nil); got != 204 || me(a, "") != 401 || me(http.DefaultClient, phone) != 401 {
		t.Fatal("ending all:", got)
	}
	if _, ok := s.Store.Get().Sessions["0123456789abcdef-other"]; !ok {
		t.Fatal("someone else was signed out")
	}
}

func TestChangingThePassword(t *testing.T) {
	s, h, _ := setup(t)
	a, b := signedIn(t, s, h.URL), signedIn(t, s, h.URL)
	phone := paired(t, s, h.URL, signedIn(t, s, h.URL))
	me := func(c *http.Client, token string) int { return call(t, c, "GET", h.URL+"/api/me", token, nil, nil) }
	change := func(old, next string) int {
		return call(t, a, "POST", h.URL+"/api/password", "", map[string]string{"current": old, "password": next}, nil)
	}
	if change("wrong", "another horse battery") != 422 || change(pass, "short") != 422 || me(b, "") != 200 {
		t.Fatal("a bad change went through")
	}
	if got := change(pass, "another horse battery"); got != 204 {
		t.Fatal(got)
	}
	if me(a, "") != 200 || me(b, "") != 401 || me(http.DefaultClient, phone) != 200 {
		t.Fatal(me(a, ""), me(b, ""), me(http.DefaultClient, phone))
	}
	if from(t, a, h.URL, "", "sam", pass) != 401 || from(t, a, h.URL, "", "sam", "another horse battery") != 200 {
		t.Fatal("the old password still works")
	}
	for range 5 {
		change("wrong", "another horse battery")
	}
	if got := change("another horse battery", pass); got != 429 {
		t.Fatal("the current password can be guessed:", got)
	}
}

func TestHiddenAddresses(t *testing.T) {
	s := &Server{Trusted: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}
	for _, c := range [][4]string{
		{"10.0.0.2:1", "8.8.8.8", "", ""},
		{"10.0.0.2:1", "192.168.1.4", "", ""},
		{"172.18.0.2:1", "8.8.8.8", "", "untrusted"},
		{"10.0.0.2:1", "172.18.0.1", "", "docker"},
		{"10.0.0.2:1", "104.16.0.1", "8.8.8.8", "proxy"},
		{"10.0.0.2:1", "8.8.8.8", "8.8.8.8", ""},
		{"10.0.0.2:1", "2001:db8::1", "", ""},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c[0]
		r.Header.Set("X-Forwarded-For", c[1])
		r.Header.Set("Cf-Connecting-Ip", c[2])
		if got := s.address(r); got.Problem != c[3] {
			t.Errorf("%v: %+v", c, got)
		}
	}
}
