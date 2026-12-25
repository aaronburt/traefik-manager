package restart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

func dial(socket string, timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
}

type Options struct {
	Docker  string
	Traefik string
	Manager string
	Updates bool
	Log     string
}

type helper struct {
	docker                         *http.Client
	updates                        bool
	log                            string
	delay, every, settle, patience time.Duration

	mu           sync.Mutex
	doing, which string
	items        []Item
	seen         map[string]image
}

func newHelper(o Options) *helper {
	h := &helper{docker: dial(o.Docker, 0), updates: o.Updates, log: o.Log, delay: time.Second, every: time.Second, settle: 10 * time.Second, patience: 90 * time.Second}
	h.seen = map[string]image{}
	h.items = []Item{{ID: "traefik", Container: o.Traefik}}
	if o.Manager != "" {
		h.items = append(h.items, Item{ID: "manager", Container: o.Manager})
	}
	return h
}

func (h *helper) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /restart", func(w http.ResponseWriter, r *http.Request) {
		if !h.claim("restarting", "traefik") {
			http.Error(w, "An update is running. Try again when it has finished", http.StatusConflict)
			return
		}
		defer h.release()
		ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
		defer cancel()
		name := h.items[0].Container
		if err := h.call(ctx, http.MethodPost, "/containers/"+url.PathEscape(name)+"/restart?t=10", nil, nil); err != nil {
			slog.Error("restart failed", "error", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		slog.Info("restarted", "container", name)
		w.WriteHeader(http.StatusNoContent)
	})
	h.logRoutes(mux)
	h.updateRoutes(mux)
	return mux
}

func Serve(listen string, o Options) error {
	if o.Traefik == "" {
		return errors.New("set TRAEFIK_CONTAINER to the name of Traefik's container")
	}
	if err := os.Remove(listen); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l, err := net.Listen("unix", listen)
	if err != nil {
		return err
	}
	if err := os.Chmod(listen, 0o666); err != nil {
		return err
	}
	h := newHelper(o)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	h.recover(ctx)
	cancel()
	slog.Info("ready", "container", o.Traefik, "updates", o.Updates)
	return (&http.Server{Handler: h.handler(), ReadHeaderTimeout: 5 * time.Second}).Serve(l)
}

func ask(ctx context.Context, socket, method, path string) (*Report, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://restarter"+path, nil)
	if err != nil {
		return nil, err
	}
	res, err := dial(socket, 5*time.Second).Do(req)
	if err != nil {
		return nil, errors.New("the restart helper is not running")
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<10))
		return nil, fmt.Errorf("%s", strings.TrimSpace(string(b)))
	}
	out := &Report{}
	return out, json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

func Updates(ctx context.Context, socket string) (*Report, error) {
	return ask(ctx, socket, http.MethodGet, "/updates")
}

func Check(ctx context.Context, socket string) (*Report, error) {
	return ask(ctx, socket, http.MethodPost, "/updates/check")
}

func Update(ctx context.Context, socket, id string) (*Report, error) {
	return ask(ctx, socket, http.MethodPost, "/updates/"+url.PathEscape(id))
}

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
