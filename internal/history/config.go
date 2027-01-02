package history

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/aaronburt/traefik-manager/internal/store"
)

const scrape = 15

const head = "# Traefik Manager writes this file. Change how long history is kept under Settings, History.\n"

const rules = head + `groups:
  - name: requests
    interval: 5m
    rules:
      - record: manager:requests:5m
        expr: sum by (router) (increase(traefik_router_requests_total[315s])) / 1.05
      - record: manager:errors:5m
        expr: sum by (router) (increase(traefik_router_requests_total{code=~"5.."}[315s])) / 1.05
      - record: manager:durations:5m
        expr: sum by (router, le) (increase(traefik_router_request_duration_seconds_bucket[315s])) / 1.05
  - name: services
    interval: 15s
    rules:
      - record: manager:service_up
        expr: min by (service) (traefik_service_server_up)
      - record: manager:servers_down
        expr: sum by (service) (1 - traefik_service_server_up)
`

type object = map[string]any

func render(metrics string, keep store.History) ([]byte, error) {
	u, err := url.Parse(metrics)
	if err != nil || u.Host == "" {
		return nil, errors.New("the metrics address is not valid")
	}
	job := object{
		"job_name": "traefik", "scheme": u.Scheme, "metrics_path": u.Path,
		"static_configs": []any{object{"targets": []string{u.Host}}},
		"metric_relabel_configs": []any{
			object{"source_labels": []string{"__name__"}, "regex": "traefik_router_requests_total|traefik_router_request_duration_seconds_bucket|traefik_service_server_up", "action": "keep"},
			object{"source_labels": []string{"router", "service"}, "regex": ".+@file;.*|;.+@file", "action": "keep"},
		},
	}
	if u.User != nil {
		pw, _ := u.User.Password()
		job["basic_auth"] = object{"username": u.User.Username(), "password": pw}
	}
	b := bytes.NewBufferString(head)
	e := yaml.NewEncoder(b)
	e.SetIndent(2)
	err = e.Encode(object{
		"global":         object{"scrape_interval": fmt.Sprintf("%ds", scrape), "scrape_timeout": "5s"},
		"storage":        object{"tsdb": object{"retention": object{"time": fmt.Sprintf("%dd", keep.Days), "size": fmt.Sprintf("%dGB", keep.GB)}}},
		"rule_files":     []string{"rules.yml"},
		"scrape_configs": []any{job},
	})
	return b.Bytes(), err
}

func (r *Reader) write(keep store.History) error {
	main, err := render(r.Metrics, keep)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(r.Dir, 0o755); err != nil {
		return err
	}
	for name, b := range map[string][]byte{"prometheus.yml": main, "rules.yml": []byte(rules)} {
		path := filepath.Join(r.Dir, name)
		if was, err := os.ReadFile(path); err == nil && bytes.Equal(was, b) {
			continue
		}
		if err := store.WriteFile(path, b, 0o644); err != nil {
			return err
		}
		r.mu.Lock()
		r.stale = true
		r.mu.Unlock()
	}
	return nil
}

func bare(name string) string { return strings.TrimSuffix(name, "@file") }
