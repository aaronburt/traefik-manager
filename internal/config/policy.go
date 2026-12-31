package config

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
)

type Breach struct {
	Policy  string `json:"policy"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Route   string `json:"route"`
	Message string `json:"message"`
}

func (b Breach) key() string { return b.Kind + "/" + b.Route }

var localRanges = func() (out []netip.Prefix) {
	for _, s := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "::1/128", "fc00::/7", "fe80::/10"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

func localOnly(sources any) bool {
	l, _ := sources.([]any)
	return len(l) > 0 && !slices.ContainsFunc(l, func(v any) bool {
		s := strings.TrimSpace(fmt.Sprint(v))
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, err := netip.ParseAddr(s)
			if err != nil {
				return true
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		return !slices.ContainsFunc(localRanges, func(l netip.Prefix) bool { return l.Bits() <= p.Bits() && l.Contains(p.Addr()) })
	})
}

type judge struct {
	set  Set
	live *traefik.State
	defs map[string]map[string]any
}

func (j judge) definition(kind, name string) map[string]any {
	key := kind + "/" + name
	if v, ok := j.defs[key]; ok {
		return v
	}
	var v map[string]any
	if n, provider, other := strings.Cut(name, "@"); !other || provider == "file" {
		e, _ := j.set.Get(kind, n)
		v = e.Value
	} else if j.live != nil {
		for _, it := range j.live.Items[kind] {
			if it.Name == name {
				v = it.Raw
			}
		}
	}
	j.defs[key] = v
	return v
}

func (j judge) allowed(p store.Policy, proto string, names []string, seen []string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		name = strings.TrimSuffix(name, "@file")
		if slices.Contains(p.Middlewares, name) {
			return true
		}
		if slices.Contains(seen, name) {
			return false
		}
		def := j.definition(proto+"/middlewares", name)
		if p.Local {
			for _, k := range []string{"ipAllowList", "ipWhiteList"} {
				if localOnly(fold(sub(def, k), "sourceRange")) {
					return true
				}
			}
		}
		return j.allowed(p, proto, strs(sub(def, "chain"), "middlewares"), append(slices.Clone(seen), name))
	})
}

func (j judge) follows(p store.Policy, proto string, route map[string]any, seen []string) bool {
	if j.allowed(p, proto, strs(route, "middlewares"), nil) {
		return true
	}
	if s := str(route, "service"); s != "" && j.allowed(p, proto, strs(j.definition(proto+"/services", strings.TrimSuffix(s, "@file")), "middlewares"), nil) {
		return true
	}
	if parents := strs(route, "parentRefs"); len(parents) > 0 {
		return !slices.ContainsFunc(parents, func(n string) bool {
			n = strings.TrimSuffix(n, "@file")
			return slices.Contains(seen, n) || !j.follows(p, proto, j.definition(proto+"/routers", n), append(slices.Clone(seen), n))
		})
	}
	if proto != "http" || j.live == nil {
		return false
	}
	eps := traefik.Attached(j.live.EntryPoints, strs(route, "entryPoints"))
	return len(eps) > 0 && !slices.ContainsFunc(eps, func(e traefik.EntryPoint) bool { return !j.allowed(p, proto, e.Middlewares, nil) })
}

func Needs(p store.Policy) string {
	need := slices.Clone(p.Middlewares)
	if p.Local {
		need = append(need, "a local-only IP allowlist")
	}
	if n := len(need); n > 1 {
		return strings.Join(need[:n-1], ", ") + " or " + need[n-1]
	}
	return strings.Join(need, "")
}

func (s Set) Breaches(live *traefik.State, policies []store.Policy) []Breach {
	out := []Breach{}
	if len(policies) == 0 {
		return out
	}
	j := judge{s, live, map[string]map[string]any{}}
	for _, proto := range []string{"http", "tcp", "udp"} {
		for _, e := range s.Entries(proto + "/routers") {
			if str(e.Value, "service") == "" && s.isParent(e) {
				continue
			}
			for _, p := range policies {
				if p.All == slices.Contains(p.Routes, proto+"/"+e.Name) || j.follows(p, proto, e.Value, []string{e.Name}) {
					continue
				}
				why := fmt.Sprintf("%s breaks the policy %q. It needs %s.", e.Name, p.Name, Needs(p))
				if proto == "udp" {
					why = fmt.Sprintf("%s breaks the policy %q. UDP routes can't have middlewares, so leave it out of the policy.", e.Name, p.Name)
				}
				out = append(out, Breach{p.ID, p.Name, e.Kind, e.Name, why})
			}
		}
	}
	return out
}

func (m *Manager) newBreaches(live *traefik.State, before, after Set, mine func(key string) bool) []Problem {
	policies := m.Store.Get().ActivePolicies()
	if len(policies) == 0 {
		return nil
	}
	old := before.Breaches(live, policies)
	var out []Problem
	for _, b := range after.Breaches(live, policies) {
		if mine(b.key()) || !slices.Contains(old, b) {
			e, _ := after.Get(b.Kind, b.Route)
			why := b.Message
			if live == nil {
				why += " Traefik can't be reached, so middlewares on entry points weren't counted."
			}
			out = append(out, Problem{b.key(), e.File, why})
		}
	}
	return out
}
