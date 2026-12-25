package server

import (
	"context"
	"net/http"
	"os"
	"path"
	"path/filepath"

	"github.com/aaronburt/traefik-manager/internal/counts"
	"github.com/aaronburt/traefik-manager/internal/restart"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/visits"
)

const queryMinor = 6

func (s *Server) accessLog() (file string, ours bool, why string) {
	if s.StaticFile == "" {
		return "", false, ""
	}
	b, err := os.ReadFile(s.StaticFile)
	if err != nil {
		return "", false, ""
	}
	l := counts.AccessLog(b)
	switch {
	case !l.Present:
		return "", false, ""
	case !l.JSON || l.File == "":
		return "", false, "Traefik already has an access log, but not as a JSON file, so the manager can't read it. Set format: json and a filePath next to Traefik's log."
	case s.LogFile == "" || l.Dir == "" || path.Dir(l.File) != l.Dir:
		return "", false, "The manager can only read an access log that is in the same folder as Traefik's log."
	}
	return filepath.Join(filepath.Dir(s.LogFile), path.Base(l.File)), path.Base(l.File) == counts.LogName, ""
}

func (s *Server) collectVisits(ctx context.Context) {
	if s.Visits == nil {
		return
	}
	file, ours, _ := s.accessLog()
	var empty func(context.Context) error
	if ours && s.RestartSocket != "" {
		empty = func(ctx context.Context) error { return restart.EmptyLog(ctx, s.RestartSocket) }
	}
	s.Visits.Collect(ctx, file, empty)
}

type visitState struct {
	State string `json:"state"`
	Error string `json:"error,omitempty"`
	visits.View
}

func (s *Server) listVisits(w http.ResponseWriter, r *http.Request, _ store.Person) {
	q := r.URL.Query()
	period, ok := visits.Periods[q.Get("period")]
	if !ok {
		period = visits.Periods["24h"]
	}
	file, _, why := s.accessLog()
	out := visitState{State: "off"}
	switch {
	case s.Visits == nil:
	case why != "":
		out.State, out.Error = "broken", why
	case file != "":
		out.State, out.View = "on", s.Visits.View(period, q.Get("domain"), q.Get("route"))
	}
	reply(w, http.StatusOK, out)
}

func (s *Server) planVisits(ctx context.Context) ([]byte, []byte, string) {
	before, why := s.staticFile()
	if why != "" {
		return nil, nil, why
	}
	if s.LogFile == "" {
		return nil, nil, "The manager hasn't been given Traefik's log. The README explains how."
	}
	if err := restart.CanEmptyLog(ctx, s.RestartSocket); err != nil {
		return nil, nil, "The restart helper needs Traefik's log folder. In compose.yml, add logs:/traefik/logs under the restarter's volumes, then run docker compose pull and docker compose up -d."
	}
	st, err := s.Config.Traefik.State(ctx, 0)
	if err != nil {
		return nil, nil, "Traefik's API can't be reached."
	}
	after, err := counts.EnableAccessLog(before, st.Minor >= queryMinor)
	if err != nil {
		return nil, nil, sentence(err)
	}
	return before, after, ""
}

func (s *Server) visitsPlan(w http.ResponseWriter, r *http.Request, _ store.Person) {
	before, after, why := s.planVisits(r.Context())
	replyPlan(w, before, after, why)
}

func (s *Server) visitsOn(w http.ResponseWriter, r *http.Request, p store.Person) {
	s.turnOn(w, r, p, "visitor details", func() ([]byte, []byte, string) { return s.planVisits(r.Context()) })
}
