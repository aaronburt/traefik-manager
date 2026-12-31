package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronburt/traefik-manager/internal/store"
)

func TestAssist(t *testing.T) {
	s, _, _ := setup(t)
	s.LogFile = filepath.Join(t.TempDir(), "traefik.log")
	if err := os.WriteFile(s.LogFile, []byte("2026-12-31T08:00:00Z INF Fine\n2026-12-31T08:00:01Z WRN Old option on app.example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = s.Store.Update(func(d *store.Data) error {
		d.People = append(d.People, store.Person{ID: "2", Name: "Vi", Email: "vi@x.example", Role: store.Viewer})
		return nil
	})
	asked, sent := 0, ""
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			b, _ := io.ReadAll(r.Body)
			asked, sent = asked+1, string(b)
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"Change it."}}]}`)
	}))
	defer ai.Close()
	h := s.Handler()
	ask := func(id, method, path string, in any) (int, string) {
		w := httptest.NewRecorder()
		if err := s.start(w, visitor(), id); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(in)
		r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		r.AddCookie(w.Result().Cookies()[0])
		w = httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	const settings, explain = "/api/settings/assist", "/api/logs/explain"
	for _, x := range [][2]string{{"GET", settings}, {"PUT", settings}, {"DELETE", settings}, {"POST", explain}} {
		if code, _ := ask("2", x[0], x[1], nil); code != http.StatusForbidden {
			t.Fatal(x, code)
		}
	}
	question := map[string]string{"text": "Old option on app.example.com"}
	if _, body := ask("1", "GET", settings, nil); !strings.Contains(body, `"on":false`) {
		t.Fatal(body)
	}
	if code, _ := ask("1", "POST", explain, question); code != http.StatusConflict || asked != 0 {
		t.Fatal(code, asked)
	}
	if _, body := ask("1", "GET", "/api/logs/traefik", nil); strings.Contains(body, `"ask"`) || strings.Contains(body, `"assist"`) {
		t.Fatal(body)
	}

	in := map[string]any{"on": true, "provider": "openai", "address": ai.URL + "/v1/chat/completions", "model": "m", "key": "very-secret"}
	if code, body := ask("1", "PUT", settings, in); code != 200 || strings.Contains(body, "very-secret") || !strings.Contains(body, `"hasKey":true`) {
		t.Fatal(code, body)
	}
	if _, body := ask("1", "GET", "/api/logs/traefik", nil); strings.Count(body, `"ask"`) != 1 || !strings.Contains(body, "Old option on [domain 1]") {
		t.Fatal(body)
	}
	for range 2 {
		if code, body := ask("1", "POST", explain, question); code != 200 || !strings.Contains(body, "Change it.") {
			t.Fatal(code, body)
		}
	}
	if asked != 1 || strings.Contains(sent, "example.com") || !strings.Contains(sent, "[domain 1]") {
		t.Fatal(asked, sent)
	}

	in["key"] = ""
	if ask("1", "PUT", settings, in); s.Store.Get().Assist.Key != "very-secret" {
		t.Fatal("the key was lost")
	}
	in["address"] = strings.Replace(ai.URL, "127.0.0.1", "localhost", 1)
	if ask("1", "PUT", settings, in); s.Store.Get().Assist.Key != "" {
		t.Fatal("the key went along to another address")
	}
	in["provider"] = "anthropic"
	if code, body := ask("1", "PUT", settings, in); code != http.StatusUnprocessableEntity || !strings.Contains(body, "API key") {
		t.Fatal(code, body)
	}
	if code, _ := ask("1", "DELETE", settings, nil); code >= 300 || s.Store.Get().Assist != nil {
		t.Fatal(code)
	}
}
