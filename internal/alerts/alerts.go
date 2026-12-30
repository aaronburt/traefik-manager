package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
)

const (
	Warning  = 1
	Critical = 2

	Hold     = 50 * time.Second
	attempts = 10
	queued   = 100
)

type Problem struct {
	Key   string `json:"key"`
	Level int    `json:"level"`
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	Fixed string `json:"fixed"`
	Gone  string `json:"gone,omitempty"`
}

type Look struct {
	Problems []Problem
	Known    map[string]bool
	Partial  bool
}

type Status struct {
	At    time.Time
	Error string
}

type delivery struct {
	msg   Message
	tries int
}

type Monitor struct {
	Now func() time.Time

	path  string
	panel string
	hooks func() []store.Webhook

	mu     sync.Mutex
	told   map[string]Problem
	since  map[string]time.Time
	levels map[string]int
	queue  map[string][]delivery
	status map[string]Status
}

func Open(path, panel string, hooks func() []store.Webhook) (*Monitor, error) {
	m := &Monitor{
		Now: time.Now, path: path, panel: panel, hooks: hooks,
		told: map[string]Problem{}, since: map[string]time.Time{}, levels: map[string]int{},
		queue: map[string][]delivery{}, status: map[string]Status{},
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &m.told); err != nil {
		slog.Warn("the record of sent alerts is damaged, so it starts again", "error", err)
		m.told = map[string]Problem{}
	}
	return m, nil
}

func (m *Monitor) Watching() bool { return len(m.hooks()) > 0 }

func (m *Monitor) Pause() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.since)
}

func (m *Monitor) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.since)
	clear(m.queue)
	if len(m.told) > 0 {
		clear(m.told)
		m.save()
	}
}

func (m *Monitor) Observe(l Look) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now, changed := m.Now(), false
	found := map[string]bool{}
	held := func(key string, level int) bool {
		t, ok := m.since[key]
		if !ok || m.levels[key] != level {
			m.since[key], m.levels[key] = now, level
			return false
		}
		return now.Sub(t) >= Hold
	}
	var send []Message
	for _, p := range l.Problems {
		found[p.Key] = true
		old, ok := m.told[p.Key]
		switch {
		case ok && p.Level <= old.Level:
			delete(m.since, p.Key)
			if p.Level < old.Level {
				m.told[p.Key], changed = p, true
			}
		case held(p.Key, p.Level):
			delete(m.since, p.Key)
			m.told[p.Key], changed = p, true
			send = append(send, Message{Status: "problem", Key: p.Key, Level: p.Level, Title: p.Title, Text: p.Text})
		}
	}
	for key := range m.since {
		if _, told := m.told[key]; !told && !found[key] {
			delete(m.since, key)
		}
	}
	for key, p := range m.told {
		if found[key] {
			continue
		}
		if l.Partial && !l.Known[key] {
			delete(m.since, key)
			continue
		}
		if !held(key, 0) {
			continue
		}
		delete(m.since, key)
		delete(m.told, key)
		changed = true
		title := p.Fixed
		if p.Gone != "" && !l.Known[key] {
			title = p.Gone
		}
		send = append(send, Message{Status: "resolved", Key: key, Title: title})
	}
	if changed {
		m.save()
	}
	slices.SortFunc(send, func(a, b Message) int { return strings.Compare(a.Title, b.Title) })
	for _, h := range m.hooks() {
		for _, msg := range send {
			msg.Time, msg.Panel = now.UTC(), m.panel
			if len(m.queue[h.ID]) < queued {
				m.queue[h.ID] = append(m.queue[h.ID], delivery{msg: msg})
			}
		}
	}
}

func (m *Monitor) save() {
	b, err := json.Marshal(m.told)
	if err == nil {
		err = store.WriteFile(m.path, b, 0o600)
	}
	if err != nil {
		slog.Warn("could not save which alerts were sent", "error", err)
	}
}

func (m *Monitor) Deliver(ctx context.Context) {
	var wg sync.WaitGroup
	hooks := m.hooks()
	m.mu.Lock()
	for id := range m.queue {
		if !slices.ContainsFunc(hooks, func(h store.Webhook) bool { return h.ID == id }) {
			delete(m.queue, id)
		}
	}
	m.mu.Unlock()
	for _, h := range hooks {
		wg.Go(func() {
			for ctx.Err() == nil {
				m.mu.Lock()
				q := m.queue[h.ID]
				m.mu.Unlock()
				if len(q) == 0 {
					return
				}
				err := Send(ctx, h, q[0].msg)
				m.Record(h.ID, err)
				m.mu.Lock()
				q = m.queue[h.ID]
				if len(q) > 0 {
					if err != nil {
						q[0].tries++
					}
					if err == nil || q[0].tries >= attempts {
						m.queue[h.ID] = q[1:]
					}
				}
				m.mu.Unlock()
				if err != nil {
					slog.Warn("could not send an alert", "webhook", h.Name, "error", err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func (m *Monitor) Record(id string, err error) {
	s := Status{At: m.Now().UTC()}
	if err != nil {
		s.Error = fmt.Sprint(err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status[id] = s
}

func (m *Monitor) Status(id string) Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status[id]
}
