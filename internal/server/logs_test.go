package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/visits"
)

func TestLogsAreForAdminsOnly(t *testing.T) {
	s, _, _ := setup(t)
	s.LogFile = filepath.Join(t.TempDir(), "traefik.log")
	_ = s.Store.Update(func(d *store.Data) error {
		d.People = append(d.People, store.Person{ID: "2", Name: "Vi", Email: "vi@x.example", Role: store.Viewer})
		return nil
	})
	h := s.Handler()
	ask := func(id, path string) (int, string) {
		w := httptest.NewRecorder()
		if err := s.start(w, visitor(), id); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(w.Result().Cookies()[0])
		w = httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	for _, path := range []string{"/api/logs/traefik", "/api/logs/requests"} {
		if code, _ := ask("2", path); code != http.StatusForbidden {
			t.Fatal(path, code)
		}
	}
	if _, body := ask("1", "/api/logs/traefik"); !strings.Contains(body, `"broken"`) {
		t.Fatal(body)
	}
	if err := os.WriteFile(s.LogFile, []byte("2026-12-30T13:00:00Z INF Hello\n2026-12-30T13:00:01Z ERR Oh no\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, body := ask("1", "/api/logs/traefik?level=error"); code != http.StatusOK || !strings.Contains(body, "Oh no") || strings.Contains(body, "Hello") {
		t.Fatal(code, body)
	}
	if _, body := ask("1", "/api/logs/requests"); !strings.Contains(body, `"off"`) {
		t.Fatal(body)
	}
}

func TestOwnPollingIsLeftOutButFailuresAreNot(t *testing.T) {
	s, _, _ := setup(t)
	host := s.PublicURL.Hostname()
	for q, want := range map[visits.Request]bool{
		{Domain: host, Path: "/api/logs/traefik", Status: 200, Route: "panel"}: true,
		{Domain: host, Path: "/api/logs/traefik", Status: 401, Route: "panel"}: false,
		{Domain: host, Path: "/api/sign-in", Status: 200, Route: "panel"}:      false,
		{Domain: "other.example", Path: "/api/me", Status: 200}:                false,
		{Domain: "127.0.0.1", Path: "/metrics", Status: 404}:                   true,
		{Domain: "other.example", Path: "/metrics", Status: 404}:               false,
	} {
		if s.ownPolling(q) != want {
			t.Fatal(q)
		}
	}
}
