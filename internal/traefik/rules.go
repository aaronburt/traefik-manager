package traefik

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	httpmuxer "github.com/traefik/traefik/v3/pkg/muxer/http"
	tcpmuxer "github.com/traefik/traefik/v3/pkg/muxer/tcp"

	"github.com/traefik/traefik/v3/pkg/middlewares/requestdecorator"
	"github.com/traefik/traefik/v3/pkg/rules"
	"github.com/vulcand/predicate"
)

type Address struct {
	Host  string      `json:"host"`
	Match string      `json:"match"`
	Path  string      `json:"path"`
	Also  []Condition `json:"also,omitempty"`
}

type Condition struct {
	Type   string   `json:"type"`
	Not    bool     `json:"not,omitempty"`
	Key    string   `json:"key,omitempty"`
	Values []string `json:"values"`
}

const AnyHost = "*"

var (
	matchers = map[string]string{"prefix": "PathPrefix", "exact": "Path", "regex": "PathRegexp"}
	types    = map[string][]string{
		"http": {"Host", "HostRegexp", "Path", "PathPrefix", "PathRegexp", "Method", "Header", "HeaderRegexp", "Query", "QueryRegexp", "ClientIP"},
		"tcp":  {"HostSNI", "HostSNIRegexp", "ClientIP", "ALPN"},
	}
	keyed = []string{"Header", "HeaderRegexp", "Query", "QueryRegexp"}
	lists = []string{"Method", "ClientIP", "ALPN"}
)

func (c Condition) Check(proto string) error {
	if !slices.Contains(types[proto], c.Type) {
		return fmt.Errorf("%q is not a condition for this kind of route", c.Type)
	}
	if slices.Contains(keyed, c.Type) && c.Key == "" {
		return fmt.Errorf("enter a name for the %s condition", c.Type)
	}
	if !slices.Contains(keyed, c.Type) && c.Key != "" {
		return fmt.Errorf("a %s condition has no name", c.Type)
	}
	if len(c.Values) == 0 && c.Type != "Query" {
		return fmt.Errorf("enter a value for the %s condition", c.Type)
	}
	if len(c.Values) > 1 && !slices.Contains(lists, c.Type) {
		return fmt.Errorf("a %s condition takes one value", c.Type)
	}
	for _, v := range append([]string{c.Key}, c.Values...) {
		if strings.Contains(v, "`") {
			return errors.New("remove the backtick from the condition")
		}
	}
	if slices.Contains(c.Values, "") {
		return fmt.Errorf("enter a value for the %s condition", c.Type)
	}
	return nil
}

func (c Condition) terms() []string {
	if c.Key != "" {
		return []string{call(c.Type, append([]string{c.Key}, c.Values...)...)}
	}
	out := make([]string, len(c.Values))
	for i, v := range c.Values {
		out[i] = call(c.Type, v)
	}
	return out
}

func call(name string, args ...string) string {
	return name + "(`" + strings.Join(args, "`, `") + "`)"
}

func (a Address) terms(proto string) []string {
	var out []string
	switch d, wild := strings.CutPrefix(a.Host, "*."); {
	case a.Host == AnyHost && (proto == "http" || slices.ContainsFunc(a.Also, func(c Condition) bool { return !c.Not && strings.HasPrefix(c.Type, "HostSNI") })):
	case proto == "tcp":
		out = append(out, call("HostSNI", a.Host))
	case wild:
		out = append(out, call("HostRegexp", `^[^.]+`+regexp.QuoteMeta("."+d)+"$"))
	default:
		out = append(out, call("Host", a.Host))
	}
	if m, ok := matchers[a.Match]; ok && proto != "tcp" {
		out = append(out, call(m, a.Path))
	}
	for _, c := range a.Also {
		ts := c.terms()
		switch {
		case c.Not:
			for _, t := range ts {
				out = append(out, "!"+t)
			}
		case len(ts) > 1 && len(out)+len(a.Also) > 1:
			out = append(out, "("+strings.Join(ts, " || ")+")")
		default:
			out = append(out, strings.Join(ts, " || "))
		}
	}
	if len(out) == 0 {
		out = append(out, call("PathPrefix", "/"))
	}
	return out
}

func BuildRule(proto string, as []Address) string {
	parts := make([]string, len(as))
	for i, a := range as {
		ts := a.terms(proto)
		parts[i] = strings.Join(ts, " && ")
		if len(ts) > 1 && len(as) > 1 {
			parts[i] = "(" + parts[i] + ")"
		}
	}
	return strings.Join(parts, " || ")
}

func Simple(as []Address) bool {
	return !slices.ContainsFunc(as, func(a Address) bool { return len(a.Also) > 0 })
}

var (
	wildcard = regexp.MustCompile(`^\^\[\^\.\]\+\\\.(.+)\$$`)
	loose    = strings.NewReplacer(" ", "", "\t", "", "\n", "", "\r", "", "(", "", ")", "")
	trees    = map[string]predicate.Parser{"http": treeParser("http"), "tcp": treeParser("tcp")}
)

func treeParser(proto string) predicate.Parser {
	p, err := rules.NewParser(types[proto])
	if err != nil {
		panic(err)
	}
	return p
}

