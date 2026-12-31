package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/store"
)

const (
	maxPasskeys   = 20
	maxCeremonies = 10_000
	ceremonyLife  = 5 * time.Minute
)

type ceremony struct {
	person string
	data   *webauthn.SessionData
	until  time.Time
}

type passkeyUser struct{ store.Person }

func (u passkeyUser) WebAuthnID() []byte          { return []byte(u.ID) }
func (u passkeyUser) WebAuthnName() string        { return u.Email }
func (u passkeyUser) WebAuthnDisplayName() string { return u.Name }
func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential {
	out := []webauthn.Credential{}
	for _, k := range u.Passkeys {
		out = append(out, k.Key)
	}
	return out
}

var keepers = map[string]string{
	"d548826e-79b4-db40-a3d8-11116f7e8349": "Bitwarden",
	"bada5566-a7aa-401f-bd96-45619a55120d": "1Password",
	"ea9b8d66-4d01-1d21-3ce4-b6b48cb575d4": "Google Password Manager",
	"fbfc3007-154e-4ecc-8c0b-6e020557d7bd": "Apple Passwords",
	"08987058-cadc-4b81-b6e1-30de50dcbe96": "Windows Hello",
	"9ddd1817-af5a-4672-a2b9-3e3dd95000a9": "Windows Hello",
	"6028b017-b1d4-4c02-b4b3-afcdafc96bb2": "Windows Hello",
}

func keeper(aaguid []byte) string {
	if id, err := uuid.FromBytes(aaguid); err == nil && keepers[id.String()] != "" {
		return keepers[id.String()]
	}
	return "Passkey"
}

func (s *Server) passkeys() (*webauthn.WebAuthn, bool) {
	host := strings.ToLower(s.PublicURL.Hostname())
	local := host == "localhost" || strings.HasSuffix(host, ".localhost")
	if net.ParseIP(host) != nil || s.PublicURL.Scheme != "https" && !local {
		return nil, false
	}
	origin := s.PublicURL.Scheme + "://" + host
	if p := s.PublicURL.Port(); p != "" && !(s.PublicURL.Scheme == "https" && p == "443") && !(s.PublicURL.Scheme == "http" && p == "80") {
		origin += ":" + p
	}
	var apps []string
	if len(s.AppCert) > 0 {
		apps = append(apps, "android:apk-key-hash:"+base64.RawURLEncoding.EncodeToString(s.AppCert))
	}
	resident := true
	w, err := webauthn.New(&webauthn.Config{
		RPID: host, RPDisplayName: "Traefik Manager", RPOrigins: []string{origin}, RPOpaqueOrigins: apps, AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{RequireResidentKey: &resident, ResidentKey: protocol.ResidentKeyRequirementRequired, UserVerification: protocol.VerificationRequired},
	})
	return w, err == nil
}

const appID = "io.github.aaronburt.traefikmanager"

func ParseAppCert(v string) ([]byte, error) {
	b, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(v), ":", ""))
	if err != nil || len(b) != sha256.Size && len(b) != 0 {
		return nil, errors.New("ANDROID_APP_CERT must be the SHA-256 fingerprint of the app's signing certificate")
	}
	return b, nil
}

func (s *Server) appPasskeys() bool {
	_, ok := s.passkeys()
	return ok && len(s.AppCert) > 0
}

func (s *Server) assetLinks(w http.ResponseWriter, r *http.Request) {
	if len(s.AppCert) == 0 {
		http.NotFound(w, r)
		return
	}
	var pairs []string
	for _, b := range s.AppCert {
		pairs = append(pairs, fmt.Sprintf("%02X", b))
	}
	reply(w, 200, []any{map[string]any{
		"relation": []string{"delegate_permission/common.get_login_creds"},
		"target":   map[string]any{"namespace": "android_app", "package_name": appID, "sha256_cert_fingerprints": []string{strings.Join(pairs, ":")}},
	}})
}

