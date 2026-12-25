package counts

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEnable(t *testing.T) {
	in := "# main\nentryPoints:\n  web: {address: \":80\"}"
	out, err := Enable([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), in+"\n") || !Enabled(out) || Enabled([]byte(in)) {
		t.Fatalf("got %q", out)
	}
	for _, bad := range []string{"metrics: {prometheus: {}}\n", "{entryPoints: {}}\n", "a: 1\n---\nb: 2\n", "a: [\n", "a: 1\n...\n"} {
		if _, err := Enable([]byte(bad)); err == nil {
			t.Errorf("%q was changed", bad)
		}
	}
}

func TestCounting(t *testing.T) {
	started, hits := 1.0, 100.0
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "process_start_time_seconds %g\ntraefik_config_reloads_total 1\n", started)
		fmt.Fprintf(w, "traefik_router_requests_total{code=\"200\",router=\"shop@file\",service=\"a\"} %g\n", hits)
	}))
	defer web.Close()
	path := filepath.Join(t.TempDir(), "counts.json")
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	r, err := Open(path, web.URL, web.Client())
	if err != nil {
		t.Fatal(err)
	}
	r.Now = func() time.Time { return now }
	collect := func(n float64) { hits = n; r.Collect(context.Background(), true) }
	collect(100)
	collect(130)
	now = now.Add(2 * time.Hour)
	started = 2
	collect(5)
	if got := r.View().Routes["shop"]; got != [5]int{5, 35, 35, 35, 35} {
		t.Fatal(got)
	}
	r.Flush()
	again, err := Open(path, web.URL, web.Client())
	if err != nil {
		t.Fatal(err)
	}
	again.Now = func() time.Time { return now.Add(40 * time.Hour) }
	again.Collect(context.Background(), true)
	if got := again.View().Routes["shop"]; got != [5]int{0, 0, 35, 35, 35} {
		t.Fatal(got)
	}
}
