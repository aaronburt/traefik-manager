package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/aaronburt/traefik-manager/internal/store"
)

func TestSuggest(t *testing.T) {
	s, _, _ := setup(t)
	asked, sent, says := 0, "", ""
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b, _ := io.ReadAll(r.Body); r.Method == "POST" {
			asked, sent = asked+1, sent+string(b)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": says}}}})
	}))
	defer ai.Close()
	_ = s.Store.Update(func(d *store.Data) error {
		d.People = append(d.People, store.Person{ID: "2", Name: "Vi", Email: "vi@x.example", Role: store.Viewer})
		return nil
	})
	h := s.Handler()
	call := func(id, method, path string, in any) (int, map[string]any) {
		w := httptest.NewRecorder()
		if err := s.start(w, visitor(), id); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(in)
		r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		r.AddCookie(w.Result().Cookies()[0])
		w = httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	type m = map[string]any
	const path = "/api/assist/suggest"
	rule := m{"kind": "http/routers", "part": "rule", "ask": "Also answer /admin", "now": "Host(`app.example.com`)"}

	if code, _ := call("2", "POST", path, rule); code != http.StatusForbidden {
		t.Fatal(code)
	}
	if code, _ := call("1", "POST", path, rule); code != http.StatusConflict {
		t.Fatal(code)
	}
	settings := m{"on": true, "provider": "openai", "address": ai.URL + "/v1", "model": "m"}
	if code, out := call("1", "PUT", "/api/settings/assist", settings); code != 200 || len(out["places"].([]any)) != 3 {
		t.Fatal(code, out)
	}
	if _, out := call("1", "GET", "/api/state", nil); out["assist"] == nil {
		t.Fatal("an admin's page isn't told about Assist")
	}
	if _, out := call("2", "GET", "/api/state", nil); out["assist"] != nil {
		t.Fatal(out["assist"])
	}

	headers := m{"kind": "http/middlewares", "part": "extra", "type": "headers", "set": []string{"stsSeconds"}, "ask": "Add frame deny", "now": "customRequestHeaders:\n  X-Backend-Key: s3cr3t-7hQ2\n"}
	with := func(in m, k string, v any) m {
		out := m{k: v}
		for a, b := range in {
			if a != k {
				out[a] = b
			}
		}
		return out
	}
	if code, out := call("1", "POST", path, with(headers, "preview", true)); code != 200 || asked != 0 || out["masked"] != 1.0 || strings.Contains(out["question"].(string), "s3cr3t") {
		t.Fatal(code, asked, out)
	}

	for _, x := range []struct {
		name   string
		in     m
		says   string
		code   int
		result string
		text   string
	}{
		{"rule", rule, "<note>Adds a path on [domain 1].</note><result>\nHost(`[domain 1]`) && PathPrefix(`/admin`)\n</result>", 200, "Host(`app.example.com`) && PathPrefix(`/admin`)", "Adds a path on app.example.com."},
		{"rule on two lines", rule, "<note>ok</note><result>\n```\nHost(`[domain 1]`) &&\n  PathPrefix(`/admin`)\n```\n</result>", 200, "Host(`app.example.com`) && PathPrefix(`/admin`)", "ok"},
		{"unchanged", rule, "<note>It already does.</note><result>\nHost(`[domain 1]`)\n</result>", 200, "", "It already does."},
		{"only an answer", rule, "It answers one domain.", 200, "", "It answers one domain."},
		{"broken rule", rule, "<note>x</note><result>Host(</result>", 422, "", "wouldn't work"},
		{"unknown matcher", rule, "<note>x</note><result>Domain(`a.example`)</result>", 422, "", "wouldn't work"},
		{"made up mark", rule, "<note>x</note><result>Host(`[domain 7]`)</result>", 422, "", "hidden"},
		{"settings", headers, "<note>ok</note><result>\ncustomRequestHeaders:\n  X-Backend-Key: \"[hidden 1]\"\nframeDeny: true\n</result>", 200, "customRequestHeaders:\n  X-Backend-Key: \"s3cr3t-7hQ2\"\nframeDeny: true", "ok"},
		{"unknown setting", headers, "<note>x</note><result>noSuchThing: true</result>", 422, "", "noSuchThing"},
		{"set by a field", headers, "<note>x</note><result>stsSeconds: 5</result>", 422, "", "stsSeconds"},
		{"template", headers, "<note>x</note><result>frameDeny: '{{ env \"HOME\" }}'</result>", 422, "", "template"},
		{"whole service", m{"kind": "http/services", "part": "yaml", "ask": "Add a health check", "now": "loadBalancer:\n  servers:\n    - url: http://10.0.0.5:80\n"},
			"<note>ok</note><result>loadBalancer:\n  servers:\n    - url: http://[address 1]:80\n  healthCheck:\n    path: /\n</result>", 200, "loadBalancer:\n  servers:\n    - url: http://10.0.0.5:80\n  healthCheck:\n    path: /", "ok"},
		{"no question", with(rule, "ask", " "), "", 422, "", "Say what"},
		{"too long", with(headers, "now", strings.Repeat("# x\n", 9000)), "", 422, "", "too long"},
		{"no rule", with(rule, "kind", "udp/routers"), "", 422, "", "HTTP and TCP"},
		{"no such kind", with(rule, "kind", "tls/certificates"), "", 422, "", "can't help"},
		{"no such type", with(headers, "type", "nope"), "", 422, "", "no such setting"},
	} {
		says = x.says
		code, out := call("1", "POST", path, x.in)
		result, _ := out["result"].(string)
		note, _ := out["note"].(string)
		problem, _ := out["error"].(string)
		if code != x.code || result != x.result || !strings.Contains(note+problem, x.text) {
			t.Errorf("%s: %d %v", x.name, code, out)
		}
	}
	for _, private := range []string{"app.example.com", "s3cr3t", "10.0.0.5"} {
		if strings.Contains(sent, private) {
			t.Error("sent", private)
		}
	}

	call("1", "PUT", "/api/settings/assist", with(settings, "places", []string{"logs", "yaml"}))
	call("1", "PUT", "/api/settings/assist", settings)
	if !slices.Equal(s.Store.Get().Assist.Skip, []string{"rules"}) {
		t.Fatal(s.Store.Get().Assist.Skip)
	}
	if code, _ := call("1", "POST", path, rule); code != http.StatusConflict {
		t.Fatal(code)
	}
}
