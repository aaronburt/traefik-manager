package traefik

import "testing"

func TestEntryPointTLSIsInherited(t *testing.T) {
	eps := []EntryPoint{{Name: "web", Protocol: "tcp"}, {Name: "websecure", Protocol: "tcp", TLS: true}, {Name: "traefik", Protocol: "tcp"}}
	for _, c := range []struct {
		router    map[string]any
		inherited bool
		schemes   []bool
	}{
		{map[string]any{"entryPoints": []any{"websecure"}}, true, []bool{true}},
		{map[string]any{"entryPoints": []any{"web"}}, false, []bool{false}},
		{map[string]any{"entryPoints": []any{"web", "websecure"}}, true, []bool{true, false}},
		{map[string]any{}, true, []bool{true, false}},
		{map[string]any{"entryPoints": []any{"web"}, "tls": map[string]any{}}, false, []bool{true}},
	} {
		if _, ok := InheritedTLS(eps, c.router); ok != c.inherited {
			t.Errorf("%v: inherited %v", c.router, ok)
		}
		got := Schemes(Candidate{}, c.router, eps)
		if len(got) != len(c.schemes) {
			t.Fatalf("%v: %d candidates", c.router, len(got))
		}
		for i, g := range got {
			if g.TLS != c.schemes[i] {
				t.Errorf("%v: candidate %d has TLS %v", c.router, i, g.TLS)
			}
		}
	}
	eps[0].AsDefault = true
	if _, ok := InheritedTLS(eps, map[string]any{}); ok {
		t.Error("only the default entry point should count")
	}
}
