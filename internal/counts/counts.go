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
	"math"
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

var bars = [5]struct {
	n    int
	each time.Duration
}{{12, step}, {24, time.Hour}, {24, 3 * time.Hour}, {28, 6 * time.Hour}, {30, 24 * time.Hour}}

const (
	requests = "traefik_router_requests_total{"
	seconds  = "traefik_router_request_duration_seconds_sum{"
	timed    = "traefik_router_request_duration_seconds_count{"
)

type detail struct {
	Requests float64 `json:"n,omitempty"`
	Errors   float64 `json:"e,omitempty"`
	Seconds  float64 `json:"s,omitempty"`
	Timed    float64 `json:"c,omitempty"`
}

func (d *detail) add(o detail) {
	d.Requests += o.Requests
	d.Errors += o.Errors
	d.Seconds += o.Seconds
	d.Timed += o.Timed
}

type data struct {
	Since   time.Time                    `json:"since,omitzero"`
	Started float64                      `json:"started,omitempty"`
	Last    map[string]float64           `json:"last,omitempty"`
	Buckets map[int64]map[string]float64 `json:"buckets,omitempty"`
	Details map[int64]detail             `json:"details,omitempty"`
	Failed  map[int64]map[string]float64 `json:"failed,omitempty"`
	Timing  bool                         `json:"timing,omitempty"`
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
	Errors [5]float64        `json:"errors"`
	Millis [5]int            `json:"ms"`
	Series [5][]int          `json:"series"`
	Failed map[string][5]int `json:"failed"`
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
		if !isStart && !strings.HasPrefix(name, requests) && !strings.HasPrefix(name, seconds) && !strings.HasPrefix(name, timed) {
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
		r.d.Since, r.d.Started, r.d.Last, r.d.Timing = now, s.started, s.series, true
		r.write(now)
		return
	}
	if s.started != r.d.Started {
		r.d.Last = nil
	}
	added, failed, total := map[string]float64{}, map[string]float64{}, detail{}
	for series, v := range s.series {
		was := r.d.Last[series]
		if v < was {
			was = 0
		}
		if v <= was {
			continue
		}
		switch n := v - was; {
		case strings.HasPrefix(series, requests):
			name, _ := route(series)
			added[name] += n
			total.Requests += n
			if strings.Contains(series, `code="5`) {
				total.Errors += n
				failed[name] += n
			}
		case !r.d.Timing:
		case strings.HasPrefix(series, seconds):
			total.Seconds += n
		default:
			total.Timed += n
		}
	}
	next := maps.Clone(r.d.Last)
	if next == nil {
		next = map[string]float64{}
	}
	maps.Copy(next, s.series)
	r.d.Started, r.d.Last, r.d.Timing = s.started, next, true
	at := now.Truncate(step).Unix()
	if total != (detail{}) {
		if r.d.Details == nil {
			r.d.Details = map[int64]detail{}
		}
		sum := r.d.Details[at]
		sum.add(total)
		r.d.Details[at] = sum
	}
	r.d.Buckets = put(r.d.Buckets, at, added)
	r.d.Failed = put(r.d.Failed, at, failed)
	if now.Sub(r.saved) >= save {
		compact(r.d.Buckets, now)
		compact(r.d.Failed, now)
		r.compactDetails(now)
		r.write(now)
	}
}

func put(buckets map[int64]map[string]float64, at int64, values map[string]float64) map[int64]map[string]float64 {
	if len(values) == 0 {
		return buckets
	}
	if buckets == nil {
		buckets = map[int64]map[string]float64{}
	}
	if buckets[at] == nil {
		buckets[at] = map[string]float64{}
	}
	for name, n := range values {
		buckets[at][name] += n
	}
	return buckets
}

func compact(buckets map[int64]map[string]float64, now time.Time) {
	for at, routes := range buckets {
		t := time.Unix(at, 0)
		switch hour := t.Truncate(time.Hour).Unix(); {
		case now.Sub(t) > keep:
			delete(buckets, at)
		case now.Sub(t) > fine && hour != at:
			put(buckets, hour, routes)
			delete(buckets, at)
		}
	}
}

func totals(buckets map[int64]map[string]float64, now time.Time) map[string][5]int {
	sums := map[string]*[5]float64{}
	for at, routes := range buckets {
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
	out := map[string][5]int{}
	for name, s := range sums {
		var n [5]int
		for i, v := range s {
			n[i] = int(v)
		}
		out[name] = n
	}
	return out
}

func (r *Recorder) compactDetails(now time.Time) {
	for at, d := range r.d.Details {
		t := time.Unix(at, 0)
		switch hour := t.Truncate(time.Hour).Unix(); {
		case now.Sub(t) > keep:
			delete(r.d.Details, at)
		case now.Sub(t) > fine && hour != at:
			sum := r.d.Details[hour]
			sum.add(d)
			r.d.Details[hour] = sum
			delete(r.d.Details, at)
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
	var series [5][]float64
	for i, b := range bars {
		series[i] = make([]float64, b.n)
	}
	for at, routes := range r.d.Buckets {
		age := now.Sub(time.Unix(at, 0))
		for _, n := range routes {
			for i := range bars {
				if back := int(max(age, 0) / bars[i].each); back < bars[i].n {
					series[i][bars[i].n-1-back] += n
				}
			}
		}
	}
	out := View{Since: r.d.Since, Routes: totals(r.d.Buckets, now), Failed: totals(r.d.Failed, now)}
	var details [5]detail
	for at, d := range r.d.Details {
		age := now.Sub(time.Unix(at, 0))
		for i, p := range Periods {
			if age < p {
				details[i].add(d)
			}
		}
	}
	for i, d := range details {
		out.Millis[i] = -1
		if d.Requests > 0 {
			out.Errors[i] = d.Errors / d.Requests
		}
		if d.Timed > 0 {
			out.Millis[i] = int(math.Round(1000 * d.Seconds / d.Timed))
		}
		out.Series[i] = make([]int, bars[i].n)
		for j, v := range series[i] {
			out.Series[i][j] = int(v)
			if time.Duration(bars[i].n-1-j)*bars[i].each > now.Sub(r.d.Since) {
				out.Series[i][j] = -1
			}
		}
	}
	return out
}
