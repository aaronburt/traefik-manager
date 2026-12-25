// Command oauth-plugin is the single sign-on plugin for Traefik Manager.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/aaronburt/traefik-manager/internal/oauthplugin"
	"github.com/aaronburt/traefik-manager/internal/version"
)

func main() {
	address := os.Getenv("LISTEN")
	if address == "" {
		address = ":9100"
	}
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		res, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://127.0.0.1" + address[strings.LastIndex(address, ":"):] + "/healthz")
		if err != nil || res.StatusCode != http.StatusNoContent {
			os.Exit(1)
		}
		return
	}
	h := &http.Server{Addr: address, Handler: oauthplugin.Handler(time.Now), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = h.Shutdown(c)
	}()
	slog.Info("listening", "address", address, "version", version.Version)
	if err := h.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}
