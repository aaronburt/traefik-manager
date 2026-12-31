package assist

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
)

func TestMask(t *testing.T) {
	quantum := `Servers transport "nas@file": the connections can use a key exchange that is not post-quantum, and is exposed to "harvest now, decrypt later" attacks. To only allow post-quantum key exchanges, set minVersion to VersionTLS13, and only use X25519MLKEM768, SecP256r1MLKEM768, SecP384r1MLKEM1024 or MLKEM1024 in curvePreferences.`
	for in, want := range map[string]string{
		quantum: quantum,
		"Set core.strictHTTPServersTransport in traefik.yml, Traefik 3.8.3": "Set core.strictHTTPServersTransport in traefik.yml, Traefik 3.8.3",
		"dial tcp 10.0.0.5:8080: connect: connection refused":               "dial tcp [address 1]:8080: connect: connection refused",
		"from 2001:db8::1 and [2001:db8::2]:443 at 13:00:01":                "from [address 1] and [[address 2]]:443 at 13:00:01",
		"listening on 127.0.0.1:80 and [::1]:80":                            "listening on 127.0.0.1:80 and [::1]:80",
		"a.example.co.uk and *.example.co.uk and A.example.co.uk":           "[domain 1] and *.[domain 2] and [domain 1]",
		"nas.lan app.home.arpa me.duckdns.org":                              "[domain 1] [domain 2] [domain 3]",
		"mail sam.jones@example.com now":                                    "mail [email 1] now",
		`Get "https://sam:pw@app.example.com:8443/hook/abc?token=1": EOF`:   `Get "https://[domain 1]:8443/…": EOF`,
		"https://acme-v02.api.letsencrypt.org/acme/new-order said no":       "https://acme-v02.api.letsencrypt.org/… said no",
		"CF_API_TOKEN=abc123 and Authorization: Bearer xyz next":            "CF_API_TOKEN=[hidden] and Authorization: [hidden] next",
		"Cookie: a=b; c=d":                               "Cookie: [hidden]",
		"user sam:$2y$05$abcdefghijkl./mnop":             "user sam:[hidden]",
		"id 0f8fad5b-d9cb-469f-a165-70867728950e failed": "id [hidden] failed",
		"/etc/traefik/dynamic/geoblock_uk.yml: bad":      "/etc/traefik/dynamic/geoblock_uk.yml: bad",
		"/etc/traefik/dynamic/geoblock_uk2.yml: bad":     "/etc/traefik/dynamic/geoblock_uk2.yml: bad",
		"see https://doc.traefik.io/traefik/v3.8/migrate/v3/#encoded-characters-configuration-default-values": "see https://doc.traefik.io/traefik/v3.8/migrate/v3/#encoded-characters-configuration-default-values",
		"-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----\nnext":                                   "[hidden]\nnext",
	} {
		got := Mask(in)
		if got != want {
			t.Errorf("Mask(%q)\n got %q\nwant %q", in, got, want)
		}
		if again := Mask(got); again != got {
			t.Errorf("masking twice changed %q to %q", got, again)
		}
	}
}

func TestQuestionHidesSecretFields(t *testing.T) {
	got := Question(traefik.Line{Level: "error", Text: "No", Error: "refused by 1.2.3.4", Fields: []traefik.Field{{Name: "apiKey", Value: "short"}, {Name: "routerName", Value: "app@file"}}})
	if want := "Level: error\nMessage: No\nError: refused by [address 1]\napiKey: [hidden]\nrouterName: app@file"; got != want {
		t.Fatal(got)
	}
	if n := len([]rune(Question(traefik.Line{Text: strings.Repeat("é ", 5000)}))); n != longest {
		t.Fatal(n)
	}
}

type seen struct {
	path, key, beta string
	body            map[string]any
}

