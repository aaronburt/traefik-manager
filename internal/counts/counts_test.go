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
	v := r.View()
	if len(v.Series[1]) != 24 || v.Series[1][23] != 5 || v.Series[1][21] != 30 || v.Series[1][20] != -1 || v.Millis[1] != -1 {
		t.Fatal(v.Series[1], v.Millis)
	}
	again.Now = func() time.Time { return now.Add(40 * time.Hour) }
	again.Collect(context.Background(), true)
	if got := again.View().Routes["shop"]; got != [5]int{0, 0, 35, 35, 35} {
		t.Fatal(got)
	}
}

func TestErrorsAndTiming(t *testing.T) {
	ok, bad, sum, count := 10.0, 0.0, 100.0, 1000.0
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "traefik_router_requests_total{code=\"200\",router=\"shop@file\"} %g\n", ok)
		fmt.Fprintf(w, "traefik_router_requests_total{code=\"502\",router=\"shop@file\"} %g\n", bad)
		fmt.Fprintf(w, "traefik_router_request_duration_seconds_sum{code=\"200\",router=\"shop@file\"} %g\n", sum)
		fmt.Fprintf(w, "traefik_router_request_duration_seconds_count{code=\"200\",router=\"shop@file\"} %g\n", count)
	}))
	defer web.Close()
	r, err := Open(filepath.Join(t.TempDir(), "counts.json"), web.URL, web.Client())
	if err != nil {
		t.Fatal(err)
	}
	r.d.Since, r.d.Last = time.Now(), map[string]float64{}
	r.Collect(context.Background(), true)
	if v := r.View(); v.Millis[0] != -1 {
		t.Fatal("totals from before timing began were counted", v.Millis)
	}
	ok, bad, sum, count = ok+3, bad+1, sum+0.2, count+4
	r.Collect(context.Background(), true)
	v := r.View()
	if v.Failed["shop"] != [5]int{1, 1, 1, 1, 1} {
		t.Fatal(v.Failed)
	}
	if v.Millis[0] != 50 || v.Errors[0] <= 0 || v.Errors[0] >= 0.5 {
		t.Fatal(v.Millis, v.Errors)
	}
}
