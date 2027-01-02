package assist

import (
	"strings"
	"testing"

	"github.com/aaronburt/traefik-manager/internal/traefik"
)

func TestSettings(t *testing.T) {
	for _, x := range []struct {
		name, kind, sub, in, want string
	}{
		{"custom headers", "http/middlewares", "", `headers: # for the shop's hunter2
  customRequestHeaders:
    X-Backend-Key: 7hQ2vLx9TzR4mWc8
    "X-Quoted": "a \"b\" c"
  customResponseHeaders:
    Server: ""
  frameDeny: true
  stsSeconds: 31536000
  contentSecurityPolicy: "default-src 'self' https://cdn.example.com"
  referrerPolicy: same-origin`, `headers: # [hidden 1]
  customRequestHeaders:
    X-Backend-Key: [hidden 2]
    "X-Quoted": "[hidden 3]"
  customResponseHeaders:
    Server: ""
  frameDeny: true
  stsSeconds: 31536000
  contentSecurityPolicy: "default-src 'self' https://[domain 1]"
  referrerPolicy: same-origin`},
		{"extra headers", "http/middlewares", "headers", "customRequestHeaders: {A: b, C: 12}\nframeDeny: true", "customRequestHeaders: {A: [hidden 1], C: [hidden 2]}\nframeDeny: true"},
		{"users", "http/middlewares", "", "basicAuth:\n  realm: shop\n  users:\n    - sam:plain\n    - \"kim:$2y$05$abc\"", "basicAuth:\n  realm: shop\n  users:\n    - [hidden 1]\n    - \"[hidden 2]\""},
		{"forwardAuth", "http/middlewares", "", "forwardAuth:\n  address: http://sam:pw@authelia:9091/api?key=1\n  maxResponseBodySize: 1048576\n  authResponseHeaders: [Remote-User, Remote-Groups]", "forwardAuth:\n  address: http://[hidden 2]@authelia:9091/[hidden 1]\n  maxResponseBodySize: 1048576\n  authResponseHeaders: [Remote-User, Remote-Groups]"},
		{"redis", "http/middlewares", "", "rateLimit:\n  average: 20\n  period: 1m\n  redis:\n    endpoints: [10.0.0.5:6379]\n    username: app\n    password: 1234", "rateLimit:\n  average: 20\n  period: 1m\n  redis:\n    endpoints: [[address 1]:6379]\n    username: [hidden 1]\n    password: [hidden 2]"},
		{"plugin", "http/middlewares", "", "plugin:\n  bouncer:\n    enabled: true\n    LapiKey: 1234\n    url: nas\n    list:\n      - one", "plugin:\n  bouncer:\n    enabled: true\n    LapiKey: [hidden 1]\n    url: [hidden 2]\n    list:\n      - [hidden 3]"},
		{"unknown setting", "http/middlewares", "", "rateLimit:\n  avrage: 20\n  burst: 40", "rateLimit:\n  avrage: [hidden 1]\n  burst: 40"},
		{"wrong type", "http/middlewares", "", "rateLimit:\n  burst: oops", "rateLimit:\n  burst: [hidden 1]"},
		{"route", "http/routers", "", "rule: Host(`app.nas`) && Header(`X-Key`, `s3`) && HostRegexp(`^.+\\.example\\.com$`) && PathPrefix(`/v1`)\nservice: app\ntls:\n  certResolver: le\n  domains:\n    - main: example.zz\n      sans: ['*.example.com']", "rule: Host(`[domain 1]`) && Header(`X-Key`, `[hidden 1]`) && HostRegexp(`^.+\\.[domain 2]$`) && PathPrefix(`/v1`)\nservice: app\ntls:\n  certResolver: le\n  domains:\n    - main: [domain 3]\n      sans: ['[domain 4]']"},
		{"service", "http/services", "loadBalancer", "healthCheck:\n  path: /up\n  interval: 10s\n  headers:\n    Token: abc\nservers:\n  - url: http://192.168.1.5:80", "healthCheck:\n  path: /up\n  interval: 10s\n  headers:\n    Token: [hidden 1]\nservers:\n  - url: http://[address 1]:80"},
		{"tls", "tls/options", "", "minVersion: VersionTLS13\ncurvePreferences: [X25519MLKEM768, CurveP256, Zsecretz1]\ncipherSuites:\n  - TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256", "minVersion: VersionTLS13\ncurvePreferences: [X25519MLKEM768, CurveP256, Zsecretz1]\ncipherSuites:\n  - TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256"},
		{"shared", "http/middlewares", "", "rateLimit:\n  sourceCriterion:\n    requestHeaderName: &a hunter2\n  redis:\n    password: *a", "rateLimit:\n  sourceCriterion:\n    requestHeaderName: &a [hidden 1]\n  redis:\n    password: *a"},
		{"several lines", "http/middlewares", "", "headers:\n  customRequestHeaders:\n    A: |\n      one\n      two\n  frameDeny: true", "headers:\n  customRequestHeaders:\n    A: |\n      [hidden 1]\n      [hidden 2]\n  frameDeny: true"},
		{"broken", "http/middlewares", "", "basicAuth:\n  users: [sam:x\n   realm: shop # note", "basicAuth:\n  users: [hidden 1]\n   realm: [hidden 2]"},
		{"looks masked", "http/routers", "", "service: \"[hidden 1]\"", "service: \"[hidden 1]\""},
		{"not ascii", "http/middlewares", "", "headers: {referrerPolicy: 'é', customRequestHeaders: {é: ü, B: c}}", "headers: {referrerPolicy: 'é', customRequestHeaders: {é: [hidden 1], B: [hidden 2]}}"},
	} {
		t.Run(x.name, func(t *testing.T) {
			var sub []string
			if x.sub != "" {
				sub = []string{x.sub}
			}
			typ, ok := traefik.SettingsType(x.kind, sub...)
			if !ok {
				t.Fatal("no type")
			}
			m := &Masker{}
			got := m.Settings(x.in, typ)
			if got != x.want {
				t.Errorf("got\n%s\nwant\n%s", got, x.want)
			}
			if back, err := m.Restore(got); err != nil || back != x.in {
				t.Errorf("restored to\n%s\n%v", back, err)
			}
		})
	}
}

