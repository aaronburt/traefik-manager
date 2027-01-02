package visits

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	remembered = 2000
	seedSize   = 1 << 20
)

type Request struct {
	Time    time.Time `json:"time"`
	Status  int       `json:"status"`
	Method  string    `json:"method"`
	Domain  string    `json:"domain"`
	Path    string    `json:"path"`
	Route   string    `json:"route"`
	Address string    `json:"address"`
	Agent   string    `json:"agent"`
	MS      float64   `json:"ms"`
}

func (r *Recorder) remember(b []byte) {
	var l line
	if json.Unmarshal(b, &l) != nil || strings.HasSuffix(l.RouterName, "@internal") || l.StartUTC.IsZero() {
		return
	}
	path, _, _ := strings.Cut(l.RequestPath, "?")
	q := Request{
		Time: l.StartUTC, Status: l.DownstreamStatus, Method: cut(l.RequestMethod, 20),
		Domain: cut(strings.ToLower(l.RequestHost), 253), Path: cut(path, 500), Route: cut(strings.TrimSuffix(l.RouterName, "@file"), 200),
		Address: client(l.ClientHost), Agent: cut(l.Agent, 300), MS: float64(l.Duration) / 1e6,
	}
	if q.Agent == "-" {
		q.Agent = ""
	}
	if r.Skip != nil && r.Skip(q) {
		return
	}
	if len(r.recent) >= 2*remembered {
		r.recent = slices.Clone(r.recent[len(r.recent)-remembered:])
	}
	r.recent = append(r.recent, q)
}

func (r *Recorder) seed(f *os.File) error {
	if r.seeded {
		return nil
	}
	r.seeded = true
	from := max(0, r.d.Offset-seedSize)
	skip := from > 0
	return scan(f, from, r.d.Offset, func(b []byte) {
		if !skip {
			r.remember(b)
		}
		skip = false
	})
}

func (q Request) matches(query string) bool {
	return strings.Contains(strings.ToLower(fmt.Sprint(q.Status, " ", q.Method, " ", q.Domain, q.Path, " ", q.Route, " ", q.Address, " ", q.Agent)), query)
}

func (q Request) outcome() string {
	switch {
	case q.Status >= 500:
		return "failed"
	case q.Status >= 400:
		return "refused"
	}
	return "ok"
}

func (r *Recorder) Summary(only, query string, limit int) ([]Request, map[string]int, bool, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	query = strings.ToLower(query)
	out, counts, more := []Request{}, map[string]int{}, false
	for _, q := range slices.Backward(r.recent[max(0, len(r.recent)-remembered):]) {
		if !q.matches(query) {
			continue
		}
		o := q.outcome()
		counts[o]++
		switch {
		case only != "" && o != only:
		case len(out) == limit:
			more = true
		default:
			out = append(out, q)
		}
	}
	return out, counts, more, r.broken
}

func (r *Recorder) Recent(least int, query string, limit int) ([]Request, bool, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	broken := r.broken
	query = strings.ToLower(query)
	out := []Request{}
	for _, q := range slices.Backward(r.recent[max(0, len(r.recent)-remembered):]) {
		if q.Status < least || !q.matches(query) {
			continue
		}
		if len(out) == limit {
			return out, true, broken
		}
		out = append(out, q)
	}
	return out, false, broken
}
