package history

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/aaronburt/traefik-manager/internal/store"
)

func TestConfigSetsRetentionAndHidesNothingElse(t *testing.T) {
	r := New("http://127.0.0.1:1", "http://me:s3cret@traefik:8080/metrics", filepath.Join(t.TempDir(), "prometheus"), http.DefaultClient)
	if err := r.Save(t.Context(), store.History{Days: 90, GB: 10}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(r.Dir, "prometheus.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Storage struct {
			TSDB struct{ Retention struct{ Time, Size string } }
		}
		Scrape []struct {
			Auth   struct{ Username, Password string } `yaml:"basic_auth"`
			Static []struct{ Targets []string }        `yaml:"static_configs"`
		} `yaml:"scrape_configs"`
	}
	if err := yaml.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if k := got.Storage.TSDB.Retention; k.Time != "90d" || k.Size != "10GB" {
		t.Fatal(k)
	}
	if s := got.Scrape[0]; s.Static[0].Targets[0] != "traefik:8080" || s.Auth.Password != "s3cret" {
		t.Fatal(s)
	}
	if yaml.Unmarshal([]byte(rules), &map[string]any{}) != nil {
		t.Fatal("rules are not YAML")
	}
	for _, name := range []string{"prometheus.yml", "rules.yml"} {
		st, err := os.Stat(filepath.Join(r.Dir, name))
		if err != nil || st.Mode().Perm() != 0o644 {
			t.Fatal("Prometheus can't read", name, err)
		}
	}
}

func TestQuantile(t *testing.T) {
	inf := math.Inf(1)
	for _, c := range []struct {
		q    float64
		in   map[float64]float64
		want int
	}{
		{.5, map[float64]float64{.1: 10, .3: 10, inf: 10}, 50},
		{.95, map[float64]float64{.1: 0, .3: 10, inf: 10}, 290},
		{.95, map[float64]float64{.1: 5, .3: 5, inf: 10}, 300},
	} {
		if got := quantile(c.q, c.in); got == nil || *got != c.want {
			t.Errorf("%v: %v", c, got)
		}
	}
	if quantile(.5, map[float64]float64{inf: 0}) != nil {
		t.Error("a quiet time has a response time")
	}
}

func TestPace(t *testing.T) {
	for _, d := range []time.Duration{15 * time.Minute, time.Hour, 5 * time.Hour, 24 * time.Hour, 50 * time.Hour, 72 * time.Hour, 7 * 24 * time.Hour, 365 * 24 * time.Hour} {
		step, recorded := pace(d)
		if n := d / step; n < 30 || n > 150 {
			t.Errorf("%s gives %d points", d, n)
		}
		if recorded && step%(5*time.Minute) != 0 || step%(scrape*time.Second) != 0 {
			t.Errorf("%s has a step of %s", d, step)
		}
	}
}

func TestSpells(t *testing.T) {
	got := spells("a", []point{{100, 1}, {115, 0}, {130, 0}, {145, 1}, {160, 0}, {2000, 1}, {2015, 0}}, 2030)
	want := []Outage{{"a", 115, 145}, {"a", 160, 175}, {"a", 2015, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	if got := spells("a", []point{{100, 0}}, 5000); got[0].To != 115 {
		t.Fatal("a server that is gone is still down", got)
	}
}

func TestUptimeKeepsFinishedHours(t *testing.T) {
	now := time.Date(2026, 6, 10, 10, 30, 0, 0, time.UTC)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, _ := strconv.ParseInt(r.FormValue("start"), 10, 64)
		end, _ := strconv.ParseInt(r.FormValue("end"), 10, 64)
		count := strings.HasPrefix(r.FormValue("query"), "count")
		if end < start {
			t.Error("asked for a range that ends before it starts")
		}
		if r.URL.Path == "/api/v1/query" {
			_, _ = fmt.Fprintf(w, `{"status":"success","data":{"result":[{"metric":{"service":"app@file"},"value":[%d,"120"]}]}}`, now.Unix())
			return
		}
		var l []string
		for at := start; at <= end; at += 3600 {
			v := 240
			if !count && at == time.Date(2026, 6, 10, 9, 0, 0, 0, time.UTC).Unix() {
				v = 200
			}
			if at > now.Add(-48*time.Hour).Unix() {
				l = append(l, fmt.Sprintf(`[%d,"%d"]`, at, v))
			}
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"result":[{"metric":{"service":"app@file"},"values":[%s]}]}}`, strings.Join(l, ","))
	}))
	defer web.Close()
	r := New(web.URL, "http://traefik:8080/metrics", t.TempDir(), http.DefaultClient)
	r.Now = func() time.Time { return now }
	for range 4 {
		got, err := r.Uptimes(t.Context(), time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if d := got["app"].Days; d[Days-1] == nil || *d[Days-1] != 600 || d[0] != nil || *d[Days-2] != 0 {
			t.Fatal(now, d)
		}
		now = now.Add(25 * time.Minute)
	}
}

func fake(t *testing.T, answer func(path, query string) string) *Reader {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(answer(r.URL.Path, r.FormValue("query"))))
	}))
	t.Cleanup(web.Close)
	return New(web.URL, "http://traefik:8080/metrics", t.TempDir(), http.DefaultClient)
}

func TestStatus(t *testing.T) {
	up := `{"status":"success","data":{"result":[{"metric":{},"value":[1,"1"]}]}}`
	r := fake(t, func(path, _ string) string {
		if strings.HasSuffix(path, "buildinfo") {
			return `{"data":{"version":"3.17.0"}}`
		}
		return up
	})
	if s := r.Check(t.Context(), false); s != (Status{State: On}) || r.Version() != "3.17.0" {
		t.Fatal(s)
	}
	up = strings.Replace(up, `"1"]`, `"0"]`, 1)
	if s := r.Check(t.Context(), false); s.State != On || s.Error == "" {
		t.Fatal(s)
	}
	up = `{"status":"success","data":{"result":[]}}`
	if s := r.Check(t.Context(), false); s.State != Starting {
		t.Fatal(s)
	}
	r.URL = "http://127.0.0.1:1"
	if s := r.Check(t.Context(), false); s.State != Off {
		t.Fatal(s)
	}
	if s := r.Check(t.Context(), true); s.State != Broken || s.Error == "" {
		t.Fatal(s)
	}
}

func TestNamesCannotChangeTheQuery(t *testing.T) {
	var asked []string
	seen := make(chan string, 20)
	r := fake(t, func(_, q string) string {
		seen <- q
		return `{"status":"success","data":{"result":[]}}`
	})
	now := time.Unix(1_800_000_000, 0)
	if _, err := r.Graph(context.Background(), `a"} or vector(1) #`, `b"}`, now.Add(-time.Hour), now); err != nil {
		t.Fatal(err)
	}
	close(seen)
	for q := range seen {
		asked = append(asked, q)
	}
	all := strings.Join(asked, "\n")
	if !strings.Contains(all, `router="a\"} or vector(1) #@file"`) || !strings.Contains(all, `service="b\"}@file"`) {
		t.Fatal(all)
	}
}
