package server

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"

	"github.com/aaronburt/traefik-manager/internal/store"
)

var raw64 = base64.RawURLEncoding

type vault struct {
	key    *ecdsa.PrivateKey
	id     []byte
	user   string
	origin string
	flags  byte
	count  uint32
	host   string
}

func newVault(origin string) *vault {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	return &vault{key: k, id: id, origin: origin, flags: 0x1d}
}

func (v *vault) signed(extra []byte) []byte {
	name := v.host
	if name == "" {
		u, _ := url.Parse(v.origin)
		name = u.Hostname()
	}
	h := sha256.Sum256([]byte(name))
	flags := v.flags
	if extra != nil {
		flags |= 0x40
	}
	b := binary.BigEndian.AppendUint32(append(h[:], flags), v.count)
	return append(b, extra...)
}

func (v *vault) client(kind, challenge string) []byte {
	b, _ := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": v.origin, "crossOrigin": false})
	return b
}

func (v *vault) wrap(response map[string]any) map[string]any {
	id := raw64.EncodeToString(v.id)
	return map[string]any{"id": id, "rawId": id, "type": "public-key", "clientExtensionResults": map[string]any{}, "response": response}
}

func (v *vault) create(t *testing.T, o map[string]any) map[string]any {
	t.Helper()
	pub, err := v.key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	cose, _ := webauthncbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: pub[1:33], -3: pub[33:]})
	aaguid, _ := hex.DecodeString("d548826e79b4db40a3d811116f7e8349")
	extra := append(aaguid, 0, byte(len(v.id)))
	extra = append(append(extra, v.id...), cose...)
	object, _ := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": v.signed(extra)})
	v.user = o["user"].(map[string]any)["id"].(string)
	return v.wrap(map[string]any{"clientDataJSON": raw64.EncodeToString(v.client("webauthn.create", o["challenge"].(string))), "attestationObject": raw64.EncodeToString(object), "transports": []string{"internal"}})
}

