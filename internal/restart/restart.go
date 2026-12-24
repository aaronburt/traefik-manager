// Package restart restarts Traefik's container without giving the manager
// control of Docker.
//
// Access to the Docker socket is control of the whole host. So a second, tiny
// container holds the socket. It listens on a Unix socket shared with the
// manager, and the only thing it can do is restart one named container.
package restart

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func dial(socket string, timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
}

// Handler serves POST /restart by restarting container through Docker.
func Handler(docker, container string) http.Handler {
	c := dial(docker, time.Minute)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /restart", func(w http.ResponseWriter, r *http.Request) {
		res, err := c.Post("http://docker/containers/"+url.PathEscape(container)+"/restart?t=10", "", nil)
		if err != nil {
			slog.Error("Docker did not answer", "error", err)
			http.Error(w, "Docker did not answer", http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusNoContent {
			b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<10))
			slog.Error("Docker refused the restart", "status", res.Status, "body", string(b))
			http.Error(w, "Docker refused the restart: "+res.Status, http.StatusBadGateway)
			return
		}
		slog.Info("restarted", "container", container)
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

// Serve runs the helper until it fails.
func Serve(listen, docker, container string) error {
	if container == "" {
		return errors.New("set TRAEFIK_CONTAINER to the name of Traefik's container")
	}
	if err := os.Remove(listen); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l, err := net.Listen("unix", listen)
	if err != nil {
		return err
	}
	// The manager runs as another user. Only containers that mount this
	// folder can reach the socket.
	if err := os.Chmod(listen, 0o666); err != nil {
		return err
	}
	slog.Info("ready to restart one container", "container", container)
	return (&http.Server{Handler: Handler(docker, container), ReadHeaderTimeout: 5 * time.Second}).Serve(l)
}

// Traefik asks the helper to restart Traefik.
func Traefik(ctx context.Context, socket string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://restarter/restart", nil)
	if err != nil {
		return err
	}
	res, err := dial(socket, time.Minute).Do(req)
	if err != nil {
		return errors.New("the restart helper is not running")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<10))
		return fmt.Errorf("%s", strings.TrimSpace(string(b)))
	}
	return nil
}