func provider(t *testing.T, name string, status int, answer string) (store.Assist, *seen) {
	got := &seen{}
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.path, got.beta = r.URL.EscapedPath(), r.Header.Get("anthropic-beta")
		got.key = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		got.body = nil
		_ = json.Unmarshal(b, &got.body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(h.Close)
	if old, ok := Bases[name]; ok {
		Bases[name] = h.URL
		t.Cleanup(func() { Bases[name] = old })
	}
	return store.Assist{On: true, Provider: name, Address: h.URL, Model: "m", Key: "k"}, got
}

func TestOpenAI(t *testing.T) {
	for _, name := range []string{OpenAI, Gemini} {
		a, got := provider(t, name, 200, `{"choices":[{"message":{"role":"assistant","content":"<think>hm</think>\nFine."}}]}`)
		out, err := Explain(context.Background(), a, "What?")
		if err != nil || out != "Fine." || got.path != "/chat/completions" || got.key != "Bearer k" || got.body["model"] != "m" {
			t.Fatal(name, out, err, got)
		}
		if _, sent := got.body["reasoning_effort"]; sent != (name == Gemini) {
			t.Fatal(name, got.body)
		}
	}
}

func TestClaude(t *testing.T) {
	t.Setenv("ANTHROPIC_BASE_URL", "http://127.0.0.1:1")
	t.Setenv("ANTHROPIC_API_KEY", "other")
	answer := `{"id":"x","type":"message","role":"assistant","model":"m","stop_reason":"end_turn","content":[{"type":"thinking","thinking":"","signature":"s"},{"type":"text","text":"Fine."}],"usage":{"input_tokens":1,"output_tokens":1}}`
	a, got := provider(t, Anthropic, 200, answer)
	for model, want := range map[string][2]bool{
		"claude-opus-5-6": {true, true}, "claude-sonnet-5-6": {true, true}, "claude-haiku-5-5": {true, false}, "claude-sonnet-5": {true, false}, "claude-haiku-4-5": {false, false},
	} {
		a.Model = model
		out, err := Explain(context.Background(), a, "What?")
		if err != nil || out != "Fine." || got.path != "/v1/messages" || got.key != "Bearer k" {
			t.Fatal(model, out, err, got)
		}
		_, effort := got.body["output_config"]
		if effort != want[0] || got.body["fallbacks"] == "default" != want[1] || got.beta != "" != want[1] {
			t.Fatal(model, got)
		}
	}
	a, _ = provider(t, Anthropic, 200, `{"id":"x","type":"message","role":"assistant","model":"m","stop_reason":"refusal","content":[],"usage":{"input_tokens":1,"output_tokens":1}}`)
	if _, err := Explain(context.Background(), a, "What?"); err == nil || !strings.Contains(err.Error(), "declined") {
		t.Fatal(err)
	}
}

func TestProblemsAreExplained(t *testing.T) {
	for _, x := range []struct {
		name, answer, want string
		status             int
	}{
		{Anthropic, `{"type":"error","error":{"type":"authentication_error","message":"no"}}`, "Anthropic refused the API key.", 401},
		{Anthropic, `{"type":"error","error":{"type":"not_found_error","message":"no"}}`, "Anthropic doesn't have a model called m.", 404},
		{Gemini, `[{"error":{"code":400,"message":"API key not valid."}}]`, "Google Gemini refused the request: API key not valid.", 400},
		{Gemini, `{}`, "Google Gemini says you've reached a limit. Try again later, or check your plan there.", 429},
	} {
		a, _ := provider(t, x.name, x.status, x.answer)
		var p *Problem
		if err := Check(context.Background(), a); !errors.As(err, &p) || p.Text != x.want {
			t.Fatal(err)
		}
	}
	a, _ := provider(t, OpenAI, 404, "no list here")
	if err := Check(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	a.Address = "http://127.0.0.1:1"
	if err := Check(context.Background(), a); err == nil || err.Error() != "The manager can't reach 127.0.0.1:1." {
		t.Fatal(err)
	}
}
