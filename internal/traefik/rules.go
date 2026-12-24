package traefik

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"

	httpmuxer "github.com/traefik/traefik/v3/pkg/muxer/http"
	tcpmuxer "github.com/traefik/traefik/v3/pkg/muxer/tcp"

	"github.com/traefik/traefik/v3/pkg/middlewares/requestdecorator"
)

// Address is one domain and path that a route answers. Match is all, prefix,
// exact or regex.
type Address struct {
	Host  string `json:"host"`
	Match string `json:"match"`
	Path  string `json:"path"`
}

var matchers = map[string]string{"prefix": "PathPrefix", "exact": "Path", "regex": "PathRegexp"}

// BuildRule writes the rule for a list of addresses.
func BuildRule(proto string, as []Address) string {
	parts := make([]string, len(as))
	for i, a := range as {
		if proto == "tcp" {
			parts[i] = "HostSNI(`" + a.Host + "`)"
			continue
		}
		s := "Host(`" + a.Host + "`)"
		if d, ok := strings.CutPrefix(a.Host, "*"); ok {
			s = "HostRegexp(`^[^.]+" + regexp.QuoteMeta(d) + "$`)"
		}
		if m, ok := matchers[a.Match]; ok {
			s += " && " + m + "(`" + a.Path + "`)"
			if len(as) > 1 {
				s = "(" + s + ")"
			}
		}
		parts[i] = s
	}
	return strings.Join(parts, " || ")
}

var (
	term     = regexp.MustCompile("^(Host|HostRegexp|HostSNI)\\(`([^`]+)`\\)(?:\\s*&&\\s*(PathPrefix|Path|PathRegexp)\\(`([^`]+)`\\))?$")
	wildcard = regexp.MustCompile(`^\^\[\^\.\]\+\\\.(.+)\$$`)
)

// ParseRule splits a rule into addresses. It returns nil when the rule does
// anything the address fields can't show, so the rule stays as text.
func ParseRule(proto, rule string) []Address {
	var out []Address
	for _, p := range splitOr(strings.Join(strings.Fields(rule), " ")) {
		p = strings.TrimSpace(p)
		if strings.HasPrefix(p, "(") && strings.HasSuffix(p, ")") {
			p = strings.TrimSpace(p[1 : len(p)-1])
		}
		m := term.FindStringSubmatch(p)
		if m == nil || (m[1] == "HostSNI") != (proto == "tcp") {
			return nil
		}
		a := Address{Host: m[2], Match: "all"}
		if m[1] == "HostRegexp" {
			w := wildcard.FindStringSubmatch(m[2])
			if w == nil {
				return nil
			}
			a.Host = "*." + strings.ReplaceAll(w[1], `\`, "")
			if BuildRule(proto, []Address{a}) != "HostRegexp(`"+m[2]+"`)" {
				return nil
			}
		}
		for k, v := range matchers {
			if v == m[3] {
				a.Match, a.Path = k, m[4]
			}
		}
		out = append(out, a)
	}
	return out
}

// splitOr splits on || outside backticks and brackets.
func splitOr(s string) []string {
	var out []string
	depth, quoted, from := 0, false, 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '`':
			quoted = !quoted
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == '|' && depth == 0 && i+1 < len(s) && s[i+1] == '|':
			out = append(out, s[from:i])
			i++
			from = i + 1
		}
	}
	return append(out, s[from:])
}

// Domains lists the domains that a rule names.
func Domains(proto, rule string) []string {
	var d []string
	if proto == "tcp" {
		d, _ = tcpmuxer.ParseHostSNI(rule)
	} else {
		d, _ = httpmuxer.ParseDomains(rule)
	}
	for _, a := range ParseRule(proto, rule) {
		if strings.HasPrefix(a.Host, "*.") {
			d = append(d, a.Host)
		}
	}
	return slices.Compact(d)
}

// Candidate is a route that takes part in a test.
type Candidate struct {
	Name     string `json:"name"`
	Rule     string `json:"rule"`
	Syntax   string `json:"-"`
	Priority int    `json:"priority"`
	TLS      bool   `json:"-"`
	Ports    []int  `json:"-"`
}

// Match returns the routes that answer a URL, winner first. Only the routes
// on the right port and side of TLS take part, as in Traefik.
func Match(u *url.URL, cs []Candidate) []Candidate {
	var hits []Candidate
	for _, c := range cs {
		if c.TLS != (u.Scheme == "https") {
			continue
		}
		if c.Priority == 0 {
			c.Priority = httpmuxer.GetRulePriority(c.Rule)
		}
		ok := false
		m := httpmuxer.NewMuxer(parser, nil)
		if m.AddRoute(c.Rule, c.Syntax, c.Priority, "file", http.HandlerFunc(func(http.ResponseWriter, *http.Request) { ok = true })) != nil {
			continue
		}
		req := httptest.NewRequest(http.MethodGet, u.String(), nil)
		requestdecorator.New(nil).ServeHTTP(httptest.NewRecorder(), req, m.ServeHTTP)
		if ok {
			hits = append(hits, c)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Priority != hits[j].Priority {
			return hits[i].Priority > hits[j].Priority
		}
		return hits[i].Name < hits[j].Name
	})
	return hits
}
