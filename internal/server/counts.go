package server

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/counts"
	"github.com/aaronburt/traefik-manager/internal/restart"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/versions"
)

const countEvery = 10 * time.Second

var startWait, undoWait = 45 * time.Second, 90 * time.Second

type countState struct {
	State string `json:"state"`
	Error string `json:"error,omitempty"`
	counts.View
}

func (s *Server) countsEnabled() bool {
	if s.StaticFile == "" {
		return false
	}
	b, err := os.ReadFile(s.StaticFile)
	return err == nil && counts.Enabled(b)
}

func (s *Server) Count(ctx context.Context) {
	if s.Visits != nil {
		s.Visits.Skip = s.ownPolling
	}
	t := time.NewTicker(countEvery)
	defer t.Stop()
	for {
		if s.Counts != nil {
			s.Counts.Collect(ctx, s.countsEnabled())
		}
		s.collectVisits(ctx)
		select {
		case <-ctx.Done():
			if s.Counts != nil {
				s.Counts.Flush()
			}
			if s.Visits != nil {
				s.Visits.Flush()
			}
			return
		case <-t.C:
		}
	}
}

func (s *Server) countState() countState {
	out := countState{State: "off", View: counts.View{Routes: map[string][5]int{}, Failed: map[string][5]int{}}}
	if s.Counts == nil {
		return out
	}
	seen, broken := s.Counts.Status()
	switch {
	case broken != "":
		out.State, out.Error = "broken", sentence(errorText(broken))
	case seen || s.countsEnabled():
		out.State, out.View = "on", s.Counts.View()
	}
	return out
}

type errorText string

func (e errorText) Error() string { return string(e) }

type countSetup struct {
	Before string `json:"before"`
	After  string `json:"after"`
	Sum    string `json:"sum"`
}

func (s *Server) staticFile() ([]byte, string) {
	switch {
	case s.StaticFile == "":
		return nil, "The manager hasn't been given Traefik's main config file. The README explains how."
	case s.RestartSocket == "":
		return nil, "Restarting Traefik is not set up. The README explains how."
	case strings.HasSuffix(strings.ToLower(s.StaticFile), ".toml"):
		return nil, "Traefik's main config file is TOML, so the manager can't change it."
	}
	before, err := os.ReadFile(s.StaticFile)
	if err != nil {
		slog.Warn("could not read Traefik's main config file", "error", err)
		return nil, "The manager can't read Traefik's main config file."
	}
	f, err := os.OpenFile(s.StaticFile, os.O_WRONLY, 0)
	if err != nil {
		slog.Warn("could not write Traefik's main config file", "error", err)
		return nil, "The manager can't write Traefik's main config file. Mount it without :ro and check who owns it."
	}
	f.Close()
	return before, ""
}

func (s *Server) planCounts() ([]byte, []byte, string) {
	before, why := s.staticFile()
	if why != "" {
		return nil, nil, why
	}
	after, err := counts.Enable(before)
	if err != nil {
		return nil, nil, sentence(err)
	}
	return before, after, ""
}

func replyPlan(w http.ResponseWriter, before, after []byte, why string) {
	if why != "" {
		problem(w, http.StatusConflict, "%s", why)
		return
	}
	reply(w, 200, countSetup{string(before), string(after), auth.Digest(string(before))})
}

func (s *Server) countsPlan(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	before, after, why := s.planCounts()
	replyPlan(w, before, after, why)
}

func (s *Server) countsOn(w http.ResponseWriter, r *http.Request, p store.Person) {
	s.turnOn(w, r, p, "request counts", s.planCounts)
}

func (s *Server) turnOn(w http.ResponseWriter, r *http.Request, p store.Person, what string, plan func() ([]byte, []byte, string)) {
	var in struct{ Sum string }
	if !read(w, r, &in) {
		return
	}
	ps, err := s.Config.ReadyToRestart(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	if len(ps) > 0 {
		problem(w, http.StatusConflict, "Nothing was changed, because Traefik would lose its routes on restart. Fix the broken config files first.")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.again.State == "restarting" {
		problem(w, http.StatusConflict, "Traefik is already restarting.")
		return
	}
	before, after, why := plan()
	if why == "" && auth.Digest(string(before)) != in.Sum {
		why = "The file has changed since you saw it. Check the changes again."
	}
	if why != "" {
		problem(w, http.StatusConflict, "%s", why)
		return
	}
	if err := store.WriteFile(s.Backup, before, 0o600); err != nil {
		fail(w, err)
		return
	}
	err = s.Config.EditMain(p.Name, versions.Main, func() error {
		err := os.WriteFile(s.StaticFile, after, 0o644)
		if err != nil {
			_ = os.WriteFile(s.StaticFile, before, 0o644)
		}
		return err
	})
	if err != nil {
		fail(w, err)
		return
	}
	slog.Info("turning on "+what, "by", p.Name)
	s.again = restartState{State: "restarting"}
	go s.restartWithUndo(before, p.Name)
	reply(w, http.StatusAccepted, restartState{State: "restarting"})
}

func (s *Server) restartAndWait(limit time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	if err := restart.Traefik(ctx, s.RestartSocket); err != nil {
		return err
	}
	time.Sleep(2 * time.Second)
	for {
		_, err := s.Config.Traefik.State(ctx, 0)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return errorText("Traefik's API has not come back")
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (s *Server) restartWithUndo(before []byte, by string) {
	time.Sleep(500 * time.Millisecond)
	err := s.restartAndWait(startWait)
	if err == nil {
		if s.Counts != nil {
			s.Counts.Collect(context.Background(), true)
		}
		s.setRestart("running", "")
		return
	}
	slog.Error("Traefik did not come back, so its main config file is being put back", "error", err)
	back := func() error { return os.WriteFile(s.StaticFile, before, 0o644) }
	if err := s.Config.EditMain(by, versions.Back, back); err != nil {
		slog.Error("could not put Traefik's main config file back", "error", err, "copy", s.Backup)
		s.setRestart("failed", "Traefik didn't come back, and its config file couldn't be put back. A copy is in the manager's data folder.")
		return
	}
	if err := s.restartAndWait(undoWait); err != nil {
		slog.Error("restart failed", "error", err)
		s.setRestart("failed", "The config file was put back, but Traefik still hasn't come back. Check its log.")
		return
	}
	s.setRestart("failed", "Traefik didn't start with the new lines, so the file was put back. It is running as before.")
}
