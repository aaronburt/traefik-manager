package history

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
)

const (
	Off      = "off"
	Starting = "starting"
	On       = "on"
	Broken   = "broken"
)

type Status struct {
	State string `json:"state"`
	Error string `json:"error,omitempty"`
}

type Reader struct {
	URL     string
	Metrics string
	Dir     string
	HTTP    *http.Client
	Now     func() time.Time

	mu      sync.Mutex
	status  Status
	version string
	stale   bool

	filling sync.Mutex
	hours   map[string]map[int64]hour
	filled  int64
}

func New(address, metrics, dir string, client *http.Client) *Reader {
	return &Reader{URL: strings.TrimSuffix(address, "/"), Metrics: metrics, Dir: dir, HTTP: client, Now: time.Now, status: Status{State: Off}}
}

var errGone = errors.New("Prometheus can't be reached")

func (r *Reader) send(ctx context.Context, method, path string, form url.Values) (*http.Response, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, r.URL+path, body)
	if err != nil {
		return nil, errGone
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := r.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errGone
	}
	return res, nil
}

type point struct {
	at int64
	v  float64
}

func (p *point) UnmarshalJSON(b []byte) error {
	var at float64
	var v string
	if err := json.Unmarshal(b, &[]any{&at, &v}); err != nil {
		return err
	}
	f, err := strconv.ParseFloat(v, 64)
	p.at, p.v = int64(math.Round(at)), f
	return err
}

type series struct {
	Metric map[string]string `json:"metric"`
	Value  *point            `json:"value"`
	Values []point           `json:"values"`
}

func (r *Reader) ask(ctx context.Context, path string, form url.Values) ([]series, error) {
	res, err := r.send(ctx, http.MethodPost, "/api/v1/"+path, form)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var out struct {
		Status string
		Error  string
		Data   struct{ Result []series }
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(&out); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("Prometheus gave an answer the manager can't read")
	}
	if out.Status != "success" {
		return nil, fmt.Errorf("Prometheus refused: %s", out.Error)
	}
	return out.Data.Result, nil
}

func (r *Reader) now(ctx context.Context, q string, at time.Time) ([]series, error) {
	return r.ask(ctx, "query", url.Values{"query": {q}, "time": {stamp(at)}})
}

func (r *Reader) over(ctx context.Context, q string, from, to time.Time, step time.Duration) ([]series, error) {
	return r.ask(ctx, "query_range", url.Values{"query": {q}, "start": {stamp(from)}, "end": {stamp(to)}, "step": {span(step)}})
}

func stamp(t time.Time) string    { return strconv.FormatInt(t.Unix(), 10) }
func span(d time.Duration) string { return strconv.Itoa(int(d.Seconds())) + "s" }
func service(name string) string  { return strconv.Quote(name + "@file") }

func (r *Reader) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.status
}

func (r *Reader) Version() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.version
}

func (r *Reader) Ready() bool { return r.Status().State == On }

func (r *Reader) Check(ctx context.Context, seen bool) Status {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	s, version := r.look(ctx)
	if version != "" {
		if err := r.reload(ctx); err != nil {
			slog.Warn("could not reload Prometheus's config", "error", err)
		}
	}
	if s.State == Off && seen {
		s = Status{Broken, errGone.Error() + "."}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status = s
	if version != "" {
		r.version = version
	}
	return s
}

func (r *Reader) look(ctx context.Context) (Status, string) {
	res, err := r.send(ctx, http.MethodGet, "/api/v1/status/buildinfo", nil)
	if err != nil {
		return Status{State: Off}, ""
	}
	defer res.Body.Close()
	var build struct{ Data struct{ Version string } }
	if json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&build) != nil || build.Data.Version == "" {
		return Status{State: Off}, ""
	}
	up, err := r.now(ctx, `up{job="traefik"}`, r.Now())
	switch {
	case err != nil:
		return Status{State: Starting}, build.Data.Version
	case len(up) == 0:
		if any, err := r.now(ctx, `last_over_time(up{job="traefik"}[1h])`, r.Now()); err == nil && len(any) > 0 {
			return Status{State: On}, build.Data.Version
		}
		return Status{State: Starting}, build.Data.Version
	case up[0].Value != nil && up[0].Value.v == 0:
		return Status{On, "Prometheus can't read Traefik's metrics."}, build.Data.Version
	}
	return Status{State: On}, build.Data.Version
}

func (r *Reader) Save(ctx context.Context, keep store.History) error {
	if err := r.write(keep); err != nil {
		return err
	}
	if s := r.Status().State; s != On && s != Starting {
		return nil
	}
	return r.reload(ctx)
}

func (r *Reader) reload(ctx context.Context) error {
	r.mu.Lock()
	stale := r.stale
	r.mu.Unlock()
	if !stale {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := r.send(ctx, http.MethodPost, "/-/reload", nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<10))
		return fmt.Errorf("Prometheus didn't take the new settings: %s", strings.TrimSpace(string(b)))
	}
	r.mu.Lock()
	r.stale = false
	r.mu.Unlock()
	return nil
}

func (r *Reader) Used(ctx context.Context) (int64, error) {
	res, err := r.send(ctx, http.MethodGet, "/metrics", nil)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	sizes := map[string]bool{"prometheus_tsdb_storage_blocks_bytes": true, "prometheus_tsdb_wal_storage_size_bytes": true, "prometheus_tsdb_head_chunks_storage_size_bytes": true}
	total, found := 0.0, false
	lines := bufio.NewScanner(io.LimitReader(res.Body, 8<<20))
	for lines.Scan() {
		name, value, _ := strings.Cut(lines.Text(), " ")
		if !sizes[name] {
			continue
		}
		if v, err := strconv.ParseFloat(value, 64); err == nil {
			total, found = total+v, true
		}
	}
	if !found {
		return 0, errors.New("Prometheus doesn't say how much space it uses")
	}
	return int64(total), nil
}
