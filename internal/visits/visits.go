package visits

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
)

const (
	step  = 5 * time.Minute
	fine  = 2 * time.Hour
	keep  = 7 * 24 * time.Hour
	save  = time.Minute
	daily = 24 * time.Hour

	most      = 64 << 20
	large     = 1 << 20
	clients   = 1000
	paths     = 20
	shownRows = 100
	shownPath = 5
	other     = "other"
)

var Periods = map[string]time.Duration{"1h": time.Hour, "24h": 24 * time.Hour, "7d": keep}

type entry struct {
	Domain   string         `json:"d"`
	Route    string         `json:"r"`
	Address  string         `json:"a"`
	Agent    string         `json:"u,omitempty"`
	Requests int            `json:"n"`
	Errors   int            `json:"e,omitempty"`
	Paths    map[string]int `json:"p,omitempty"`
}

type data struct {
	Since   time.Time                   `json:"since,omitzero"`
	File    string                      `json:"file,omitempty"`
	Offset  int64                       `json:"offset,omitempty"`
	Emptied time.Time                   `json:"emptied,omitzero"`
	Buckets map[int64]map[string]*entry `json:"buckets,omitempty"`
}

type Recorder struct {
	Path string
	Now  func() time.Time
	Skip func(Request) bool

	mu             sync.Mutex
	d              data
	broken, unable string
	saved          time.Time
	recent         []Request
	seeded         bool
}

func Open(path string) (*Recorder, error) {
	r := &Recorder{Path: path, Now: time.Now}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &r.d); err != nil {
		slog.Warn("the saved visitor details are damaged, so they start again", "error", err)
		r.d = data{}
	}
	return r, nil
}

type line struct {
	ClientHost       string
	RequestHost      string
	RequestPath      string
	RequestMethod    string
	Duration         int64
	RouterName       string
	DownstreamStatus int
	StartUTC         time.Time
	Agent            string `json:"request_User-Agent"`
}

func cut(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.ToValidUTF8(s, "")
}

func client(forwarded string) string {
	if i := strings.LastIndexByte(forwarded, ','); i >= 0 {
		forwarded = forwarded[i+1:]
	}
	return cut(strings.TrimSpace(forwarded), 64)
}

func (r *Recorder) add(at int64, e entry) {
	if r.d.Buckets == nil {
		r.d.Buckets = map[int64]map[string]*entry{}
	}
	b := r.d.Buckets[at]
	if b == nil {
		b = map[string]*entry{}
		r.d.Buckets[at] = b
	}
	key := func() string { return e.Domain + "\x00" + e.Route + "\x00" + e.Address + "\x00" + e.Agent }
	got := b[key()]
	if got == nil && len(b) >= clients {
		e.Address, e.Agent, e.Paths = other, "", nil
		if got = b[key()]; got == nil && len(b) >= clients+100 {
			e.Domain, e.Route = other, other
			got = b[key()]
		}
	}
	if got == nil {
		got = &entry{Domain: e.Domain, Route: e.Route, Address: e.Address, Agent: e.Agent}
		b[key()] = got
	}
	got.Requests += e.Requests
	got.Errors += e.Errors
	for p, n := range e.Paths {
		if _, ok := got.Paths[p]; !ok && len(got.Paths) >= paths {
			continue
		}
		if got.Paths == nil {
			got.Paths = map[string]int{}
		}
		got.Paths[p] += n
	}
}

func (r *Recorder) take(b []byte, now time.Time) {
	var l line
	if json.Unmarshal(b, &l) != nil || l.RouterName == "" || strings.HasSuffix(l.RouterName, "@internal") || l.StartUTC.IsZero() {
		return
	}
	if now.Sub(l.StartUTC) >= keep {
		return
	}
	if r.d.Since.IsZero() || l.StartUTC.Before(r.d.Since) {
		r.d.Since = l.StartUTC
	}
	path, _, _ := strings.Cut(l.RequestPath, "?")
	e := entry{
		Domain: cut(strings.ToLower(l.RequestHost), 253), Route: cut(strings.TrimSuffix(l.RouterName, "@file"), 200),
		Address: client(l.ClientHost), Agent: cut(l.Agent, 300), Requests: 1,
		Paths: map[string]int{strconv.Itoa(l.DownstreamStatus) + " " + cut(path, 200): 1},
	}
	if e.Agent == "-" {
		e.Agent = ""
	}
	if l.DownstreamStatus >= 400 {
		e.Errors = 1
	}
	r.add(l.StartUTC.Truncate(step).Unix(), e)
}

func (r *Recorder) read(file string, now time.Time) (int64, error) {
	f, err := os.Open(file)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	size := st.Size()
	if r.d.File != file || size < r.d.Offset {
		r.d.File, r.d.Offset = file, 0
	}
	skip := false
	if size-r.d.Offset > most {
		r.d.Offset, skip = size-most, true
	}
	if err := r.seed(f); err != nil {
		return size, err
	}
	return size, scan(f, r.d.Offset, size, func(b []byte) {
		r.d.Offset += int64(len(b))
		if !skip {
			r.take(b, now)
			r.remember(b)
		}
		skip = false
	})
}

func scan(f *os.File, from, to int64, each func([]byte)) error {
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return err
	}
	in := bufio.NewReader(io.LimitReader(f, to-from))
	for {
		b, err := in.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		each(b)
	}
}

