package traefik

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Client struct {
	Base string
	HTTP *http.Client

	mu   sync.Mutex
	last *State
	at   time.Time
}

type Item struct {
	Name         string            `json:"name"`
	Provider     string            `json:"provider"`
	Type         string            `json:"type,omitempty"`
	Status       string            `json:"status"`
	Errors       []string          `json:"error,omitempty"`
	ServerStatus map[string]string `json:"serverStatus,omitempty"`
	Raw          map[string]any    `json:"-"`
}

type EntryPoint struct {
	Name         string   `json:"name"`
	Port         int      `json:"port"`
	Protocol     string   `json:"protocol"`
	Redirect     string   `json:"redirectsTo,omitempty"`
	TLS          bool     `json:"tls"`
	CertResolver string   `json:"certResolver,omitempty"`
	TLSOptions   string   `json:"tlsOptions,omitempty"`
	AsDefault    bool     `json:"asDefault,omitempty"`
	Middlewares  []string `json:"-"`
}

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

type State struct {
	Version      string
	Minor        int
	EntryPoints  []EntryPoint
	Items        map[string][]Item
	Certificates []Certificate
	HasCerts     bool
}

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
		Name      string
		Address   string
		AsDefault bool
		HTTP      struct {
			Middlewares  []string
			TLS          *struct{ CertResolver, Options string }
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
		ep := EntryPoint{Name: e.Name, Port: port, Protocol: proto, Redirect: e.HTTP.Redirections.EntryPoint.To, AsDefault: e.AsDefault, Middlewares: e.HTTP.Middlewares}
		if t := e.HTTP.TLS; t != nil {
			ep.TLS, ep.CertResolver, ep.TLSOptions = true, t.CertResolver, t.Options
		}
		s.EntryPoints = append(s.EntryPoints, ep)
	}

	if err := c.fill(ctx, s, ItemKinds); err != nil {
		return nil, err
	}
	return s, nil
}

var healthKinds = []string{"http/routers", "http/services", "tcp/routers", "tcp/services", "udp/routers"}

func (c *Client) Health(ctx context.Context) (*State, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	s := &State{Items: map[string][]Item{}}
	if err := c.fill(ctx, s, healthKinds); err != nil {
		return nil, err
	}
	return s, nil
}

func (c *Client) fill(ctx context.Context, s *State, kinds []string) error {
	for _, k := range kinds {
		raws, err := list[json.RawMessage](ctx, c, k)
		if err != nil {
			return err
		}
		for _, r := range raws {
			var it Item
			if err := json.Unmarshal(r, &it); err != nil {
				return err
			}
			if err := json.Unmarshal(r, &it.Raw); err != nil {
				return err
			}
			s.Items[k] = append(s.Items[k], it)
		}
	}
	var err error
	s.Certificates, err = list[Certificate](ctx, c, "certificates")
	s.HasCerts = err == nil
	if err != nil && !errors.Is(err, errNotFound) {
		return err
	}
	return nil
}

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
		if entry, ok := strings.CutSuffix(n, name); ok && slices.ContainsFunc(s.EntryPoints, func(e EntryPoint) bool {
			return len(entry) == len(e.Name)+1 && entry[len(e.Name)] == '-' && entry[:len(e.Name)] == e.Name
		}) {
			copies = append(copies, it)
		}
	}
	return copies
}

func (s *State) Has(kind, name string) bool {
	for _, it := range s.Items[kind] {
		if it.Name == name {
			return true
		}
	}
	return false
}
