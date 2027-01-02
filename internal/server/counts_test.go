//go:build !windows

package server

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronburt/traefik-manager/internal/counts"
)

func TestCountsSetupIsUndoneWhenTraefikStaysDown(t *testing.T) {
	s, _, _ := setup(t)
	dir := t.TempDir()
	s.StaticFile, s.Backup, s.RestartSocket = filepath.Join(dir, "traefik.yml"), filepath.Join(dir, "before"), filepath.Join(dir, "r.sock")
	const before = "entryPoints: {}\n"
	if err := os.WriteFile(s.StaticFile, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", s.RestartSocket)
	if err != nil {
		t.Fatal(err)
	}
	restarter := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })}
	go restarter.Serve(l)
	defer restarter.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := os.ReadFile(s.StaticFile)
		switch {
		case counts.Enabled(b):
			w.WriteHeader(http.StatusBadGateway)
		case strings.HasSuffix(r.URL.Path, "/version"):
			fmt.Fprint(w, `{"Version":"3.8.0"}`)
		case strings.HasSuffix(r.URL.Path, "/overview"):
			fmt.Fprint(w, `{}`)
		default:
			fmt.Fprint(w, `[]`)
		}
	}))
	defer api.Close()
	s.Config.Traefik.Base = api.URL
	wait, undo := startWait, undoWait
	startWait, undoWait = 3*time.Second, 10*time.Second
	defer func() { startWait, undoWait = wait, undo }()

	_, after, why := s.planCounts()
	if why != "" {
		t.Fatal(why)
	}
	if err := os.WriteFile(s.StaticFile, after, 0o644); err != nil {
		t.Fatal(err)
	}
	s.restartWithUndo([]byte(before), "Sam")
	if b, _ := os.ReadFile(s.StaticFile); string(b) != before {
		t.Fatalf("left as %q", b)
	}
	if s.again.State != "failed" || !strings.Contains(s.again.Error, "put back") {
		t.Fatal(s.again)
	}
}

func TestOnlyAdminsSeeTheConfigFile(t *testing.T) {
	_, h, c := setup(t)
	res, err := c.Get(h.URL + "/api/counts/setup")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatal(res.Status)
	}
}
