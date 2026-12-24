package traefik

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Client reads Traefik's API. The API is read-only: changes go through files.
type Client struct {
	Base string
	HTTP *http.Client

	mu   sync.Mutex
	last *State
	at   time.Time
}

// Item is one router, service or middleware as Traefik runs it.
type Item struct {
	Name         string            `json:"name"`
	Provider     string            `json:"provider"`
	Type         string            `json:"type,omitempty"`
	Status       string            `json:"status"`
	Errors       []string          `json:"error,omitempty"`
	ServerStatus map[string]string `json:"serverStatus,omitempty"`
	Raw          map[string]any    `json:"-"`
}

// EntryPoint is a port that Traefik listens on.
type EntryPoint struct {
	Name     string `json:"name"`
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Redirect string `json:"redirectsTo,omitempty"`
	TLS      bool   `json:"tls"`
}

// Certificate is one that Traefik serves.
type Certificate struct {
	Fingerprint string    `json:"certFingerprint"`
	SANs        []string  `json:"sans"`
	CommonName  string    `json:"commonName"`
	NotBefore   time.Time `json:"notBefore"`
	NotAfter    time.Time `json:"notAfter"`
	IssuerOrg   string    `json:"issuerOrg"`
	IssuerCN    string    `json:"issuerCN"`
	Status      string    `json:"status"`
}

// State is everything read from the API in one go. Items are keyed by
// "http/routers" and so on.
type State struct {
	Version      string
	Minor        int
	EntryPoints  []EntryPoint
	Items        map[string][]Item
	Certificates []Certificate
	HasCerts     bool // the version has a certificates endpoint
}

// ItemKinds are the lists the API serves.
var ItemKinds = []string{"http/routers", "http/services", "http/middlewares", "tcp/routers", "tcp/services", "tcp/middlewares", "udp/routers", "udp/services"}

var errNotFound = errors.New("not found")

func (c *Client) get(ctx context.Context, path string, page int, out any) (next int, err error) {
	u := strings.TrimSuffix(c.Base, "/") + "/api/" + path
	if page > 0 {
		u += "?per_page=500&page=" + strconv.Itoa(page)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, err
	}
	if p, err := url.Parse(c.Base); err == nil && p.User != nil {
		pw, _ := p.User.Password()
		req.SetBasicAuth(p.User.Username(), pw)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return 0, errNotFound
	}
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("Traefik's API answered %s", res.Status)
	}
	next, _ = strconv.Atoi(res.Header.Get("X-Next-Page"))
	return next, json.NewDecoder(res.Body).Decode(out)
}

func list[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	var all []T
	for page := 1; ; {
		var l []T
		next, err := c.get(ctx, path, page, &l)
		if err != nil {
			return nil, err
		}
		all = append(all, l...)
		if next <= page {
			return all, nil
		}
		page = next
	}
}

// State returns the live state, at most maxAge old.
func (c *Client) State(ctx context.Context, maxAge time.Duration) (*State, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last != nil && time.Since(c.at) < maxAge {
		return c.last, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	s, err := c.read(ctx)
	if err != nil {
		return nil, err
	}
	c.last, c.at = s, time.Now()
	return s, nil
}

var version = regexp.MustCompile(`^v?3\.(\d+)`)

// Minor reads 7 out of "3.7.17", or returns -1 for anything but Traefik 3.
func Minor(v string) int {
	m := version.FindStringSubmatch(v)
	if m == nil {
		return -1
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func (c *Client) read(ctx context.Context) (*State, error) {
	s := &State{Items: map[string][]Item{}}
	var v struct{ Version string }
	if _, err := c.get(ctx, "version", 0, &v); err != nil {
		return nil, err
	}
	s.Version, s.Minor = strings.TrimPrefix(v.Version, "v"), Minor(v.Version)
	if s.Minor < 0 {
		return nil, fmt.Errorf("this is Traefik %s, and the manager supports Traefik 3 only", v.Version)
	}

	eps, err := list[struct {
		Name    string
		Address string
		HTTP    struct {
			TLS          *struct{}
			Redirections struct {
				EntryPoint struct{ To string }
			}
		}
	}](ctx, c, "entrypoints")
	if err != nil {
		return nil, err
	}
	for _, e := range eps {
		addr, proto, ok := strings.Cut(e.Address, "/")
		if !ok {
			proto = "tcp"
		}
		port, _ := strconv.Atoi(addr[strings.LastIndex(addr, ":")+1:])
		s.EntryPoints = append(s.EntryPoints, EntryPoint{e.Name, port, proto, e.HTTP.Redirections.EntryPoint.To, e.HTTP.TLS != nil})
	}

	for _, k := range ItemKinds {
		raws, err := list[json.RawMessage](ctx, c, k)
		if err != nil {
			return nil, err
		}
		for _, r := range raws {
			var it Item
			if err := json.Unmarshal(r, &it); err != nil {
				return nil, err
			}
			if err := json.Unmarshal(r, &it.Raw); err != nil {
				return nil, err
			}
			s.Items[k] = append(s.Items[k], it)
		}
	}
	s.Certificates, err = list[Certificate](ctx, c, "certificates")
	s.HasCerts = err == nil
	if err != nil && !errors.Is(err, errNotFound) {
		return nil, err
	}
	return s, nil
}

// Live finds the copies of a file entry that Traefik runs. An entry point
// with its own defaults makes Traefik run one copy per entry point, named
// "<entry point>-<name>".
func (s *State) Live(kind, name string) []Item {
	var copies []Item
	for _, it := range s.Items[kind] {
		if it.Provider != "file" {
			continue
		}
		n := strings.TrimSuffix(it.Name, "@file")
		if n == name {
			return []Item{it}
		}
		for _, e := range s.EntryPoints {
			if n == e.Name+"-"+name {
				copies = append(copies, it)
			}
		}
	}
	return copies
}

// Has reports whether Traefik knows an entry such as "auth@docker".
func (s *State) Has(kind, name string) bool {
	for _, it := range s.Items[kind] {
		if it.Name == name {
			return true
		}
	}
	return false
}
