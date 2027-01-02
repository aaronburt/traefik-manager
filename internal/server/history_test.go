package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aaronburt/traefik-manager/internal/history"
	"github.com/aaronburt/traefik-manager/internal/store"
)

func historyServer(t *testing.T) (*Server, func(role, method, path string, body any) (int, string), *atomic.Bool) {
	s, h, _ := setup(t)
	refuse := &atomic.Bool{}
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/-/reload":
			if refuse.Load() {
				http.Error(w, "bad config", http.StatusInternalServerError)
			}
		case r.URL.Path == "/metrics":
			_, _ = io.WriteString(w, "prometheus_tsdb_storage_blocks_bytes 1000\nprometheus_tsdb_wal_storage_size_bytes 24\n")
		case strings.HasSuffix(r.URL.Path, "/buildinfo"):
			_, _ = io.WriteString(w, `{"data":{"version":"3.17.0"}}`)
		case strings.Contains(r.FormValue("query"), "avg_over_time(traefik_service_server_up"):
			_, _ = io.WriteString(w, `{"status":"success","data":{"result":[{"metric":{"url":"http://me:secret@10.0.0.1/x"},"values":[[3600,"0"]]}]}}`)
		case strings.HasPrefix(r.FormValue("query"), "traefik_service_server_up"):
			_, _ = io.WriteString(w, `{"status":"success","data":{"result":[{"metric":{"url":"http://me:secret@10.0.0.1/x"},"values":[[3000,"0"],[3015,"1"]]}]}}`)
		default:
			_, _ = io.WriteString(w, `{"status":"success","data":{"result":[{"metric":{},"value":[1,"1"]}]}}`)
		}
	}))
	t.Cleanup(prom.Close)
	s.History = history.New(prom.URL, "http://traefik:8080/metrics", filepath.Join(t.TempDir(), "prometheus"), http.DefaultClient)
	_ = s.Store.Update(func(d *store.Data) error {
		d.People = append(d.People, store.Person{ID: "2", Name: "Vi", Email: "vi@x.example", Role: store.Viewer})
		return nil
	})
	u, _ := url.Parse(h.URL)
	return s, func(role, method, path string, body any) (int, string) {
		t.Helper()
		w := httptest.NewRecorder()
		if err := s.start(w, visitor(), map[string]string{store.Admin: "1", store.Viewer: "2"}[role]); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(body)
		r, _ := http.NewRequest(method, u.String()+path, bytes.NewReader(b))
		for _, c := range w.Result().Cookies() {
			r.AddCookie(c)
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(out)
	}, refuse
}

func TestHistoryNeedsPrometheus(t *testing.T) {
	s, call, _ := historyServer(t)
	if code, _ := call(store.Viewer, "GET", "/api/history?from=3600&to=0", nil); code != http.StatusServiceUnavailable {
		t.Fatal(code)
	}
	s.checkHistory(t.Context())
	if !s.Store.Get().KeepHistory().Seen {
		t.Fatal("forgot that Prometheus was there")
	}
	for path, want := range map[string]int{
		"/api/history?from=3600&to=0": 200, "/api/uptime?zone=Europe/London": 200,
		"/api/history?from=60&to=0": 400, "/api/history?from=0&to=3600": 400, "/api/history?from=99999999999&to=0": 400, "/api/history": 400,
	} {
		if code, body := call(store.Viewer, "GET", path, nil); code != want {
			t.Error(path, code, body)
		}
	}
}

func TestViewersSeeOutagesWithoutSecrets(t *testing.T) {
	s, call, _ := historyServer(t)
	s.checkHistory(t.Context())
	if _, body := call(store.Viewer, "GET", "/api/uptime/app", nil); strings.Contains(body, "secret") || !strings.Contains(body, "10.0.0.1") {
		t.Fatal(body)
	}
	if code, _ := call(store.Viewer, "GET", "/api/settings/history", nil); code != http.StatusForbidden {
		t.Fatal(code)
	}
}

func TestHistorySettings(t *testing.T) {
	s, call, refuse := historyServer(t)
	s.checkHistory(t.Context())
	config := func() string {
		b, _ := os.ReadFile(filepath.Join(s.History.Dir, "prometheus.yml"))
		return string(b)
	}
	if code, body := call(store.Admin, "GET", "/api/settings/history", nil); code != 200 || body != `{"state":"on","days":365,"gb":5,"used":1024}`+"\n" {
		t.Fatal(code, body)
	}
	if code, _ := call(store.Admin, "PUT", "/api/settings/history", map[string]int{"days": 1, "gb": 5}); code != http.StatusUnprocessableEntity {
		t.Fatal(code)
	}
	if code, body := call(store.Admin, "PUT", "/api/settings/history", map[string]int{"days": 90, "gb": 10}); code != 200 || !strings.Contains(config(), "90d") {
		t.Fatal(code, body, config())
	}
	refuse.Store(true)
	if code, _ := call(store.Admin, "PUT", "/api/settings/history", map[string]int{"days": 30, "gb": 10}); code != http.StatusBadGateway {
		t.Fatal(code)
	}
	if k := s.Store.Get().KeepHistory(); k.Days != 90 || !strings.Contains(config(), "90d") {
		t.Fatal("kept a setting Prometheus refused", k, config())
	}
}
