package signins

import (
	"cmp"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
)

const (
	Window = 15 * time.Minute

	together = time.Hour
	most     = 500
	counted  = 5000
)

type Attempt struct {
	First   time.Time `json:"first"`
	Last    time.Time `json:"last"`
	Address string    `json:"address"`
	Name    string    `json:"name,omitempty"`
	Known   bool      `json:"known,omitempty"`
	Several bool      `json:"several,omitempty"`
	Why     string    `json:"why"`
	N       int       `json:"n"`
}

type hit struct {
	at      time.Time
	address string
}

type Recorder struct {
	path string

	mu    sync.Mutex
	list  []Attempt
	hits  []hit
	dirty bool
}

func Open(path string) (*Recorder, error) {
	r := &Recorder{path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &r.list); err != nil {
		slog.Warn("the record of failed sign-ins is damaged, so it starts again", "error", err)
		r.list = nil
	}
	return r, nil
}

func (r *Recorder) Add(a Attempt, now time.Time, keep bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now = now.UTC()
	r.trim(now)
	if len(r.hits) < counted {
		r.hits = append(r.hits, hit{now, a.Address})
	}
	if !keep {
		return
	}
	r.dirty = true
	blocked := a.Why == "blocked"
	i := slices.IndexFunc(r.list, func(x Attempt) bool {
		return x.Address == a.Address && x.Why == a.Why && (blocked || x.Name == a.Name) && now.Sub(x.Last) < together
	})
	if i < 0 {
		a.First, a.Last, a.N = now, now, 1
		if r.list = append(r.list, a); len(r.list) > most {
			r.list = slices.Delete(r.list, 0, len(r.list)-most)
		}
		return
	}
	x := r.list[i]
	x.Last = now
	x.N++
	if x.Name != a.Name {
		x.Name, x.Known, x.Several = "", false, true
	}
	r.list = append(slices.Delete(r.list, i, i+1), x)
}

func (r *Recorder) trim(now time.Time) {
	i := 0
	for i < len(r.hits) && now.Sub(r.hits[i].at) > Window {
		i++
	}
	r.hits = slices.Delete(r.hits, 0, i)
}

func (r *Recorder) forget(now time.Time, days int) {
	n := len(r.list)
	r.list = slices.DeleteFunc(r.list, func(x Attempt) bool { return now.Sub(x.Last) > time.Duration(days)*24*time.Hour })
	r.dirty = r.dirty || len(r.list) != n
}

func (r *Recorder) List(now time.Time, days int) []Attempt {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.forget(now, days)
	out := append([]Attempt{}, r.list...)
	slices.Reverse(out)
	return out
}

func (r *Recorder) Recent(now time.Time) (n, addresses int, busiest string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.trim(now)
	from := map[string]int{}
	for _, h := range r.hits {
		from[h.address]++
	}
	for a, c := range from {
		if d := cmp.Compare(c, from[busiest]); d > 0 || d == 0 && a < busiest {
			busiest = a
		}
	}
	return len(r.hits), len(from), busiest
}

func (r *Recorder) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list, r.dirty = nil, true
	r.write()
}

func (r *Recorder) Save(now time.Time, days int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.forget(now, days)
	r.write()
}

func (r *Recorder) write() {
	if !r.dirty || r.path == "" {
		return
	}
	b, err := json.Marshal(r.list)
	if err == nil {
		err = store.WriteFile(r.path, b, 0o600)
	}
	if err != nil {
		slog.Warn("could not save the failed sign-ins", "error", err)
		return
	}
	r.dirty = false
}
