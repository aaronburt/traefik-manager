package server

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
)

// Settings can hold credentials almost anywhere: a header, an address, a rule.
// So viewers get an outline that is built up from what they need, and nothing
// is copied into it by default. A setting that Traefik adds later stays out.

const (
	hidden   = "(hidden)"
	askAdmin = "An admin can see the reason."
)

func full(p store.Person) bool { return p.Role == store.Admin }

func pick(v any, key string) any {
	m, _ := v.(map[string]any)
	if x, ok := m[key]; ok {
		return x
	}
	for k, x := range m {
		if strings.EqualFold(k, key) {
			return x
		}
	}
	return nil
}

// copyPlain copies the named settings when they hold text, numbers, yes or no,
// or a list of those.
func copyPlain(out map[string]any, from any, keys ...string) {
	plain := func(v any) bool {
		switch v.(type) {
		case nil, map[string]any, []any:
			return false
		}
		return true
	}
	for _, k := range keys {
		v := pick(from, k)
		if l, ok := v.([]any); ok {
			some := []any{}
			for _, x := range l {
				if plain(x) {
					some = append(some, x)
				}
			}
			out[k] = some
		} else if plain(v) {
			out[k] = v
		}
	}
}

// place cuts a server's address down to where it is, without a user, a
// password, a path or a query.
func place(s string) string {
	if !strings.Contains(s, "://") { // host:port, for TCP and UDP
		if strings.ContainsAny(s, "@/?#") {
			return hidden
		}
		return s
	}
	u, err := url.Parse(s)
	// An @ after the host means that a password had a slash in it.
	if err != nil || u.Host == "" || strings.Contains(u.Path+u.RawQuery+u.Fragment, "@") {
		return hidden
	}
	return u.Scheme + "://" + u.Host
}

func places(servers map[string]string) map[string]string {
	if servers == nil {
		return nil
	}
	out := map[string]string{}
	for u, state := range servers {
		if p := place(u); out[p] == "" || state != "UP" {
			out[p] = state
		}
	}
	return out
}

// outline is a definition as viewers see it.
func outline(kind string, v map[string]any) map[string]any {
	if v == nil {
		return nil
	}
	out := map[string]any{}
	proto, what, _ := strings.Cut(kind, "/")
	switch what {
	case "routers":
		copyPlain(out, v, "entryPoints", "middlewares", "service", "priority")
		if t := pick(v, "tls"); t != nil {
			tls := map[string]any{}
			copyPlain(tls, t, "certResolver", "options", "passthrough")
			out["tls"] = tls
		}
		if r := pick(v, "rule"); r != nil && proto != "udp" {
			out["rule"] = outlineRule(proto, fmt.Sprint(r))
		}
	case "services":
		if lb, ok := pick(v, "loadBalancer").(map[string]any); ok {
			out["loadBalancer"] = outlineServers(proto, lb)
		}
		names := func(from any, list string, keys ...string) []any {
			l, _ := pick(from, list).([]any)
			some := []any{}
			for _, x := range l {
				one := map[string]any{}
				copyPlain(one, x, keys...)
				some = append(some, one)
			}
			return some
		}
		for _, k := range []string{"weighted", "highestRandomWeight"} {
			if x := pick(v, k); x != nil {
				out[k] = map[string]any{"services": names(x, "services", "name", "weight")}
			}
		}
		if x := pick(v, "mirroring"); x != nil {
			m := map[string]any{"mirrors": names(x, "mirrors", "name", "percent")}
			copyPlain(m, x, "service")
			out["mirroring"] = m
		}
		if x := pick(v, "failover"); x != nil {
			f := map[string]any{}
			copyPlain(f, x, "service", "fallback")
			out["failover"] = f
		}
	case "middlewares": // only which type it is
		for k := range v {
			out[k] = map[string]any{}
		}
	case "options":
		copyPlain(out, v, "minVersion", "maxVersion", "sniStrict", "cipherSuites")
	}
	return out
}

func outlineServers(proto string, lb map[string]any) map[string]any {
	out, key := map[string]any{}, "address"
	if proto == "http" {
		key = "url"
	}
	servers := []any{}
	l, _ := pick(lb, "servers").([]any)
	for _, s := range l {
		if u := pick(s, key); u != nil {
			servers = append(servers, map[string]any{key: place(fmt.Sprint(u))})
		}
	}
	out["servers"] = servers
	copyPlain(out, lb, "strategy")
	if h := pick(lb, "healthCheck"); h != nil {
		check := map[string]any{}
		if p, ok := pick(h, "path").(string); ok {
			check["path"], _, _ = strings.Cut(p, "?")
		}
		out["healthCheck"] = check
	}
	if pick(lb, "sticky") != nil {
		out["sticky"] = map[string]any{}
	}
	return out
}

// outlineRule keeps a rule that is only domains and paths. Others can ask for
// a secret header or query, so only their domains are named.
func outlineRule(proto, rule string) string {
	if traefik.ParseRule(proto, rule) != nil {
		return rule
	}
	if d := traefik.Domains(proto, rule); len(d) > 0 {
		return strings.Join(d, ", ") + ", with other conditions"
	}
	return hidden
}

// shown is a definition and its YAML as p sees them.
func shown(p store.Person, kind string, v map[string]any) (map[string]any, string) {
	if full(p) {
		return v, config.YAML(v)
	}
	return outline(kind, v), ""
}
