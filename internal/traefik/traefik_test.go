package traefik

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aaronburt/traefik-manager/internal/yamledit"
)

func TestCheck(t *testing.T) {
	for src, want := range map[string]string{
		"http:\n  routers:\n    a: {rule: Host(`a`), service: b}\n": "",
		"# nothing\n": "",
		"http:\n  routers:\n    a: {rule: Host(`a`), service: b, entryPoint: [web]}\n": `no setting called "entryPoint"`,
		"http:\n  routers: {}\n":                                    "is empty",
		"http:\n  middlewares:\n    a: {rateLimit: {average: x}}\n": "invalid syntax",
	} {
		err := Check("a.yml", src)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: %v", src, err)
		}
	}
	if err := Check("a.toml", "[http.routers.a]\nrule = \"Host(`a`)\"\nservice = \"b\"\n"); err != nil {
		t.Error(err)
	}
}

func TestNewerSettings(t *testing.T) {
	root, _ := yamledit.Parse([]byte("http:\n  services:\n    a:\n      loadBalancer:\n        strategy: p2c\n        servers: [{url: http://a, preservePath: true}]\n"))
	if got := NewerSettings(root, 1); len(got) != 2 {
		t.Errorf("3.1: %v", got)
	}
	if got := NewerSettings(root, 2); len(got) != 1 || !strings.Contains(got[0], "3.4") {
		t.Errorf("3.2: %v", got)
	}
	if got := NewerSettings(root, LibraryMinor); len(got) != 0 {
		t.Errorf("latest: %v", got)
	}
}

func TestRules(t *testing.T) {
	for _, r := range []string{
		"Host(`a.b`)", "Host(`a.b`) && PathPrefix(`/x`)", "Host(`a.b`) || (Host(`c.d`) && Path(`/y`))",
		"HostRegexp(`^[^.]+\\.a\\.b$`)", "Host(`a.b`) && PathRegexp(`^/(a|b)||c$`)",
		"PathPrefix(`/`)", "PathPrefix(`/x`)", "Host(`a`) && Method(`GET`)", "!Host(`a`)", "HostRegexp(`.+`)",
		"Method(`GET`) || Method(`POST`)", "ClientIP(`10.0.0.0/8`) && Host(`a.b`)", "Host(`*.a.b`)",
		"Host(`a.b`) && (Method(`GET`) || Method(`POST`)) && !ClientIP(`10.0.0.0/8`) && !ClientIP(`::1`)",
		"Host(`a.b`) && Header(`X-A`, `(1, 2)`) && HeaderRegexp(`X-B`, `^a|b$`) && Query(`q`, `1`) && QueryRegexp(`r`, `.`) && Query(`s`)",
		"(Host(`a.b`) && PathPrefix(`/x`) && !PathPrefix(`/x/y`)) || Host(`c.d`) || (PathRegexp(`^/z`) && HostRegexp(`^(a|b)$`))",
	} {
		as := ParseRule("http", r)
		if as == nil || BuildRule("http", as) != r {
			t.Errorf("%s -> %v", r, as)
		}
		if err := CheckRule("http", r, ""); err != nil {
			t.Error(err)
		}
	}
	for _, r := range []string{
		"HostSNI(`*`)", "HostSNI(`a.b`) && ALPN(`h2`)", "HostSNI(`a.b`) && !ClientIP(`10.0.0.1`)", "HostSNIRegexp(`^a`)",
		"HostSNI(`*`) && (ClientIP(`10.0.0.1`) || ClientIP(`10.0.0.2`))",
	} {
		as := ParseRule("tcp", r)
		if as == nil || BuildRule("tcp", as) != r {
			t.Errorf("%s -> %v", r, as)
		}
		if err := CheckRule("tcp", r, ""); err != nil {
			t.Error(err)
		}
	}
	if as := ParseRule("http", "Host(`a.b`) && (Method(`GET`) || Method(`POST`))"); len(as) != 1 || len(as[0].Also) != 1 || !slices.Equal(as[0].Also[0].Values, []string{"GET", "POST"}) {
		t.Error(as)
	}
	for _, r := range []string{
		"Host(`a`) && (Path(`/a`) || Path(`/b`))", "Host(`a`) && (Method(`GET`) || ClientIP(`::1`))", "(Host(`a`) || Host(`b`)) && Path(`/a`)",
		"Host(`a`) && (!Method(`GET`) || !Method(`PUT`))", "!(Host(`a`) && Path(`/b`))", "Host(\"a`b\")", "Host(`a`, `b`)", "Other(`a`)",
	} {
		if as := ParseRule("http", r); as != nil {
			t.Errorf("%s -> %v", r, as)
		}
	}
	if as := ParseRule("tcp", "ClientIP(`10.0.0.1`)"); as != nil {
		t.Error(as)
	}
	for _, r := range []string{"", "Hots(`a`)", "Host(`a`", "Host(a)"} {
		if CheckRule("http", r, "") == nil {
			t.Errorf("accepted %q", r)
		}
	}
	if CheckRule("tcp", "HostSNI(`*`)", "") != nil || CheckRule("tcp", "Host(`a`)", "") == nil {
		t.Error("tcp rules")
	}
	if d := Domains("http", "Host(`a.b`) || HostRegexp(`^[^.]+\\.c\\.d$`)"); !slices.Equal(d, []string{"a.b", "*.c.d"}) {
		t.Error(d)
	}
}

func TestMatchRequest(t *testing.T) {
	u, _ := url.Parse("http://a.b/x?q=1")
	r := Request{URL: u, Method: "post", IP: "10.1.2.3", Headers: map[string]string{"x-key": "v"}}
	for rule, want := range map[string]bool{
		"Method(`POST`)": true, "Method(`GET`)": false, "ClientIP(`10.0.0.0/8`)": true, "!ClientIP(`10.0.0.0/8`)": false,
		"Header(`X-Key`, `v`)": true, "Header(`X-Key`, `w`)": false, "Query(`q`, `1`)": true, "Query(`q`)": false,
	} {
		if got := len(MatchRequest(r, []Candidate{{Name: "r", Rule: rule}})) == 1; got != want {
			t.Errorf("%s: %v", rule, got)
		}
	}
}

func TestMatchPicksTraefiksWinner(t *testing.T) {
	cs := []Candidate{
		{Name: "all", Rule: "Host(`a.b`)", TLS: true},
		{Name: "docs", Rule: "Host(`a.b`) && PathPrefix(`/docs`)", TLS: true},
		{Name: "plain", Rule: "Host(`a.b`)"},
		{Name: "hand", Rule: "Host(`a.b`) && Header(`X`, `1`)", TLS: true, Priority: 9999},
	}
	u, _ := url.Parse("https://A.b/docs/x")
	got := Match(u, cs)
	if len(got) != 2 || got[0].Name != "docs" || got[1].Name != "all" {
		t.Fatalf("%+v", got)
	}
}

func TestRenewalErrors(t *testing.T) {
	p := filepath.Join(t.TempDir(), "log")
	_ = os.WriteFile(p, []byte("2026-12-24T10:00:00Z INF Error renewing ACME certificate: {*.a.b []} error=\"token \\\"x\\\" rejected\" providerName=le.acme\n"+
		"{\"level\":\"error\",\"domains\":[\"c.d\"],\"error\":\"403\",\"message\":\"Unable to obtain ACME certificate for domains\"}\n"), 0o600)
	got := RenewalErrors(p, []string{"*.a.b", "a.b", "c.d"})
	if got["*.a.b"] != `token "x" rejected` || got["c.d"] != "403" || got["a.b"] != "" {
		t.Fatalf("%q", got)
	}
}
