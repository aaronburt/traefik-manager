package config

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/aaronburt/traefik-manager/internal/traefik"
	"github.com/aaronburt/traefik-manager/internal/yamledit"
)

type Ref struct {
	Kind, Name string
}

func str(m map[string]any, key string) string {
	if v := fold(m, key); v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

func sub(m map[string]any, key string) map[string]any {
	v, _ := fold(m, key).(map[string]any)
	return v
}

func strs(m map[string]any, key string) []string {
	l, _ := fold(m, key).([]any)
	var out []string
	for _, v := range l {
		out = append(out, fmt.Sprint(v))
	}
	return out
}

func maps(m map[string]any, key string) []map[string]any {
	l, _ := fold(m, key).([]any)
	var out []map[string]any
	for _, v := range l {
		if c, ok := v.(map[string]any); ok {
			out = append(out, c)
		}
	}
	return out
}

func (e Entry) Refs() []Ref {
	proto, what, _ := strings.Cut(e.Kind, "/")
	var out []Ref
	add := func(kind, name string) {
		if name != "" {
			out = append(out, Ref{kind, name})
		}
	}
	switch what {
	case "routers":
		add(proto+"/services", str(e.Value, "service"))
		for _, m := range strs(e.Value, "middlewares") {
			add(proto+"/middlewares", m)
		}
		for _, r := range strs(e.Value, "parentRefs") {
			add(proto+"/routers", r)
		}
		add("tls/options", str(sub(e.Value, "tls"), "options"))
	case "services":
		add(proto+"/serversTransports", str(sub(e.Value, "loadBalancer"), "serversTransport"))
		for _, k := range []string{"weighted", "highestRandomWeight"} {
			for _, s := range maps(sub(e.Value, k), "services") {
				add(proto+"/services", str(s, "name"))
			}
		}
		add(proto+"/services", str(sub(e.Value, "mirroring"), "service"))
		for _, s := range maps(sub(e.Value, "mirroring"), "mirrors") {
			add(proto+"/services", str(s, "name"))
		}
		add(proto+"/services", str(sub(e.Value, "failover"), "service"))
		add(proto+"/services", str(sub(e.Value, "failover"), "fallback"))
		for _, m := range strs(e.Value, "middlewares") {
			add(proto+"/middlewares", m)
		}
	case "middlewares":
		for _, m := range strs(sub(e.Value, "chain"), "middlewares") {
			add(proto+"/middlewares", m)
		}
		add(proto+"/services", str(sub(e.Value, "errors"), "service"))
	}
	return out
}

func (s Set) Users() map[Ref][]string {
	out, seen := map[Ref][]string{}, map[[3]string]bool{}
	for _, e := range s.Entries("") {
		for _, r := range e.Refs() {
			r.Name = strings.TrimSuffix(r.Name, "@file")
			if k := [3]string{r.Kind, r.Name, e.Name}; !seen[k] {
				seen[k] = true
				out[r] = append(out[r], e.Name)
			}
		}
	}
	return out
}

func (s Set) UsedBy(kind, name string) []string {
	return s.Users()[Ref{kind, name}]
}

func noun(kind string) string {
	return map[string]string{"routers": "Route", "services": "Service", "middlewares": "Middleware", "options": "TLS rules", "serversTransports": "Servers transport"}[kind[strings.Index(kind, "/")+1:]]
}

func (s Set) FileProblems(minor int) []Problem {
	var out []Problem
	for _, n := range s.names() {
		f := s[n]
		if f.Err != nil {
			out = append(out, Problem{File: n, Message: f.Err.Error()})
			continue
		}
		if minor >= 0 {
			for _, m := range f.newerSettings(minor) {
				out = append(out, Problem{File: n, Message: m})
			}
		}
	}
	return out
}

func (s Set) Problems(live *traefik.State) []Problem {
	var out []Problem
	opaque := false
	for _, f := range s {
		opaque = opaque || f.Opaque
	}
	all := s.Entries("")
	seen := map[string]Entry{}
	for _, e := range all {
		if o, ok := seen[e.Key()]; ok && e.Kind != Certificates && !yamledit.Same(o.Value, e.Value) {
			out = append(out, Problem{e.Key(), e.File, fmt.Sprintf("%s is also defined in %s, so Traefik ignores both.", e.Name, o.File)})
		}
		seen[e.Key()] = e
	}
	for _, e := range all {
		bad := func(f string, a ...any) { out = append(out, Problem{e.Key(), e.File, fmt.Sprintf(f, a...)}) }
		proto, what, _ := strings.Cut(e.Kind, "/")
		if what == "routers" {
			if proto != "udp" {
				if err := traefik.CheckRule(proto, str(e.Value, "rule"), str(e.Value, "ruleSyntax")); err != nil {
					bad("%s", err)
				}
			}
			if str(e.Value, "service") == "" && !s.isParent(e) {
				bad("Choose a service.")
			}
			if live != nil {
				for _, ep := range strs(e.Value, "entryPoints") {
					if !slices.ContainsFunc(live.EntryPoints, func(x traefik.EntryPoint) bool { return x.Name == ep }) {
						bad("Entry point %s does not exist.", ep)
					}
				}
			}
		}
		for _, r := range e.Refs() {
			name, provider, qualified := strings.Cut(r.Name, "@")
			switch {
			case qualified && provider != "file":
				if live != nil && provider != "internal" && slices.Contains(traefik.ItemKinds, r.Kind) && !live.Has(r.Kind, r.Name) {
					bad("%s %s does not exist.", noun(r.Kind), r.Name)
				}
			case r.Kind == "tls/options" && name == "default":
			default:
				if _, ok := seen[r.Kind+"/"+name]; !ok && !opaque {
					bad("%s %s does not exist.", noun(r.Kind), name)
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func (s Set) isParent(p Entry) bool {
	for _, e := range s.Entries(p.Kind) {
		for _, r := range strs(e.Value, "parentRefs") {
			if strings.TrimSuffix(r, "@file") == p.Name {
				return true
			}
		}
	}
	return false
}

func Fits(kind string, v map[string]any, minor int) error {
	top, sub, _ := strings.Cut(kind, "/")
	text := YAML(map[string]any{top: map[string]any{sub: map[string]any{"suggested": v}}})
	if text == "" {
		return errors.New("it can't be read")
	}
	f := parse("suggested.yml", []byte(text))
	if f.Err != nil {
		return f.Err
	}
	if f.ReadOnly != "" {
		return errors.New("it uses a Go template")
	}
	if minor >= 0 {
		if newer := f.newerSettings(minor); len(newer) > 0 {
			return errors.New(newer[0])
		}
	}
	return nil
}
