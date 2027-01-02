package server

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/aaronburt/traefik-manager/internal/counts"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
	"github.com/aaronburt/traefik-manager/internal/visits"
)

const logRows = 300

type logState struct {
	State    string           `json:"state"`
	Error    string           `json:"error,omitempty"`
	Quiet    bool             `json:"quiet,omitempty"`
	More     bool             `json:"more"`
	Counts   map[string]int   `json:"counts,omitempty"`
	Assist   string           `json:"assist,omitempty"`
	Lines    []logLine        `json:"lines,omitempty"`
	Requests []visits.Request `json:"requests,omitempty"`
}

func (s *Server) ownPolling(q visits.Request) bool {
	if api, err := url.Parse(s.Config.Traefik.Base); err == nil && q.Route == "" && q.Path == "/metrics" && q.Domain == strings.ToLower(api.Hostname()) {
		return true
	}
	if q.Status >= 400 || q.Domain != strings.ToLower(s.PublicURL.Hostname()) {
		return false
	}
	switch q.Path {
	case "/api/events", "/api/visits", "/api/me", "/api/restart":
		return true
	}
	return strings.HasPrefix(q.Path, "/api/events/") || strings.HasPrefix(q.Path, "/api/logs/")
}

func (s *Server) onlyErrors() bool {
	if s.StaticFile == "" {
		return false
	}
	b, err := os.ReadFile(s.StaticFile)
	if err != nil {
		return false
	}
	l := counts.AccessLog(b)
	return l.Dir != "" && (l.Level == "" || strings.EqualFold(l.Level, "error"))
}

func (s *Server) traefikLog(w http.ResponseWriter, r *http.Request, _ store.Person) {
	if s.LogFile == "" {
		reply(w, http.StatusOK, logState{State: "off", Error: "The manager hasn't been given Traefik's log. The README explains how."})
		return
	}
	q := r.URL.Query()
	var l []traefik.Line
	var counted map[string]int
	var more bool
	var err error
	if q.Has("only") {
		l, counted, more, err = traefik.Summary(s.LogFile, q.Get("only"), q.Get("q"), logRows)
	} else {
		l, more, err = traefik.Tail(s.LogFile, traefik.LogLevels[q.Get("level")], q.Get("q"), logRows)
	}
	if err != nil {
		slog.Debug("could not read Traefik's log", "error", err)
		why := "The manager can't read Traefik's log file, " + s.LogFile + "."
		if errors.Is(err, os.ErrNotExist) {
			why = "There is no file at " + s.LogFile + ". Check that Traefik writes its log to a file, and that the manager can see the same folder."
		}
		reply(w, http.StatusOK, logState{State: "broken", Error: why})
		return
	}
	lines, who := s.askable(l)
	reply(w, http.StatusOK, logState{State: "on", Quiet: s.onlyErrors(), More: more, Counts: counted, Assist: who, Lines: lines})
}

func (s *Server) requestLog(w http.ResponseWriter, r *http.Request, _ store.Person) {
	file, _, why := s.accessLog()
	switch {
	case s.Visits == nil || file == "" && why == "":
		reply(w, http.StatusOK, logState{State: "off"})
		return
	case why != "":
		reply(w, http.StatusOK, logState{State: "broken", Error: why})
		return
	}
	q := r.URL.Query()
	var l []visits.Request
	var counted map[string]int
	var more bool
	var broken string
	if q.Has("only") {
		l, counted, more, broken = s.Visits.Summary(q.Get("only"), q.Get("q"), logRows)
	} else {
		l, more, broken = s.Visits.Recent(map[string]int{"error": 400, "server": 500}[q.Get("level")], q.Get("q"), logRows)
	}
	if broken != "" {
		reply(w, http.StatusOK, logState{State: "broken", Error: sentence(errorText(broken))})
		return
	}
	reply(w, http.StatusOK, logState{State: "on", More: more, Counts: counted, Requests: l})
}