func ParseRule(proto, rule string) []Address {
	p := trees[proto]
	if p == nil || strings.TrimSpace(rule) == "" {
		return nil
	}
	v, err := p.Parse(rule)
	if err != nil {
		return nil
	}
	build, ok := v.(rules.TreeBuilder)
	if !ok {
		return nil
	}
	var out []Address
	for _, group := range split(build(), "or") {
		cs, ok := conditions(proto, group)
		if !ok {
			return nil
		}
		a := address(proto, cs)
		if n := len(out); n > 0 && bareList(a) && bareList(out[n-1]) && out[n-1].Also[0].Type == a.Also[0].Type {
			out[n-1].Also[0].Values = append(out[n-1].Also[0].Values, a.Also[0].Values...)
			continue
		}
		out = append(out, a)
	}
	if loose.Replace(BuildRule(proto, out)) != loose.Replace(rule) {
		return nil
	}
	return out
}

func bareList(a Address) bool {
	return a.Host == AnyHost && a.Match == "all" && len(a.Also) == 1 && !a.Also[0].Not && slices.Contains(lists, a.Also[0].Type)
}

func split(t *rules.Tree, op string) []*rules.Tree {
	if t.Matcher != op {
		return []*rules.Tree{t}
	}
	return append(split(t.RuleLeft, op), split(t.RuleRight, op)...)
}

func conditions(proto string, group *rules.Tree) ([]Condition, bool) {
	var out []Condition
	for _, t := range split(group, "and") {
		var one Condition
		for i, leaf := range split(t, "or") {
			c := Condition{Type: leaf.Matcher, Not: leaf.Not, Values: leaf.Value}
			if slices.Contains(keyed, c.Type) && len(c.Values) > 0 {
				c.Key, c.Values = c.Values[0], c.Values[1:]
			}
			if c.Check(proto) != nil {
				return nil, false
			}
			if i == 0 {
				one = c
				continue
			}
			if c.Type != one.Type || c.Not || one.Not || !slices.Contains(lists, c.Type) {
				return nil, false
			}
			one.Values = append(one.Values, c.Values...)
		}
		if n := len(out); n > 0 && one.Not && out[n-1].Not && out[n-1].Type == one.Type && slices.Contains(lists, one.Type) {
			out[n-1].Values = append(out[n-1].Values, one.Values...)
			continue
		}
		out = append(out, one)
	}
	return out, true
}

func address(proto string, cs []Condition) Address {
	a := Address{Host: AnyHost, Match: "all"}
	if len(cs) > 0 && !cs[0].Not {
		if h := hostOf(proto, cs[0]); h != "" {
			a.Host, cs = h, cs[1:]
		}
	}
	if len(cs) > 0 && !cs[0].Not {
		for k, m := range matchers {
			if m == cs[0].Type {
				a.Match, a.Path, cs = k, cs[0].Values[0], cs[1:]
				break
			}
		}
	}
	if a.Host == AnyHost && a.Match == "prefix" && a.Path == "/" && len(cs) == 0 {
		a.Match, a.Path = "all", ""
	}
	a.Also = cs
	return a
}

func hostOf(proto string, c Condition) string {
	switch {
	case c.Type == "HostSNI" && proto == "tcp":
		return c.Values[0]
	case c.Type == "Host" && !strings.HasPrefix(c.Values[0], "*"):
		return c.Values[0]
	case c.Type == "HostRegexp":
		if w := wildcard.FindStringSubmatch(c.Values[0]); w != nil {
			h := "*." + strings.ReplaceAll(w[1], `\`, "")
			if (Address{Host: h}).terms("http")[0] == call(c.Type, c.Values[0]) {
				return h
			}
		}
	}
	return ""
}

var domains = struct {
	sync.Mutex
	of map[[2]string][]string
}{of: map[[2]string][]string{}}

func Domains(proto, rule string) []string {
	key := [2]string{proto, rule}
	domains.Lock()
	defer domains.Unlock()
	d, ok := domains.of[key]
	if !ok {
		if len(domains.of) >= 5000 {
			clear(domains.of)
		}
		d = slices.Clip(readDomains(proto, rule))
		domains.of[key] = d
	}
	return d
}

func readDomains(proto, rule string) []string {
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

type Candidate struct {
	Name     string `json:"name"`
	Rule     string `json:"rule"`
	Syntax   string `json:"-"`
	Priority int    `json:"priority"`
	TLS      bool   `json:"-"`
	Ports    []int  `json:"-"`
}

func Match(u *url.URL, cs []Candidate) []Candidate {
	return MatchRequest(Request{URL: u}, cs)
}

type Request struct {
	URL     *url.URL
	Method  string
	IP      string
	Headers map[string]string
}

func (r Request) http() *http.Request {
	req := httptest.NewRequest(http.MethodGet, r.URL.String(), nil)
	if r.Method != "" {
		req.Method = strings.ToUpper(r.Method)
	}
	if r.IP != "" {
		req.RemoteAddr = net.JoinHostPort(r.IP, "1234")
	}
	for k, v := range r.Headers {
		req.Header.Set(k, v)
	}
	return req
}

func MatchRequest(r Request, cs []Candidate) []Candidate {
	u := r.URL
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
		requestdecorator.New(nil).ServeHTTP(httptest.NewRecorder(), r.http(), m.ServeHTTP)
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
