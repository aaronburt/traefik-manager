package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
)

const guarded = `http:
  routers:
    named: {rule: Host(` + "`a`" + `), service: s, middlewares: [authelia]}
    chained: {rule: Host(` + "`b`" + `), service: s, middlewares: [outer@file]}
    local: {rule: Host(` + "`c`" + `), service: s, middlewares: [lan]}
    wide: {rule: Host(` + "`d`" + `), service: s, middlewares: [world]}
    open: {rule: Host(` + "`e`" + `), service: s}
    entry: {rule: Host(` + "`f`" + `), service: s, entryPoints: [safe]}
    both: {rule: Host(` + "`g`" + `), service: s, entryPoints: [safe, web]}
    parent: {rule: Host(` + "`h`" + `)}
    child: {rule: PathPrefix(` + "`/`" + `), service: s, parentRefs: [parent], middlewares: [authelia]}
    orphan: {rule: PathPrefix(` + "`/x`" + `), service: s, parentRefs: [parent]}
  services:
    s: {loadBalancer: {servers: [{url: "http://x"}]}}
  middlewares:
    authelia: {forwardAuth: {address: "http://auth"}}
    outer: {chain: {middlewares: [inner, outer]}}
    inner: {chain: {middlewares: [authelia]}}
    lan: {ipAllowList: {sourceRange: [192.168.1.0/24, 100.64.0.0/10, "fd00::/8", 127.0.0.1]}}
    world: {ipAllowList: {sourceRange: [10.0.0.0/8, 0.0.0.0/0]}}
udp:
  routers:
    game: {service: g, entryPoints: [u]}
  services:
    g: {loadBalancer: {servers: [{address: "x:1"}]}}
`

var guardedLive = &traefik.State{EntryPoints: []traefik.EntryPoint{{Name: "web", Protocol: "tcp"}, {Name: "safe", Protocol: "tcp", Middlewares: []string{"authelia@file"}}, {Name: "u", Protocol: "udp"}}}

func broken(t *testing.T, p store.Policy) []string {
	t.Helper()
	m := newManager(t, map[string]string{"a.yml": guarded})
	set, err := Load(m.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range set.Breaches(guardedLive, []store.Policy{p}) {
		out = append(out, b.Route)
	}
	return out
}

func TestWhichRoutesBreakAPolicy(t *testing.T) {
	for name, c := range map[string]struct {
		p    store.Policy
		want string
	}{
		"any of":     {store.Policy{All: true, Middlewares: []string{"authelia"}, Local: true}, "both open orphan wide game"},
		"named":      {store.Policy{All: true, Middlewares: []string{"authelia"}}, "both local open orphan wide game"},
		"local":      {store.Policy{All: true, Local: true}, "both chained child entry named open orphan wide game"},
		"exceptions": {store.Policy{All: true, Middlewares: []string{"authelia"}, Local: true, Routes: []string{"http/open", "http/wide", "udp/game"}}, "both orphan"},
		"chosen":     {store.Policy{Local: true, Routes: []string{"http/named", "http/local"}}, "named"},
	} {
		if got := strings.Join(broken(t, c.p), " "); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestLocalOnly(t *testing.T) {
	for s, want := range map[string]bool{"10.1.2.3": true, "10.0.0.0/7": false, "172.32.0.0/16": false, "::/0": false, "fd12::1": true, "8.8.8.8": false, "nonsense": false, "::ffff:10.0.0.1": false} {
		if localOnly([]any{s}) != want {
			t.Errorf("%s: want %v", s, want)
		}
	}
	if localOnly([]any{}) || localOnly(nil) {
		t.Error("an empty list is not local")
	}
}

func setPolicies(t *testing.T, m *Manager, off bool, ps ...store.Policy) {
	t.Helper()
	if err := m.Store.Update(func(d *store.Data) error { d.Policies, d.PoliciesOff = ps, off; return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestSavingCantBreakAPolicy(t *testing.T) {
	m := newManager(t, map[string]string{"a.yml": guarded})
	p := store.Policy{ID: "p", Name: "Protected", All: true, Routes: []string{"http/open"}, Middlewares: []string{"authelia"}, Local: true}
	route := func(mw ...any) map[string]any {
		v := map[string]any{"rule": "Host(`new`)", "service": "s"}
		if len(mw) > 0 {
			v["middlewares"] = mw
		}
		return v
	}
	save := func(kind, name string, v map[string]any, create bool) string {
		if err := m.Save(t.Context(), "me", kind, name, v, create); err != nil {
			return err.(*Error).Problems[0].Message
		}
		return ""
	}
	setPolicies(t, m, false, p)
	if e := save("http/routers", "new", route(), true); !strings.Contains(e, `new breaks the policy "Protected"`) {
		t.Fatal(e)
	}
	if e := save("http/routers", "local", route(), false); e == "" {
		t.Fatal("protection was removed from a route")
	}
	if e := save("http/routers", "open", route(), false); e != "" {
		t.Fatal("an exception was refused:", e)
	}
	if e := save("http/routers", "new", route("authelia"), true); e != "" {
		t.Fatal(e)
	}
	lan := func(r string) map[string]any {
		return map[string]any{"ipAllowList": map[string]any{"sourceRange": []any{r}}}
	}
	if e := save("http/middlewares", "lan", lan("0.0.0.0/0"), false); !strings.Contains(e, "local breaks") {
		t.Fatal("a shared middleware was opened up:", e)
	}
	if e := save("http/middlewares", "lan", lan("10.0.0.0/8"), false); e != "" {
		t.Fatal("other routes that already break it stopped an edit:", e)
	}
	setPolicies(t, m, true, p)
	if e := save("http/routers", "local", route(), false); e != "" {
		t.Fatal("policies are off, but still refused:", e)
	}
}

func TestApplyingCantBreakAPolicy(t *testing.T) {
	m := newManager(t, map[string]string{"a.yml": guarded})
	if err := m.Save(t.Context(), "me", "http/routers", "named", map[string]any{"rule": "Host(`a`)", "service": "s"}, false); err != nil {
		t.Fatal(err)
	}
	setPolicies(t, m, false, store.Policy{ID: "p", Name: "Protected", All: true, Middlewares: []string{"authelia"}})
	_, err := m.Apply(t.Context(), "me", nil)
	e, ok := err.(*Error)
	if !ok || len(e.Problems) != 1 || e.Problems[0].Key != "http/routers/named" {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(m.Dir, "a.yml")); string(b) != guarded {
		t.Fatal("the file changed")
	}
	if !slices.Contains(broken(t, store.Policy{All: true, Local: true}), "named") {
		t.Fatal("named should break a local policy")
	}
}
