package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/rs/zerolog"

	"github.com/aaronburt/traefik-manager/internal/alerts"
	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/counts"
	"github.com/aaronburt/traefik-manager/internal/history"
	"github.com/aaronburt/traefik-manager/internal/plugin"
	"github.com/aaronburt/traefik-manager/internal/restart"
	"github.com/aaronburt/traefik-manager/internal/server"
	"github.com/aaronburt/traefik-manager/internal/signins"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
	"github.com/aaronburt/traefik-manager/internal/version"
	"github.com/aaronburt/traefik-manager/internal/versions"
	"github.com/aaronburt/traefik-manager/internal/visits"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	zerolog.SetGlobalLevel(zerolog.Disabled)
	var err error
	switch cmd := strings.Join(os.Args[1:min(len(os.Args), 2)], ""); cmd {
	case "":
		err = serve()
	case "restarter":
		err = restart.Serve(env("LISTEN_SOCKET", "/run/restarter/restarter.sock"), restart.Options{
			Docker: env("DOCKER_SOCKET", "/var/run/docker.sock"), Traefik: os.Getenv("TRAEFIK_CONTAINER"),
			Manager: os.Getenv("MANAGER_CONTAINER"), History: os.Getenv("PROMETHEUS_CONTAINER"), Updates: os.Getenv("UPDATES") == "true",
			Log: env("ACCESS_LOG", "/traefik/logs/"+counts.LogName),
		})
	case "reset-access":
		err = resetAccess()
	case "healthcheck":
		err = healthcheck()
	default:
		err = fmt.Errorf("unknown command %q; use no command to run the server, or restarter, reset-access, healthcheck", cmd)
	}
	if err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func publicURL() (*url.URL, error) {
	u, err := url.Parse(os.Getenv("PUBLIC_URL"))
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || strings.Trim(u.Path, "/") != "" {
		return nil, errors.New("set PUBLIC_URL to the address people open, such as https://traefik.example.com")
	}
	u.Path = ""
	return u, nil
}

func serve() error {
	public, err := publicURL()
	if err != nil {
		return err
	}
	if public.Scheme == "http" {
		slog.Warn("PUBLIC_URL is not https, so passwords and cookies travel unprotected")
	}
	dir := env("DYNAMIC_DIR", "/dynamic")
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return fmt.Errorf("DYNAMIC_DIR (%s) has to be the folder with Traefik's dynamic configuration", dir)
	}
	probe, err := os.CreateTemp(dir, ".manager-*.tmp")
	if err != nil {
		return fmt.Errorf("the manager can't write to %s: %w", dir, err)
	}
	probe.Close()
	os.Remove(probe.Name())

	var trusted []netip.Prefix
	for _, c := range strings.FieldsFunc(os.Getenv("TRUSTED_PROXIES"), func(r rune) bool { return r == ',' || r == ' ' }) {
		p, err := netip.ParsePrefix(c)
		if err != nil {
			return fmt.Errorf("TRUSTED_PROXIES: %w", err)
		}
		trusted = append(trusted, p)
	}
	appCert, err := server.ParseAppCert(os.Getenv("ANDROID_APP_CERT"))
	if err != nil {
		return err
	}
	plugins, err := plugin.Parse(os.Getenv("PLUGINS"))
	if err != nil {
		return fmt.Errorf("PLUGINS: %w", err)
	}
	st, err := store.Open(env("DATA_DIR", "/data"))
	if err != nil {
		return err
	}
	defer st.Close()

	m := &config.Manager{
		Dir: dir, TraefikDir: env("TRAEFIK_DYNAMIC_DIR", "/etc/traefik/dynamic"), DefaultFile: env("DEFAULT_FILE", "manager.yml"),
		Store: st, Traefik: &traefik.Client{Base: env("TRAEFIK_API_URL", "http://traefik:8080"), HTTP: &http.Client{Timeout: 5 * time.Second}},
		Versions: &versions.Repo{Path: filepath.Join(env("DATA_DIR", "/data"), "versions.git")}, StaticFile: os.Getenv("TRAEFIK_STATIC_FILE"),
		ConfirmTime: time.Minute, LandTime: 10 * time.Second,
	}
	m.Resume()
	s := &server.Server{
		Config: m, Store: st, PublicURL: public, Trusted: trusted, Plugins: plugins, AppCert: appCert,
		StaticFile: m.StaticFile, LogFile: os.Getenv("TRAEFIK_LOG_FILE"), RestartSocket: os.Getenv("RESTARTER_SOCKET"),
	}
	metrics := env("TRAEFIK_METRICS_URL", strings.TrimSuffix(m.Traefik.Base, "/")+"/metrics")
	data := env("DATA_DIR", "/data")
	if s.Counts, err = counts.Open(filepath.Join(data, "counts.json"), metrics, &http.Client{Timeout: 5 * time.Second}); err != nil {
		return err
	}
	if s.Visits, err = visits.Open(filepath.Join(data, "visits.json")); err != nil {
		return err
	}
	if s.SignIns, err = signins.Open(filepath.Join(data, "signins.json")); err != nil {
		return err
	}
	s.History = history.New(env("PROMETHEUS_URL", "http://prometheus:9090"), metrics, filepath.Join(data, "prometheus"), &http.Client{Timeout: 20 * time.Second})
	s.Backup = filepath.Join(data, "traefik.yml.before")
	if s.Alerts, err = alerts.Open(filepath.Join(data, "alerts.json"), public.String(), s.Hooks); err != nil {
		return err
	}
	h := &http.Server{Addr: env("LISTEN", ":9000"), Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	h.RegisterOnShutdown(s.Stop)
	if l := s.FirstSetup(); l != "" {
		slog.Info("nobody can sign in yet; open this link to create the first admin", "link", l)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	counted := make(chan struct{})
	go func() {
		defer close(counted)
		s.Count(ctx)
	}()
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		s.Watch(ctx)
	}()
	go s.KeepHistory(ctx)
	go m.Watch(ctx)
	done := make(chan error, 1)
	go func() { done <- h.ListenAndServe() }()
	slog.Info("listening", "version", version.Version, "address", h.Addr, "traefik", redactedURL(m.Traefik.Base))
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		c, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		<-counted
		<-watched
		return h.Shutdown(c)
	}
}

func redactedURL(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return u.Redacted()
}

func resetAccess() error {
	if len(os.Args) != 3 {
		return errors.New("usage: traefik-manager reset-access EMAIL")
	}
	public, err := publicURL()
	if err != nil {
		return err
	}
	st, err := store.Open(env("DATA_DIR", "/data"))
	if err != nil {
		return err
	}
	defer st.Close()
	t, found := auth.Token(), false
	err = st.Update(func(d *store.Data) error {
		for i := range d.People {
			if strings.EqualFold(d.People[i].Email, os.Args[2]) {
				d.People[i].Setup, d.People[i].SetupUntil, found = auth.Digest(t), time.Now().UTC().Add(time.Hour), true
				d.DropSessions(d.People[i].ID, "")
			}
		}
		if !found {
			return fmt.Errorf("nobody has the email %s", os.Args[2])
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Println("Start the manager again, then open this link within an hour:")
	fmt.Println(server.SetupLink(public.String(), t))
	return nil
}

func healthcheck() error {
	a := env("LISTEN", ":9000")
	res, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://127.0.0.1" + a[strings.LastIndex(a, ":"):] + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return errors.New(res.Status)
	}
	return nil
}
