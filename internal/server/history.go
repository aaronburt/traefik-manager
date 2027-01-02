package server

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/aaronburt/traefik-manager/internal/history"
	"github.com/aaronburt/traefik-manager/internal/store"
)

const (
	historyEvery = 30 * time.Second
	farthest     = 731 * 24 * time.Hour
	narrowest    = 15 * time.Minute
)

var (
	historyDays  = []int{30, 90, 365, 730}
	historySizes = []int{5, 10, 20}
)

func (s *Server) KeepHistory(ctx context.Context) {
	if s.History == nil {
		return
	}
	if err := s.History.Save(ctx, s.Store.Get().KeepHistory()); err != nil {
		slog.Warn("could not write Prometheus's config", "error", err)
	}
	t := time.NewTicker(historyEvery)
	defer t.Stop()
	for {
		s.checkHistory(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) checkHistory(ctx context.Context) history.Status {
	keep := s.Store.Get().KeepHistory()
	out := s.History.Check(ctx, keep.Seen)
	if out.State == history.On && !keep.Seen {
		err := s.Store.Update(func(d *store.Data) error {
			h := d.KeepHistory()
			h.Seen = true
			d.History = &h
			return nil
		})
		if err != nil {
			slog.Warn("could not save that Prometheus is recording", "error", err)
		}
	}
	return out
}

func (s *Server) historyState() history.Status {
	if s.History == nil {
		return history.Status{State: history.Off}
	}
	return s.History.Status()
}

func (s *Server) recording(w http.ResponseWriter) bool {
	if s.historyState().State != history.On {
		problem(w, http.StatusServiceUnavailable, "Prometheus is not recording.")
		return false
	}
	return true
}

func (s *Server) graph(w http.ResponseWriter, r *http.Request, _ store.Person) {
	if !s.recording(w) {
		return
	}
	q := r.URL.Query()
	ago := func(key string) (time.Duration, bool) {
		n, err := strconv.ParseInt(q.Get(key), 10, 64)
		return time.Duration(n) * time.Second, err == nil && n >= 0 && n <= int64(farthest/time.Second)
	}
	from, ok := ago("from")
	to, fine := ago("to")
	if !ok || !fine || from-to < narrowest {
		problem(w, http.StatusBadRequest, "Ask for at least 15 minutes, and at most 2 years.")
		return
	}
	now := s.Now()
	out, err := s.History.Graph(r.Context(), q.Get("route"), q.Get("service"), now.Add(-from), now.Add(-to))
	s.relayHistory(w, r, out, err)
}

func (s *Server) relayHistory(w http.ResponseWriter, r *http.Request, out any, err error) {
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		slog.Warn("could not read the history", "error", err)
		problem(w, http.StatusBadGateway, "%s", sentence(err))
		return
	}
	reply(w, 200, out)
}

func zone(r *http.Request) *time.Location {
	if l, err := time.LoadLocation(r.URL.Query().Get("zone")); err == nil {
		return l
	}
	return time.UTC
}

func (s *Server) uptimes(w http.ResponseWriter, r *http.Request, _ store.Person) {
	if s.recording(w) {
		out, err := s.History.Uptimes(r.Context(), zone(r))
		s.relayHistory(w, r, out, err)
	}
}

func (s *Server) outages(w http.ResponseWriter, r *http.Request, p store.Person) {
	if !s.recording(w) {
		return
	}
	out, err := s.History.Outages(r.Context(), r.PathValue("name"))
	if !full(p) {
		for i := range out {
			out[i].Server = place(out[i].Server)
		}
	}
	s.relayHistory(w, r, out, err)
}

type historySettings struct {
	history.Status
	Days int    `json:"days"`
	GB   int    `json:"gb"`
	Used *int64 `json:"used"`
}

func (s *Server) getHistory(w http.ResponseWriter, r *http.Request, _ store.Person) {
	if s.History == nil {
		reply(w, 200, historySettings{Status: s.historyState()})
		return
	}
	out := historySettings{Status: s.checkHistory(r.Context())}
	keep := s.Store.Get().KeepHistory()
	out.Days, out.GB = keep.Days, keep.GB
	if out.State == history.On || out.State == history.Starting {
		if n, err := s.History.Used(r.Context()); err == nil {
			out.Used = &n
		}
	}
	reply(w, 200, out)
}

func (s *Server) setHistory(w http.ResponseWriter, r *http.Request, p store.Person) {
	var in struct{ Days, GB int }
	if !read(w, r, &in) {
		return
	}
	if s.History == nil {
		problem(w, http.StatusConflict, "Prometheus is not set up.")
		return
	}
	if !slices.Contains(historyDays, in.Days) || !slices.Contains(historySizes, in.GB) {
		problem(w, http.StatusUnprocessableEntity, "Choose one of the listed times and sizes.")
		return
	}
	s.keeping.Lock()
	defer s.keeping.Unlock()
	was := s.Store.Get().KeepHistory()
	next := was
	next.Days, next.GB = in.Days, in.GB
	if err := s.History.Save(r.Context(), next); err != nil {
		slog.Warn("could not change how long history is kept", "error", err)
		_ = s.History.Save(r.Context(), was)
		problem(w, http.StatusBadGateway, "%s", sentence(err))
		return
	}
	if err := s.Store.Update(func(d *store.Data) error {
		h := d.KeepHistory()
		h.Days, h.GB = in.Days, in.GB
		d.History = &h
		return nil
	}); err != nil {
		fail(w, err)
		return
	}
	slog.Info("history settings changed", "days", in.Days, "gb", in.GB, "by", p.Name)
	s.getHistory(w, r, p)
}