const noPasskeys = "Passkeys need the panel to be on https with a domain name."

func (s *Server) passkeysOrRefuse(w http.ResponseWriter) (*webauthn.WebAuthn, bool) {
	a, ok := s.passkeys()
	if !ok {
		problem(w, http.StatusUnprocessableEntity, noPasskeys)
	}
	return a, ok
}

func (s *Server) begin(w http.ResponseWriter, person string, data *webauthn.SessionData, options any) {
	t, now := auth.Token(), s.Now()
	s.mu.Lock()
	for k, x := range s.ceremonies {
		if now.After(x.until) {
			delete(s.ceremonies, k)
		}
	}
	full := len(s.ceremonies) >= maxCeremonies
	if !full {
		s.ceremonies[auth.Digest(t)] = ceremony{person, data, now.Add(ceremonyLife)}
	}
	s.mu.Unlock()
	if full {
		problem(w, http.StatusTooManyRequests, "Too many sign-ins at once. Try again in a few minutes.")
		return
	}
	reply(w, 200, map[string]any{"token": t, "options": options})
}

func (s *Server) finish(token, person string) (*webauthn.SessionData, bool) {
	key := auth.Digest(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.ceremonies[key]
	if !ok || x.person != person {
		return nil, false
	}
	delete(s.ceremonies, key)
	return x.data, !s.Now().After(x.until)
}

func reason(err error) string {
	var e *protocol.Error
	if errors.As(err, &e) {
		return e.Details + " " + e.DevInfo
	}
	return err.Error()
}

func (s *Server) passkeyStart(w http.ResponseWriter, r *http.Request) {
	a, ok := s.passkeysOrRefuse(w)
	if !ok {
		return
	}
	undo, ok := s.takeFrom(w, "passkey", s.ip(r))
	if !ok {
		return
	}
	undo()
	options, data, err := a.BeginDiscoverableLogin()
	if err != nil {
		fail(w, err)
		return
	}
	s.begin(w, "", data, options.Response)
}

func (s *Server) passkeySignIn(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token      string
		Credential json.RawMessage
		Device     string
	}
	if !read(w, r, &in) {
		return
	}
	a, ok := s.passkeysOrRefuse(w)
	if !ok {
		return
	}
	ip := s.ip(r)
	undo, ok := s.takeFrom(w, "passkey", ip)
	if !ok {
		return
	}
	data, ok := s.finish(in.Token, "")
	if !ok {
		undo()
		problem(w, http.StatusUnauthorized, "That took too long. Try again.")
		return
	}
	refuse := func(err error) {
		slog.Warn("a passkey was refused", "reason", reason(err))
		s.missed(ip, "", "", wrongPasskey)
		problem(w, http.StatusUnauthorized, "That passkey doesn't work here. It may have been removed.")
	}
	answer, err := protocol.ParseCredentialRequestResponseBytes(in.Credential)
	if err != nil {
		refuse(err)
		return
	}
	people := s.Store.Get().People
	user, key, err := a.ValidatePasskeyLogin(func(_, handle []byte) (webauthn.User, error) {
		i := slices.IndexFunc(people, func(p store.Person) bool { return p.ID == string(handle) })
		if i < 0 {
			return nil, errors.New("nobody has that id")
		}
		return passkeyUser{people[i]}, nil
	}, *data, answer)
	if err == nil && key.Authenticator.CloneWarning {
		err = errors.New("its use counter went backwards, so it may be a copy")
	}
	if err != nil {
		refuse(err)
		return
	}
	id, removed := string(user.WebAuthnID()), errors.New("the passkey was just removed")
	err = s.Store.Update(func(d *store.Data) error {
		for i := range d.People {
			for j := range d.People[i].Passkeys {
				if k := &d.People[i].Passkeys[j]; d.People[i].ID == id && bytes.Equal(k.Key.ID, key.ID) {
					k.Key, k.Used = *key, s.Now().UTC()
					return nil
				}
			}
		}
		return removed
	})
	if errors.Is(err, removed) {
		refuse(err)
		return
	}
	undo()
	if err == nil {
		s.signedIn(w, r, id, in.Device)
		return
	}
	fail(w, err)
}

