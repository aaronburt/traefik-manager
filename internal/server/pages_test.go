package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
)

func TestErrorPages(t *testing.T) {
	s, h, c := setup(t)
	const page = "<h1>{{status}} {{message}}</h1><script>let a = 1</script>"
	add := func(name, html string) (int, map[string]string) {
		b, _ := json.Marshal(map[string]string{"name": name, "html": html})
		r, err := c.Post(h.URL+"/api/error-pages", "application/json", strings.NewReader(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		out := map[string]string{}
		_ = json.NewDecoder(r.Body).Decode(&out)
		return r.StatusCode, out
	}
	if code, _ := add("down", page); code != 401 {
		t.Fatal("added without signing in:", code)
	}
	w := httptest.NewRecorder()
	if err := s.start(w, visitor(), "1"); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(h.URL)
	c.Jar.SetCookies(u, w.Result().Cookies())
	if code, out := add("down", page); code != 422 || !strings.Contains(out["error"], "no route") {
		t.Fatal("no route to the manager:", code, out)
	}
	conf := "http:\n  routers:\n    panel: {rule: Host(`" + u.Hostname() + "`), service: me}\n  services:\n    me: {loadBalancer: {servers: [{url: 'http://manager:9000'}]}}\n"
	if err := os.WriteFile(filepath.Join(s.Config.Dir, "a.yml"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../down", "", "a/b"} {
		if code, _ := add(name, page); code != 422 {
			t.Errorf("name %q: %d", name, code)
		}
	}
	code, out := add("down", page)
	if code != 201 || out["service"] != "me" || !strings.HasPrefix(out["query"], "/error-pages/down-") || !strings.HasSuffix(out["query"], "/{status}") {
		t.Fatal(code, out)
	}

	get := func(host, path string) (int, string, http.Header) {
		r, _ := http.NewRequest("GET", h.URL+path, nil)
		r.Host = host
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b), res.Header
	}
	path := strings.Replace(out["query"], "{status}", "503", 1)
	if code, b, hd := get("shop.example", path); code != 200 || b != "<h1>503 Service Unavailable</h1><script>let a = 1</script>" || hd.Get("Content-Security-Policy") != "" {
		t.Error(code, b, hd)
	}
	if _, _, hd := get(u.Host, path); hd.Get("Content-Security-Policy") != sandbox {
		t.Error("a page runs as the panel:", hd)
	}
	for _, p := range []string{"/error-pages/..%2Fa/503", "/error-pages/nothing/503", strings.Replace(out["query"], "{status}", "<b>", 1)} {
		if code, _, _ := get("shop.example", p); code != 404 {
			t.Error(p, code)
		}
	}

	r, err := c.PostForm(h.URL+"/api/error-pages/preview", url.Values{"html": {page}, "status": {"404"}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if !strings.Contains(string(b), "404 Not Found") || !strings.HasPrefix(r.Header.Get("Content-Security-Policy"), sandbox) {
		t.Error("preview:", string(b), r.Header)
	}

	dir := filepath.Join(s.Config.Dir, "error-pages")
	old := time.Now().Add(-48 * time.Hour)
	for _, n := range []string{"used-00000001.html", "undo-00000002.html", "gone-00000003.html", "mine.html"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600)
		_ = os.Chtimes(filepath.Join(dir, n), old, old)
	}
	_ = os.WriteFile(filepath.Join(s.Config.Dir, "a.yml"), []byte(conf+"  middlewares:\n    used: {errors: {status: ['500'], service: me, query: '/error-pages/used-00000001/{status}'}}\n"), 0o600)
	_ = s.Store.Update(func(d *store.Data) error {
		d.Applied = &store.Applied{Before: map[string]string{"a.yml": "undo-00000002"}}
		return nil
	})
	if code, _ := add("other", page); code != 201 {
		t.Fatal(code)
	}
	for n, want := range map[string]bool{"used-00000001.html": true, "undo-00000002.html": true, "gone-00000003.html": false, "mine.html": true} {
		if _, err := os.Stat(filepath.Join(dir, n)); (err == nil) != want {
			t.Error(n, "kept:", err == nil)
		}
	}
}