func (r *Recorder) Collect(ctx context.Context, file string, empty func(context.Context) error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.Now().UTC()
	r.compact(now)
	r.broken = ""
	if file == "" {
		r.unable = ""
		if len(r.d.Buckets) > 0 && now.Sub(r.saved) >= save {
			r.write(now)
		}
		return
	}
	size, err := r.read(file, now)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		slog.Debug("could not read the access log", "error", err)
		r.broken = "the manager can't read Traefik's access log"
		return
	}
	if r.d.Emptied.IsZero() {
		r.d.Emptied = now
	}
	if empty == nil {
		r.unable = ""
	} else if size > large || size > 0 && now.Sub(r.d.Emptied) >= daily {
		if err := empty(ctx); err != nil {
			slog.Debug("could not empty the access log", "error", err)
			r.unable = err.Error()
		} else {
			r.unable, r.d.Offset, r.d.Emptied = "", 0, now
			r.write(now)
			return
		}
	}
	if now.Sub(r.saved) >= save {
		r.write(now)
	}
}

func (r *Recorder) compact(now time.Time) {
	for at, b := range r.d.Buckets {
		t := time.Unix(at, 0)
		switch hour := t.Truncate(time.Hour).Unix(); {
		case now.Sub(t) >= keep:
			delete(r.d.Buckets, at)
		case now.Sub(t) > fine && hour != at:
			delete(r.d.Buckets, at)
			for _, e := range b {
				r.add(hour, *e)
			}
		}
	}
}

func (r *Recorder) write(now time.Time) {
	b, err := json.Marshal(r.d)
	if err == nil {
		err = store.WriteFile(r.Path, b, 0o600)
	}
	if err != nil {
		slog.Warn("could not save the visitor details", "error", err)
		return
	}
	r.saved = now
}

func (r *Recorder) Flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.d.File != "" {
		r.write(r.Now().UTC())
	}
}

type Path struct {
	Path     string `json:"path"`
	Status   int    `json:"status"`
	Requests int    `json:"n"`
}

type Row struct {
	Address  string `json:"address"`
	Local    bool   `json:"local"`
	Agent    string `json:"agent"`
	Requests int    `json:"n"`
	Errors   int    `json:"errors"`
	Paths    []Path `json:"paths"`
}

type Domain struct {
	Name  string `json:"name"`
	Route string `json:"route"`
}

type View struct {
	Since    time.Time `json:"since,omitzero"`
	Broken   string    `json:"broken,omitempty"`
	Unable   string    `json:"unable,omitempty"`
	Domains  []Domain  `json:"domains"`
	Domain   string    `json:"domain"`
	Route    string    `json:"route"`
	Requests int       `json:"n"`
	Errors   int       `json:"errors"`
	Rows     []Row     `json:"rows"`
	More     int       `json:"more"`
}

var shared = netip.MustParsePrefix("100.64.0.0/10")

func local(address string) bool {
	a, err := netip.ParseAddr(address)
	if err != nil {
		return false
	}
	a = a.Unmap()
	return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || shared.Contains(a)
}

func busiest(m map[string]int) string {
	best := ""
	for k, n := range m {
		if best == "" || n > m[best] || n == m[best] && k < best {
			best = k
		}
	}
	return best
}

func (r *Recorder) View(period time.Duration, domain, route string) View {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.Now().UTC()
	var found []*entry
	all, ofRoute, routes := map[string]int{}, map[string]int{}, map[string]map[string]int{}
	for at, b := range r.d.Buckets {
		if now.Sub(time.Unix(at, 0)) >= period {
			continue
		}
		for _, e := range b {
			found = append(found, e)
			all[e.Domain] += e.Requests
			if e.Route == route {
				ofRoute[e.Domain] += e.Requests
			}
			if routes[e.Domain] == nil {
				routes[e.Domain] = map[string]int{}
			}
			routes[e.Domain][e.Route] += e.Requests
		}
	}
	out := View{Since: r.d.Since, Broken: r.broken, Unable: r.unable, Domains: []Domain{}, Rows: []Row{}}
	switch {
	case domain != "":
		out.Domain = domain
	case route != "":
		out.Domain = busiest(ofRoute)
	default:
		out.Domain = busiest(all)
	}
	for name := range all {
		out.Domains = append(out.Domains, Domain{name, busiest(routes[name])})
	}
	slices.SortFunc(out.Domains, func(a, b Domain) int { return strings.Compare(a.Name, b.Name) })
	out.Route = busiest(routes[out.Domain])
	type sum struct {
		Row
		paths map[string]int
	}
	rows := map[[2]string]*sum{}
	for _, e := range found {
		if e.Domain != out.Domain {
			continue
		}
		k := [2]string{e.Address, e.Agent}
		s := rows[k]
		if s == nil {
			s = &sum{Row: Row{Address: e.Address, Agent: e.Agent, Local: local(e.Address)}, paths: map[string]int{}}
			rows[k] = s
		}
		s.Requests += e.Requests
		s.Errors += e.Errors
		out.Requests += e.Requests
		out.Errors += e.Errors
		for p, n := range e.Paths {
			s.paths[p] += n
		}
	}
	for _, s := range rows {
		s.Paths = []Path{}
		for k, n := range s.paths {
			status, path, _ := strings.Cut(k, " ")
			code, _ := strconv.Atoi(status)
			s.Paths = append(s.Paths, Path{path, code, n})
		}
		slices.SortFunc(s.Paths, func(a, b Path) int {
			if a.Requests != b.Requests {
				return b.Requests - a.Requests
			}
			return strings.Compare(a.Path, b.Path)
		})
		s.Paths = s.Paths[:min(len(s.Paths), shownPath)]
		out.Rows = append(out.Rows, s.Row)
	}
	slices.SortFunc(out.Rows, func(a, b Row) int {
		if a.Requests != b.Requests {
			return b.Requests - a.Requests
		}
		return strings.Compare(a.Address+a.Agent, b.Address+b.Agent)
	})
	if len(out.Rows) > shownRows {
		out.More, out.Rows = len(out.Rows)-shownRows, out.Rows[:shownRows]
	}
	return out
}
