package traefik

import "slices"

func attached(all []EntryPoint, names []string) []EntryPoint {
	var out, defaults []EntryPoint
	for _, e := range all {
		switch {
		case len(names) > 0:
			if slices.Contains(names, e.Name) {
				out = append(out, e)
			}
		case e.Protocol != "udp" && e.Name != "traefik":
			out = append(out, e)
			if e.AsDefault {
				defaults = append(defaults, e)
			}
		}
	}
	if len(defaults) > 0 {
		return defaults
	}
	return out
}

func entryPointNames(router map[string]any) []string {
	var names []string
	l, _ := router["entryPoints"].([]any)
	for _, v := range l {
		if n, ok := v.(string); ok {
			names = append(names, n)
		}
	}
	return names
}

func InheritedTLS(all []EntryPoint, router map[string]any) (EntryPoint, bool) {
	if _, own := router["tls"]; own {
		return EntryPoint{}, false
	}
	for _, e := range attached(all, entryPointNames(router)) {
		if e.TLS {
			return e, true
		}
	}
	return EntryPoint{}, false
}

func Schemes(c Candidate, router map[string]any, all []EntryPoint) []Candidate {
	_, c.TLS = router["tls"]
	if _, ok := InheritedTLS(all, router); !ok {
		return []Candidate{c}
	}
	c.TLS = true
	out := []Candidate{c}
	if slices.ContainsFunc(attached(all, entryPointNames(router)), func(e EntryPoint) bool { return !e.TLS }) {
		c.TLS = false
		out = append(out, c)
	}
	return out
}