func (v *vault) get(t *testing.T, o map[string]any) map[string]any {
	t.Helper()
	data, client := v.signed(nil), v.client("webauthn.get", o["challenge"].(string))
	h := sha256.Sum256(client)
	d := sha256.Sum256(append(append([]byte{}, data...), h[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, v.key, d[:])
	if err != nil {
		t.Fatal(err)
	}
	return v.wrap(map[string]any{"clientDataJSON": raw64.EncodeToString(client), "authenticatorData": raw64.EncodeToString(data), "signature": raw64.EncodeToString(sig), "userHandle": v.user})
}

type asked struct {
	Token   string
	Options map[string]any
}

func passkeySetup(t *testing.T) (*Server, *httptest.Server, *http.Client, *vault) {
	s, h, browser := setup(t)
	s.PublicURL.Host = "localhost:" + s.PublicURL.Port()
	w := &cookies{}
	if err := s.start(w, visitor(), "1"); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(h.URL)
	browser.Jar.SetCookies(u, (&http.Response{Header: w.Header()}).Cookies())
	v := newVault(s.PublicURL.String())
	if got := v.add(t, h.URL, browser); got != 204 {
		t.Fatal("could not add a passkey:", got)
	}
	return s, h, browser, v
}

func (v *vault) add(t *testing.T, base string, browser *http.Client) int {
	t.Helper()
	var a asked
	if got := call(t, browser, "POST", base+"/api/passkeys/start", "", nil, &a); got != 200 {
		return got
	}
	return call(t, browser, "POST", base+"/api/passkeys", "", map[string]any{"token": a.Token, "credential": v.create(t, a.Options)}, nil)
}

func (v *vault) signIn(t *testing.T, base string, c *http.Client) (int, map[string]any) {
	t.Helper()
	var a asked
	if got := call(t, c, "POST", base+"/api/sign-in/passkey/start", "", nil, &a); got != 200 {
		t.Fatal(got)
	}
	if a.Options["userVerification"] != "required" {
		t.Fatal("a passkey replaces two factors, so it has to check the person:", a.Options)
	}
	in := map[string]any{"token": a.Token, "credential": v.get(t, a.Options)}
	return call(t, c, "POST", base+"/api/sign-in/passkey", "", in, nil), in
}

func TestPasskeySignsIn(t *testing.T) {
	s, h, browser, v := passkeySetup(t)
	var list struct {
		Available bool
		Passkeys  []passkeyInfo
	}
	call(t, browser, "GET", h.URL+"/api/passkeys", "", nil, &list)
	if !list.Available || len(list.Passkeys) != 1 || list.Passkeys[0].Name != "Bitwarden" || list.Passkeys[0].Used != nil {
		t.Fatal(list)
	}
	var options map[string]any
	call(t, http.DefaultClient, "GET", h.URL+"/api/sign-in", "", nil, &options)
	if options["passkeys"] != true {
		t.Fatal("the sign-in page would not offer it:", options)
	}
	fresh := &http.Client{Jar: browser.Jar}
	_ = s.Store.Update(func(d *store.Data) error { d.DropSessions("1", ""); return nil })
	got, used := v.signIn(t, h.URL, fresh)
	if got != 200 {
		t.Fatal(got)
	}
	if got := call(t, fresh, "GET", h.URL+"/api/me", "", nil, nil); got != 200 {
		t.Fatal("no session:", got)
	}
	if got := call(t, http.DefaultClient, "POST", h.URL+"/api/sign-in/passkey", "", used, nil); got != 401 {
		t.Fatal("an answer worked twice:", got)
	}
	call(t, fresh, "GET", h.URL+"/api/passkeys", "", nil, &list)
	if list.Passkeys[0].Used == nil {
		t.Fatal("its use was not noted")
	}
}

func TestBadPasskeysAreRefused(t *testing.T) {
	for name, spoil := range map[string]func(*Server, *vault){
		"another key":    func(_ *Server, v *vault) { v.key = newVault("").key },
		"another site":   func(_ *Server, v *vault) { v.origin = "https://evil.example" },
		"another port":   func(_ *Server, v *vault) { v.origin = "http://localhost:1" },
		"not verified":   func(_ *Server, v *vault) { v.flags &^= 0x04 },
		"another person": func(_ *Server, v *vault) { v.user = raw64.EncodeToString([]byte("2")) },
		"removed": func(s *Server, _ *vault) {
			_ = s.Store.Update(func(d *store.Data) error { d.People[0].Passkeys = nil; return nil })
		},
		"counter reversed": func(s *Server, _ *vault) {
			_ = s.Store.Update(func(d *store.Data) error { d.People[0].Passkeys[0].Key.Authenticator.SignCount = 9; return nil })
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, h, _, v := passkeySetup(t)
			spoil(s, v)
			if got, _ := v.signIn(t, h.URL, http.DefaultClient); got != 401 {
				t.Fatal(got)
			}
		})
	}
}

func TestPasskeyAnswerExpires(t *testing.T) {
	s, h, _, v := passkeySetup(t)
	now := time.Now()
	s.Now = func() time.Time { return now }
	var a asked
	call(t, http.DefaultClient, "POST", h.URL+"/api/sign-in/passkey/start", "", nil, &a)
	now = now.Add(ceremonyLife + time.Second)
	if got := call(t, http.DefaultClient, "POST", h.URL+"/api/sign-in/passkey", "", map[string]any{"token": a.Token, "credential": v.get(t, a.Options)}, nil); got != 401 {
		t.Fatal(got)
	}
}

func TestPasskeysAreYourOwn(t *testing.T) {
	s, h, browser, v := passkeySetup(t)
	if got := v.add(t, h.URL, browser); got != 422 {
		t.Fatal("one passkey was added twice:", got)
	}
	if got := newVault(v.origin).add(t, h.URL, http.DefaultClient); got != 401 {
		t.Fatal("a stranger could add one:", got)
	}
	var a asked
	call(t, http.DefaultClient, "POST", h.URL+"/api/sign-in/passkey/start", "", nil, &a)
	o := map[string]any{"challenge": a.Options["challenge"], "user": map[string]any{"id": v.user}}
	if got := call(t, browser, "POST", h.URL+"/api/passkeys", "", map[string]any{"token": a.Token, "credential": newVault(v.origin).create(t, o)}, nil); got != 422 {
		t.Fatal("a sign-in request added one:", got)
	}
	id := s.Store.Get().People[0].Passkeys[0].ID
	_ = s.Store.Update(func(d *store.Data) error {
		d.People = append(d.People, store.Person{ID: "2", Name: "Kim", Email: "kim@x.example", Role: store.Admin})
		for k, x := range d.Sessions {
			x.Person = "2"
			d.Sessions[k] = x
		}
		return nil
	})
	if got := call(t, browser, "DELETE", h.URL+"/api/passkeys/"+id, "", nil, nil); got != 422 {
		t.Fatal("someone else removed it:", got)
	}
}

func TestNewSetupRemovesPasskeys(t *testing.T) {
	s, h, _, v := passkeySetup(t)
	link := ""
	_ = s.Store.Update(func(d *store.Data) error { link = s.link(&d.People[0]); return nil })
	token, out := link[strings.LastIndex(link, "#setup-")+7:], map[string]any{}
	call(t, http.DefaultClient, "POST", h.URL+"/api/setup/start", "", map[string]string{"token": token}, &out)
	in := map[string]string{"token": token, "password": "a new long password", "code": totp(t, out["secret"].(string), time.Now())}
	if got := call(t, http.DefaultClient, "POST", h.URL+"/api/setup/finish", "", in, nil); got != 200 {
		t.Fatal(got)
	}
	if got, _ := v.signIn(t, h.URL, http.DefaultClient); got != 401 {
		t.Fatal("an old passkey outlived a new setup:", got)
	}
}

func TestPasskeysNeedAName(t *testing.T) {
	for address, want := range map[string]bool{"https://panel.example.com": true, "https://PANEL.example.com:443": true, "http://localhost:9000": true, "http://panel.example.com": false, "https://192.168.1.4": false, "https://[::1]:9000": false} {
		u, _ := url.Parse(address)
		a, ok := (&Server{PublicURL: u}).passkeys()
		if ok != want {
			t.Error(address, ok)
		}
		if ok && address == "https://PANEL.example.com:443" && a.Config.RPOrigins[0] != "https://panel.example.com" {
			t.Error(a.Config.RPOrigins)
		}
	}
}

func TestPasskeyFromTheApp(t *testing.T) {
	s, h, _, v := passkeySetup(t)
	s.AppCert = bytes.Repeat([]byte{7}, 32)
	v.host, v.origin = "localhost", "android:apk-key-hash:"+base64.RawURLEncoding.EncodeToString(s.AppCert)
	var start struct {
		Token   string
		Options map[string]any
	}
	call(t, http.DefaultClient, "POST", h.URL+"/api/sign-in/passkey/start", "", nil, &start)
	out := map[string]string{}
	in := map[string]any{"token": start.Token, "credential": v.get(t, start.Options), "device": "Pixel"}
	if got := call(t, http.DefaultClient, "POST", h.URL+"/api/sign-in/passkey", "", in, &out); got != 200 || out["token"] == "" {
		t.Fatal(got, out)
	}
	if got := call(t, http.DefaultClient, "GET", h.URL+"/api/me", out["token"], nil, nil); got != 200 {
		t.Fatal(got)
	}
}
