package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	memory  = 19 * 1024
	passes  = 2
	threads = 1
)

var slots = make(chan struct{}, 4)

func derive(pw string, salt []byte, m, t uint32, p uint8) []byte {
	slots <- struct{}{}
	defer func() { <-slots }()
	return argon2.IDKey([]byte(pw), salt, t, m, p, 32)
}

func Hash(pw string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	b := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", memory, passes, threads, b.EncodeToString(salt), b.EncodeToString(derive(pw, salt, memory, passes, threads)))
}

var dummy = Hash("no such person")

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

func Token() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func Digest(token string) string {
	s := sha256.Sum256([]byte(token))
	return hex.EncodeToString(s[:])
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func NewTOTP() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return b32.EncodeToString(b)
}

func TOTPLink(secret, account string) string {
	const issuer = "Traefik Manager"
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

func Code(secret string, at time.Time) string {
	k, _ := b32.DecodeString(secret)
	return code(k, at.Unix()/30)
}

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

type Limit struct {
	Key string
	Max int
}

type Limiter struct {
	mu    sync.Mutex
	hits  map[string][]time.Time
	swept time.Time
	Now   func() time.Time
}

const LongestWait = time.Hour

func NewLimiter() *Limiter { return &Limiter{hits: map[string][]time.Time{}, Now: time.Now} }

func (l *Limiter) recent(key string, now time.Time) []time.Time {
	h := l.hits[key]
	for len(h) > 0 && now.Sub(h[0]) >= LongestWait {
		h = h[1:]
	}
	if len(h) == 0 {
		delete(l.hits, key)
	} else {
		l.hits[key] = h
	}
	return h
}

func (l *Limiter) Take(window time.Duration, limits ...Limit) (func(), time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now, wait := l.Now(), time.Duration(0)
	if len(l.hits) > 10_000 && now.Sub(l.swept) > time.Minute {
		l.swept = now
		for k := range l.hits {
			l.recent(k, now)
		}
	}
	for _, x := range limits {
		if h := l.recent(x.Key, now); len(h) >= x.Max {
			wait = max(wait, window-now.Sub(h[len(h)-x.Max]))
		}
	}
	if wait > 0 {
		return func() {}, wait
	}
	for _, x := range limits {
		l.hits[x.Key] = append(l.hits[x.Key], now)
	}
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		for _, x := range limits {
			h := l.hits[x.Key]
			if i := slices.IndexFunc(h, now.Equal); i >= 0 {
				l.hits[x.Key] = slices.Concat(h[:i], h[i+1:])
			}
			l.recent(x.Key, now)
		}
	}, 0
}

func (l *Limiter) Clear(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}
