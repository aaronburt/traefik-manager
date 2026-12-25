package counts

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
)

const (
	step = 5 * time.Minute
	fine = 25 * time.Hour
	keep = 30 * 24 * time.Hour
	save = time.Minute
)

var Periods = [5]time.Duration{time.Hour, 24 * time.Hour, 72 * time.Hour, 7 * 24 * time.Hour, keep}

type data struct {
	Since   time.Time                    `json:"since,omitzero"`
	Started float64                      `json:"started,omitempty"`
	Last    map[string]float64           `json:"last,omitempty"`
	Buckets map[int64]map[string]float64 `json:"buckets,omitempty"`
}

type Recorder struct {
	URL  string
	HTTP *http.Client
	Path string
	Now  func() time.Time

	mu     sync.Mutex
	d      data
	seen   bool
	broken string
	saved  time.Time
}

type View struct {
	Since  time.Time         `json:"since,omitzero"`
	Routes map[string][5]int `json:"routes"`
}

func Open(path, metrics string, client *http.Client) (*Recorder, error) {
	r := &Recorder{URL: metrics, HTTP: client, Path: path, Now: time.Now}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &r.d); err != nil {
		slog.Warn("the saved request counts are damaged, so counting starts again", "error", err)
		r.d = data{}
	}
	return r, nil
}

type sample struct {
	started float64
	series  map[string]float64
}

func route(series string) (string, bool) {
	_, rest, ok := strings.Cut(series, `router="`)
	if !ok {
		return "", false
	}
	name, _, ok := strings.Cut(rest, `"`)
	if !ok {
		return "", false
	}
	return strings.CutSuffix(name, "@file")
}

func parse(in io.Reader) (sample, error) {
	out := sample{series: map[string]float64{}}
	lines := bufio.NewScanner(in)
	lines.Buffer(make([]byte, 64<<10), 1<<20)
	traefik := false
	for lines.Scan() {
		line := lines.Text()
		traefik = traefik || strings.HasPrefix(line, "traefik_")
		i := strings.LastIndexByte(line, ' ')
		if i < 0 || strings.HasPrefix(line, "#") {
			continue
		}
		name, value := line[:i], line[i+1:]
		isStart := name == "process_start_time_seconds"
		if !isStart && !strings.HasPrefix(name, "traefik_router_requests_total{") {
			continue
		}
		v, err := strconv.ParseFloat(value, 64)
		if err != nil {
			continue
		}
		if isStart {
			out.started = v
		} else if _, ok := route(name); ok {
			out.series[name] = v
		}
	}
	if err := lines.Err(); err != nil {
		return out, err
	}
	if !traefik {
		return out, errors.New("that address does not answer with Traefik's metrics")
	}
	return out, nil
}

func (r *Recorder) fetch(ctx context.Context) (sample, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.URL, nil)
	if err != nil {
		return sample{}, errors.New("the metrics address is not valid")
	}
	if u, err := url.Parse(r.URL); err == nil && u.User != nil {
		pw, _ := u.User.Password()
		req.SetBasicAuth(u.User.Username(), pw)
	}
	res, err := r.HTTP.Do(req)
	if err != nil {
		return sample{}, errors.New("Traefik's metrics can't be reached")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return sample{}, fmt.Errorf("Traefik's metrics answered %s", res.Status)
	}
	return parse(io.LimitReader(res.Body, 32<<20))
}

func (r *Recorder) Collect(ctx context.Context, enabled bool) {
	s, err := r.fetch(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		r.seen, r.broken = false, ""
		if enabled {
			r.broken = err.Error()
		}
		return
	}
	r.broken, r.seen = "", len(s.series) > 0
	if !enabled && !r.seen {
		return
	}
	now := r.Now().UTC()
	if r.d.Since.IsZero() {
		r.d.Since, r.d.Started, r.d.Last = now, s.started, s.series
		r.write(now)
		return
	}
	if s.started != r.d.Started {
		r.d.Last = nil
	}
	added := map[string]float64{}
	for series, v := range s.series {
		was := r.d.Last[series]
		if v < was {
			was = 0
		}
		if name, _ := route(series); v > was {
			added[name] += v - was
		}
	}
	next := maps.Clone(r.d.Last)
	if next == nil {
		next = map[string]float64{}
	}
	maps.Copy(next, s.series)
	r.d.Started, r.d.Last = s.started, next
	if len(added) > 0 {
		at := now.Truncate(step).Unix()
		if r.d.Buckets == nil {
			r.d.Buckets = map[int64]map[string]float64{}
		}
		if r.d.Buckets[at] == nil {
			r.d.Buckets[at] = map[string]float64{}
		}
		for name, n := range added {
			r.d.Buckets[at][name] += n
		}
	}
	if now.Sub(r.saved) >= save {
		r.compact(now)
		r.write(now)
	}
}

func (r *Recorder) compact(now time.Time) {
	for at, routes := range r.d.Buckets {
		t := time.Unix(at, 0)
		switch hour := t.Truncate(time.Hour).Unix(); {
		case now.Sub(t) > keep:
			delete(r.d.Buckets, at)
		case now.Sub(t) > fine && hour != at:
			if r.d.Buckets[hour] == nil {
				r.d.Buckets[hour] = map[string]float64{}
			}
			for name, n := range routes {
				r.d.Buckets[hour][name] += n
			}
			delete(r.d.Buckets, at)
		}
	}
}

func (r *Recorder) write(now time.Time) {
	b, err := json.Marshal(r.d)
	if err == nil {
		err = store.WriteFile(r.Path, b, 0o600)
	}
	if err != nil {
		slog.Warn("could not save the request counts", "error", err)
		return
	}
	r.saved = now
}

func (r *Recorder) Flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.d.Since.IsZero() {
		r.write(r.Now().UTC())
	}
}

func (r *Recorder) Status() (seen bool, broken string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.seen, r.broken
}

func (r *Recorder) View() View {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.Now().UTC()
	sums := map[string]*[5]float64{}
	for at, routes := range r.d.Buckets {
		age := now.Sub(time.Unix(at, 0))
		for name, n := range routes {
			if sums[name] == nil {
				sums[name] = &[5]float64{}
			}
			for i, p := range Periods {
				if age < p {
					sums[name][i] += n
				}
			}
		}
	}
	out := View{Since: r.d.Since, Routes: map[string][5]int{}}
	for name, s := range sums {
		var n [5]int
		for i, v := range s {
			n[i] = int(v)
		}
		out.Routes[name] = n
	}
	return out
}
