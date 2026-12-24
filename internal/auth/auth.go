// Package auth checks passwords and one-time codes, and slows down guessing.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // what authenticator apps use for TOTP
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

// OWASP's recommended minimum for argon2id.
const (
	memory  = 19 * 1024
	passes  = 2
	threads = 1
)

// One hash at a time per slot, so a flood of sign-ins can't use up the memory.
var slots = make(chan struct{}, 4)

func derive(pw string, salt []byte, m, t uint32, p uint8) []byte {
	slots <- struct{}{}
	defer func() { <-slots }()
	return argon2.IDKey([]byte(pw), salt, t, m, p, 32)
}

// Hash turns a password into an argon2id string.
func Hash(pw string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	b := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", memory, passes, threads, b.EncodeToString(salt), b.EncodeToString(derive(pw, salt, memory, passes, threads)))
}

var dummy = Hash("no such person")

// Verify checks a password. An empty hash takes as long as a real one, so the
// answer does not reveal who has an account.
func Verify(hash, pw string) bool {
	real := hash != ""
	if !real {
		hash = dummy
	}
	var m, t uint32
	var p uint8
	f := strings.Split(hash, "$")
	if len(f) != 6 {
		return false
	}
	if _, err := fmt.Sscanf(f[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(f[4])
	want, err2 := base64.RawStdEncoding.DecodeString(f[5])
	if err1 != nil || err2 != nil {
		return false
	}
	return subtle.ConstantTimeCompare(derive(pw, salt, m, t, p), want) == 1 && real
}

// Token returns a random secret for a cookie or link.
func Token() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Digest is how tokens are stored, so a leaked data file opens no session.
func Digest(token string) string {
	s := sha256.Sum256([]byte(token))
	return hex.EncodeToString(s[:])
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTP returns a secret for an authenticator app.
func NewTOTP() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return b32.EncodeToString(b)
}

// TOTPLink is what the QR code holds.
func TOTPLink(secret, account string) string {
	const issuer = "Traefik control panel"
	return "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?secret=" + secret + "&issuer=" + url.PathEscape(issuer)
}

func code(secret []byte, step int64) string {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(step))
	h := hmac.New(sha1.New, secret)
	h.Write(b[:])
	s := h.Sum(nil)
	o := s[len(s)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(s[o:])&0x7fffffff)%1_000_000)
}

// Code returns the code for a moment in time.
func Code(secret string, at time.Time) string {
	k, _ := b32.DecodeString(secret)
	return code(k, at.Unix()/30)
}

// CheckTOTP accepts the current code and its neighbours, to allow for clocks
// that differ, but never a code from a step already used. It returns the step.
func CheckTOTP(secret, given string, last int64, now time.Time) (int64, bool) {
	k, err := b32.DecodeString(secret)
	if err != nil || len(k) == 0 {
		return 0, false
	}
	given = strings.ReplaceAll(strings.TrimSpace(given), " ", "")
	n := now.Unix() / 30
	for s := n - 1; s <= n+1; s++ {
		if s > last && subtle.ConstantTimeCompare([]byte(code(k, s)), []byte(given)) == 1 {
			return s, true
		}
	}
	return 0, false
}

// Limiter blocks a key after too many failures in a window.
type Limiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
	Now  func() time.Time
}

const window = 15 * time.Minute

// NewLimiter returns an empty limiter.
func NewLimiter() *Limiter { return &Limiter{hits: map[string][]time.Time{}, Now: time.Now} }

func (l *Limiter) recent(key string) []time.Time {
	h := l.hits[key]
	for len(h) > 0 && l.Now().Sub(h[0]) > window {
		h = h[1:]
	}
	if len(h) == 0 {
		delete(l.hits, key)
	} else {
		l.hits[key] = h
	}
	return h
}

// Blocked reports how long to wait, or zero.
func (l *Limiter) Blocked(key string, max int) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.recent(key)
	if len(h) < max {
		return 0
	}
	return window - l.Now().Sub(h[len(h)-max])
}

// Fail counts a failure.
func (l *Limiter) Fail(keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.hits) > 10_000 { // forget old keys before the map grows without end
		for k := range l.hits {
			l.recent(k)
		}
	}
	for _, k := range keys {
		l.hits[k] = append(l.recent(k), l.Now())
	}
}

// Clear forgets a key after a success.
func (l *Limiter) Clear(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}
