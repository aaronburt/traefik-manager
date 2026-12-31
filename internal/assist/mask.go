package assist

import (
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"

	"github.com/aaronburt/traefik-manager/internal/traefik"
)

const (
	hidden  = "[hidden]"
	longest = 4000
)

var (
	secretName = regexp.MustCompile(`(?i)pass|secret|token|key|auth|cookie|credential|session`)
	pem        = regexp.MustCompile(`(?s)-----BEGIN.*?(?:-----END[^-]*-----|$)`)
	cookies    = regexp.MustCompile(`(?i)\b((?:set-)?cookie["']?\s*[:=]\s*)[^\n]+`)
	assigned   = regexp.MustCompile(`(?i)([\w-]*(?:password|passwd|secret|token|api[-_]?key|authorization)[\w-]*["']?\s*[:=]\s*)(?:(?:bearer|basic|digest)\s+)?("(?:[^"\\]|\\.)*"|'[^']*'|[^\s"']+)`)
	bearer     = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[\w+/=.~-]*[\d=][\w+/=.~-]*`)
	hash       = regexp.MustCompile(`\$(?:2[abxy]?|apr1|[156])\$[\w./$]+|\{SHA\}[\w+/=]+`)
	link       = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://)([^\s"'<>\x60]+)`)
	email      = regexp.MustCompile(`[\w.+%-]+@[\w-]+(?:\.[\w-]+)+`)
	number4    = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	number6    = regexp.MustCompile(`[0-9A-Fa-f]*:[0-9A-Fa-f:]*:[0-9A-Fa-f:.]*`)
	host       = regexp.MustCompile(`(?i)\b(?:[a-z0-9_](?:[a-z0-9_-]*[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]\b`)
	random     = regexp.MustCompile(`[\w+/=-]{24,}`)

	docs    = []string{"traefik.io", "github.com", "ietf.org"}
	known   = append([]string{"letsencrypt.org"}, docs...)
	private = []string{"lan", "local", "localdomain", "localhost", "internal", "intranet", "home", "home.arpa", "corp", "private"}
)

func under(name string, list []string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return name == s || strings.HasSuffix(name, "."+s) })
}

func isDomain(name string) bool {
	name = strings.ToLower(name)
	if under(name, known) {
		return false
	}
	suffix, icann := publicsuffix.PublicSuffix(name)
	return icann || strings.Contains(suffix, ".") || under(name, private)
}

func looksRandom(s string) bool {
	if strings.HasPrefix(s, "/") {
		return slices.ContainsFunc(strings.Split(s[1:], "/"), func(p string) bool { return len(p) >= 24 && looksRandom(p) })
	}
	return strings.ContainsAny(s, "0123456789") && strings.ContainsFunc(s, func(c rune) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' })
}

func Mask(s string) string {
	seen := map[string][]string{}
	stand := func(kind, value string) string {
		value = strings.ToLower(value)
		i := slices.Index(seen[kind], value)
		if i < 0 {
			i = len(seen[kind])
			seen[kind] = append(seen[kind], value)
		}
		return fmt.Sprintf("[%s %d]", kind, i+1)
	}
	address := func(v string) string {
		a, err := netip.ParseAddr(v)
		if err != nil || a.IsLoopback() || a.IsUnspecified() {
			return v
		}
		return stand("address", v)
	}
	s = pem.ReplaceAllString(s, hidden)
	s = cookies.ReplaceAllString(s, "${1}"+hidden)
	s = assigned.ReplaceAllString(s, "${1}"+hidden)
	s = bearer.ReplaceAllString(s, "${1} "+hidden)
	s = hash.ReplaceAllString(s, hidden)
	s = link.ReplaceAllStringFunc(s, func(m string) string {
		p := link.FindStringSubmatch(m)
		where, end := p[2], ""
		if i := strings.IndexAny(where, "/?#"); i >= 0 {
			if where, end = where[:i], where[i:]; end != "/" && !(under(strings.ToLower(where), docs) && !strings.Contains(end, "?")) {
				end = "/…"
			}
		}
		if i := strings.LastIndex(where, "@"); i >= 0 {
			where = where[i+1:]
		}
		return p[1] + where + end
	})
	s = email.ReplaceAllStringFunc(s, func(m string) string { return stand("email", m) })
	s = number4.ReplaceAllStringFunc(s, address)
	s = number6.ReplaceAllStringFunc(s, address)
	s = host.ReplaceAllStringFunc(s, func(m string) string {
		if isDomain(m) {
			return stand("domain", m)
		}
		return m
	})
	return random.ReplaceAllStringFunc(s, func(m string) string {
		if looksRandom(m) {
			return hidden
		}
		return m
	})
}

func Question(l traefik.Line) string {
	out := []string{"Level: " + l.Level, "Message: " + l.Text}
	if l.Error != "" {
		out = append(out, "Error: "+l.Error)
	}
	for _, f := range l.Fields {
		if secretName.MatchString(f.Name) {
			f.Value = hidden
		}
		out = append(out, f.Name+": "+f.Value)
	}
	return Cut(Mask(strings.Join(out, "\n")))
}

func Cut(s string) string {
	if r := []rune(s); len(r) > longest {
		return string(r[:longest-1]) + "…"
	}
	return s
}
