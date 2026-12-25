package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/store"
)

// GET /api/events fills the page once and then sends only what changed, as
// server-sent events. Traefik can't push, so the manager looks at it and the
// files for each open page.
const (
	eventEvery = 2 * time.Second
	maxStreams = 100
)

type stream struct {
	person string
	sync   chan int // a page asking to be brought up to date now
}

// patch is what changed since the last message.
type patch struct {
	Sync  int                               `json:"sync,omitempty"`
	Set   map[string]json.RawMessage        `json:"set,omitempty"`
	Items map[string]map[string]*itemChange `json:"items,omitempty"` // by part, then kind
}

type itemChange struct {
	Set    []json.RawMessage `json:"set,omitempty"`
	Remove []string          `json:"remove,omitempty"`
	All    []json.RawMessage `json:"all,omitempty"` // the whole list, when names repeat
}

type entry struct {
	name string
	json json.RawMessage
}

// sent is what one page already has.
type sent struct {
	top   map[string]json.RawMessage
	lists map[[2]string][]entry
}

func held(state map[string]any) (sent, error) {
	out := sent{top: map[string]json.RawMessage{}, lists: map[[2]string][]entry{}}
	for key, v := range state {
		if byKind, ok := v.(map[string][]item); ok {
			for kind, list := range byKind {
				l := make([]entry, len(list))
				for i, it := range list {
					b, err := json.Marshal(it)
					if err != nil {
						return out, err
					}
					l[i] = entry{it.Name, b}
				}
				out.lists[[2]string{key, kind}] = l
			}
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			return out, err
		}
		out.top[key] = b
	}
	return out, nil
}

func names(l []entry) (map[string]json.RawMessage, bool) {
	m := map[string]json.RawMessage{}
	for _, e := range l {
		m[e.name] = e.json
	}
	return m, len(m) == len(l)
}

// diff lists what turns old into next. The second result is false when
// nothing did.
func diff(old, next sent) (patch, bool) {
	p := patch{Set: map[string]json.RawMessage{}, Items: map[string]map[string]*itemChange{}}
	for k, v := range next.top {
		if !bytes.Equal(v, old.top[k]) {
			p.Set[k] = v
		}
	}
	for key, list := range next.lists {
		was, unique := names(old.lists[key])
		now, stillUnique := names(list)
		c := &itemChange{}
		changed := false
		for _, e := range list {
			if !bytes.Equal(e.json, was[e.name]) {
				c.Set, changed = append(c.Set, e.json), true
			}
		}
		for _, e := range old.lists[key] {
			if _, ok := now[e.name]; !ok {
				c.Remove, changed = append(c.Remove, e.name), true
			}
		}
		if !changed && len(list) == len(old.lists[key]) {
			continue
		}
		if !unique || !stillUnique {
			c = &itemChange{All: []json.RawMessage{}}
			for _, e := range list {
				c.All = append(c.All, e.json)
			}
		}
		if p.Items[key[0]] == nil {
			p.Items[key[0]] = map[string]*itemChange{}
		}
		p.Items[key[0]][key[1]] = c
	}
	return p, len(p.Set) > 0 || len(p.Items) > 0
}

// Stop ends every stream, so that the server can shut down.
func (s *Server) Stop() {
	s.stopping.Do(func() { close(s.done) })
}

func (s *Server) events(w http.ResponseWriter, r *http.Request, p store.Person) {
	id, me := auth.Token(), &stream{person: p.ID, sync: make(chan int, 8)}
	s.mu.Lock()
	full := len(s.streams) >= maxStreams
	if !full {
		s.streams[id] = me
	}
	s.mu.Unlock()
	if full {
		problem(w, http.StatusTooManyRequests, "Too many pages are open. Close some and try again.")
		return
	}
	defer func() {
		s.mu.Lock()
		delete(s.streams, id)
		s.mu.Unlock()
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	out := http.NewResponseController(w)
	write := func(format string, a ...any) bool {
		_ = out.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, err := fmt.Fprintf(w, format, a...)
		return err == nil && out.Flush() == nil
	}
	send := func(v any) bool {
		b, err := json.Marshal(v)
		return err == nil && write("data: %s\n\n", b)
	}

	var has *sent
	look := func(sync int) bool {
		// Looking again each time ends the stream with the session, and
		// follows a change of role. It doesn't count as activity.
		p, ok := s.person(r)
		if !ok {
			send(map[string]bool{"gone": true})
			return false
		}
		state, err := s.snapshot(r, p)
		var next sent
		if err == nil {
			next, err = held(state)
		}
		if err != nil {
			slog.Error("can't send the page its data", "error", err)
			send(map[string]string{"error": "Something went wrong. The manager's log has the details."})
			return false
		}
		if has == nil {
			has = &next
			return send(map[string]any{"id": id, "state": state})
		}
		change, changed := diff(*has, next)
		has = &next
		change.Sync = sync
		if changed || sync > 0 {
			return send(change)
		}
		return write(": still here\n\n")
	}

	t := time.NewTicker(eventEvery)
	defer t.Stop()
	for ok := look(0); ok; {
		select {
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		case n := <-me.sync:
			ok = look(n)
		case <-t.C:
			ok = look(0)
		}
	}
}

// syncEvents brings one stream up to date at once, after its page changed
// something.
func (s *Server) syncEvents(w http.ResponseWriter, r *http.Request, p store.Person) {
	var in struct{ N int }
	if !read(w, r, &in) {
		return
	}
	s.mu.Lock()
	me := s.streams[r.PathValue("id")]
	s.mu.Unlock()
	if me == nil || me.person != p.ID {
		problem(w, http.StatusNotFound, "That page is no longer connected.")
		return
	}
	select {
	case me.sync <- in.N:
	default: // one is already waiting, and the page asks again if it has to
		problem(w, http.StatusTooManyRequests, "Too many requests at once.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
