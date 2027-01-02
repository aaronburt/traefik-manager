package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/restart"
	"github.com/aaronburt/traefik-manager/internal/store"
)

func (s *Server) canUpdate(ctx context.Context) bool {
	if s.RestartSocket == "" {
		return false
	}
	s.mu.Lock()
	on, fresh := s.updates, s.Now().Sub(s.updatesAsked) < 10*time.Second
	s.mu.Unlock()
	if fresh {
		return on
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if r, err := restart.Updates(ctx, s.RestartSocket); err == nil {
		on = r.Enabled
	}
	s.mu.Lock()
	s.updates, s.updatesAsked = on, s.Now()
	s.mu.Unlock()
	return on
}

func (s *Server) relay(w http.ResponseWriter, code int, r *restart.Report, err error) {
	if err != nil {
		problem(w, http.StatusConflict, "%s", sentence(err))
		return
	}
	reply(w, code, r)
}

func (s *Server) updatable(w http.ResponseWriter, r *http.Request) bool {
	if !s.canUpdate(r.Context()) {
		problem(w, http.StatusNotImplemented, "Updates are not turned on. The README explains how.")
		return false
	}
	return true
}

func (s *Server) listUpdates(w http.ResponseWriter, r *http.Request, _ store.Person) {
	if s.updatable(w, r) {
		out, err := restart.Updates(r.Context(), s.RestartSocket)
		if err == nil && s.History != nil {
			for i, it := range out.Items {
				if it.ID == "prometheus" && it.Version == "" {
					out.Items[i].Version = s.History.Version()
				}
			}
		}
		s.relay(w, 200, out, err)
	}
}

func (s *Server) checkUpdates(w http.ResponseWriter, r *http.Request, _ store.Person) {
	if s.updatable(w, r) {
		out, err := restart.Check(r.Context(), s.RestartSocket)
		s.relay(w, http.StatusAccepted, out, err)
	}
}

func (s *Server) startUpdate(w http.ResponseWriter, r *http.Request, p store.Person) {
	if !s.updatable(w, r) {
		return
	}
	id := r.PathValue("id")
	if a := s.Store.Get().Applied; a != nil && !a.Deadline.IsZero() {
		problem(w, http.StatusConflict, "Keep or undo the last change first.")
		return
	}
	if id == "traefik" {
		ps, err := s.Config.ReadyToRestart(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		if len(ps) > 0 {
			reply(w, http.StatusConflict, &config.Error{Message: "Traefik was not updated, because it would lose its routes. Fix these files first.", Problems: ps})
			return
		}
	}
	slog.Info("updating", "which", id, "by", p.Name)
	out, err := restart.Update(r.Context(), s.RestartSocket, id)
	s.relay(w, http.StatusAccepted, out, err)
}