func TestQuestionTextUsesTheSameMarks(t *testing.T) {
	typ, _ := traefik.SettingsType("http/middlewares")
	m := &Masker{}
	m.Settings("headers:\n  customRequestHeaders:\n    X-Key: open-sesame", typ)
	in := "Change open-sesame for App.example.com and app.example.com, [hidden 7]"
	got := m.Text(in)
	if got != "Change [hidden 1] for [domain 1] and [domain 2], [hidden 2]" {
		t.Error(got)
	}
	if back, err := m.Restore(got); err != nil || back != in {
		t.Error(back, err)
	}
	if _, err := m.Restore("X: [hidden 9]"); err == nil {
		t.Error("an unknown mark was let through")
	}
}

func TestHiddenValuesKeepTheirQuotes(t *testing.T) {
	typ, _ := traefik.SettingsType("http/middlewares", "headers")
	m := &Masker{}
	if got := m.Settings("customRequestHeaders:\n  A: \"7 \\\"up\\\"\"\n  B: plain\n  C: 'it''s'\n", typ); got != "customRequestHeaders:\n  A: \"[hidden 1]\"\n  B: [hidden 2]\n  C: '[hidden 3]'\n" {
		t.Fatal(got)
	}
	got, err := m.Restore("customRequestHeaders:\n  A: [hidden 1]\n  B: \"[hidden 2]\"\n  C: \"[hidden 3]\" # same\n  D: {x: [hidden 1], y: [hidden 2]}\n  E: pre-[hidden 2]")
	if want := "customRequestHeaders:\n  A: \"7 \\\"up\\\"\"\n  B: plain\n  C: 'it''s' # same\n  D: {x: \"7 \\\"up\\\"\", y: plain}\n  E: pre-plain"; err != nil || got != want {
		t.Errorf("%v\n%s\n%s", err, got, want)
	}
}

func TestRuleThatCannotBeRead(t *testing.T) {
	m := &Masker{}
	in := "Host(`app.example.com) && Header(`X-Key`, `s3`) secretword"
	got := m.Rule(in)
	if strings.Contains(got, "example") || strings.Contains(got, "s3") || strings.Contains(got, "secretword") {
		t.Error(got)
	}
	if back, _ := m.Restore(got); back != in {
		t.Error(back)
	}
}

func FuzzSettings(f *testing.F) {
	typ, _ := traefik.SettingsType("http/middlewares")
	f.Add("headers:\n  customRequestHeaders:\n    A: 'x'' y' # z\n    B: &b \"c\\n\"\n    C: *b\n")
	f.Add("basicAuth: {users: ['a:b', c], realm: [hidden 1]}")
	f.Add("? a\n: - b\n  - |\n    c\n")
	f.Fuzz(func(t *testing.T, in string) {
		if strings.ContainsAny(in, "\r\uE000\uE001") {
			t.Skip()
		}
		m := &Masker{}
		if back, err := m.Restore(m.Settings(in, typ)); err != nil || back != in {
			t.Fatalf("%q became %q, %v", in, back, err)
		}
		secret := "Zq9SecretValue"
		full := "headers:\n  customRequestHeaders:\n    A: " + secret + "\n" + in
		if got := (&Masker{}).Settings(full, typ); strings.Contains(got, secret) && !strings.Contains(in, secret) {
			t.Fatalf("%q kept the secret: %q", full, got)
		}
	})
}