type passkeyInfo struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Created time.Time  `json:"created"`
	Used    *time.Time `json:"used"`
}

func (s *Server) listPasskeys(w http.ResponseWriter, _ *http.Request, p store.Person) {
	out := []passkeyInfo{}
	for _, k := range p.Passkeys {
		x := passkeyInfo{ID: k.ID, Name: k.Name, Created: k.Created}
		if !k.Used.IsZero() {
			x.Used = &k.Used
		}
		out = append(out, x)
	}
	_, ok := s.passkeys()
	reply(w, 200, map[string]any{"available": ok, "app": s.appPasskeys(), "passkeys": out})
}

func (s *Server) addPasskeyStart(w http.ResponseWriter, r *http.Request, p store.Person) {
	if !s.proved(w, r, p) {
		return
	}
	a, ok := s.passkeysOrRefuse(w)
	if !ok {
		return
	}
	have := []protocol.CredentialDescriptor{}
	for _, k := range p.Passkeys {
		have = append(have, k.Key.Descriptor())
	}
	options, data, err := a.BeginRegistration(passkeyUser{p}, webauthn.WithExclusions(have))
	if err != nil {
		fail(w, err)
		return
	}
	s.begin(w, p.ID, data, options.Response)
}

func (s *Server) addPasskey(w http.ResponseWriter, r *http.Request, p store.Person) {
	var in struct {
		Token      string
		Credential json.RawMessage
	}
	if !read(w, r, &in) {
		return
	}
	a, ok := s.passkeysOrRefuse(w)
	if !ok {
		return
	}
	data, ok := s.finish(in.Token, p.ID)
	if !ok {
		problem(w, http.StatusUnprocessableEntity, "That took too long. Try again.")
		return
	}
	var key *webauthn.Credential
	answer, err := protocol.ParseCredentialCreationResponseBytes(in.Credential)
	if err == nil {
		key, err = a.CreateCredential(passkeyUser{p}, *data, answer)
	}
	if err != nil {
		slog.Warn("a new passkey was refused", "reason", reason(err))
		problem(w, http.StatusUnprocessableEntity, "The passkey could not be saved. The manager's log has the reason.")
		return
	}
	key.Attestation = webauthn.CredentialAttestation{}
	s.edit(w, func(d *store.Data) string {
		for _, x := range d.People {
			if slices.ContainsFunc(x.Passkeys, func(k store.Passkey) bool { return bytes.Equal(k.Key.ID, key.ID) }) {
				return "That passkey was already added."
			}
		}
		i := slices.IndexFunc(d.People, func(x store.Person) bool { return x.ID == p.ID })
		if i < 0 {
			return gone
		}
		if len(d.People[i].Passkeys) >= maxPasskeys {
			return "Remove a passkey first."
		}
		d.People[i].Passkeys = append(d.People[i].Passkeys, store.Passkey{ID: auth.Token()[:12], Name: keeper(key.Authenticator.AAGUID), Created: s.Now().UTC(), Key: *key})
		return ""
	}, none(w))
}

func (s *Server) removePasskey(w http.ResponseWriter, r *http.Request, p store.Person) {
	s.edit(w, func(d *store.Data) string {
		for i := range d.People {
			if x := &d.People[i]; x.ID == p.ID {
				n := len(x.Passkeys)
				x.Passkeys = slices.DeleteFunc(x.Passkeys, func(k store.Passkey) bool { return k.ID == r.PathValue("id") })
				if len(x.Passkeys) < n {
					return ""
				}
			}
		}
		return "That passkey was already removed."
	}, none(w))
}
