package server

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
	"slices"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"
	"golang.org/x/crypto/bcrypt"

	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/restart"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
	"github.com/aaronburt/traefik-manager/internal/version"
	"github.com/aaronburt/traefik-manager/internal/yamledit"
)

type status struct {
	Level   string   `json:"level"`
	Text    string   `json:"text"`
	Details []string `json:"details,omitempty"`
}

type item struct {
	Kind     string            `json:"kind"`
	Name     string            `json:"name"`
	Source   string            `json:"source"`
	File     string            `json:"file,omitempty"`
	ReadOnly string            `json:"readOnly,omitempty"`
	Change   string            `json:"change,omitempty"`
	Def      map[string]any    `json:"definition"`
	YAML     string            `json:"yaml"`
	Rule     []traefik.Address `json:"addresses,omitempty"`
	Matches  []traefik.Address `json:"matches,omitempty"`
	UsedBy   []string          `json:"usedBy"`
	Long     bool              `json:"long,omitempty"`
	Status   status            `json:"status"`
	Servers  map[string]string `json:"serverStatus,omitempty"`
	Breaks   []broken          `json:"breaks,omitempty"`
}

type broken struct {
	Policy  string `json:"policy"`
	Message string `json:"message"`
}

func kindOf(r *http.Request) string { return r.PathValue("proto") + "/" + r.PathValue("kind") }

type view struct {
	files, draft config.Set
	drafts       map[string]store.Draft
	live         *traefik.State
	users        map[config.Ref][]string
	brief        bool
	policies     []store.Policy
	breaches     []config.Breach
}

func (s *Server) look(r *http.Request) (view, error) {
	files, draft, drafts, err := s.Config.Sets()
	if err != nil {
		return view{}, err
	}
	return view{files: files, draft: draft, drafts: drafts, live: s.Config.Live(r.Context()), policies: s.Store.Get().ActivePolicies()}, nil
}

func (v view) applied() view {
	return view{files: v.files, draft: v.files, live: v.live, brief: v.brief, policies: v.policies}
}

func (v view) indexed() view {
	if v.users == nil {
		v.users = v.draft.Users()
		v.breaches = v.judged()
	}
	return v
}

func (v view) judged() []config.Breach {
	if v.live == nil {
		return []config.Breach{}
	}
	return v.draft.Breaches(v.live, v.policies)
}

func (v view) items(p store.Person, kind string) []item {
	v = v.indexed()
	files, draft, drafts, live := v.files, v.draft, v.drafts, v.live
	out := []item{}
	proto, what, _ := strings.Cut(kind, "/")
	finish := func(it item, e config.Entry) {
		if it.UsedBy == nil {
			it.UsedBy = []string{}
		}
		if rule, ok := it.Def["rule"].(string); ok && what == "routers" {
			if as := traefik.ParseRule(proto, rule); traefik.Simple(as) {
				it.Rule = as
			} else if full(p) {
				it.Matches = as
			}
		}
		if v.brief && what == "middlewares" && full(p) {
			it.Def, it.Long = brief(it.Def)
		}
		switch {
		case it.Long:
			it.Def, it.YAML = shown(p, kind, it.Def)
		case full(p):
			it.YAML = e.YAML()
		default:
			it.Def, it.YAML = shown(p, kind, it.Def)
		}
		if !full(p) {
			it.Status.Details, it.Servers = nil, places(it.Servers)
		}
		out = append(out, it)
	}
	breaks := map[string][]broken{}
	if what == "routers" {
		for _, b := range v.breaches {
			if b.Kind == kind {
				breaks[b.Route] = append(breaks[b.Route], broken{b.Policy, b.Message})
			}
		}
	}
	onDisk := map[string]bool{}
	for _, e := range files.Entries(kind) {
		onDisk[e.Name] = true
	}
	for _, e := range draft.Entries(kind) {
		it := item{Kind: kind, Name: e.Name, Source: "file", File: e.File, ReadOnly: e.ReadOnly, Def: e.Value, UsedBy: v.users[config.Ref{Kind: kind, Name: e.Name}]}
		if d, ok := drafts[e.Key()]; ok {
			it.Change = "edited"
			if d.Base == nil {
				it.Change = "added"
			}
		}
		exists := onDisk[e.Name]
		var copies []traefik.Item
		if live != nil {
			copies = live.Live(kind, e.Name)
		}
		it.Status, it.Servers = health(live, kind, copies, exists)
		if it.Breaks = breaks[e.Name]; it.Breaks != nil && it.Status.Level == "ok" {
			it.Status = status{Level: "warn", Text: "Breaks a policy", Details: it.Status.Details}
		}
		finish(it, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func outside(live *traefik.State) []string {
	var names []string
	if live == nil {
		return names
	}
	seen := map[string]bool{}
	for _, kind := range traefik.ItemKinds {
		for _, x := range live.Items[kind] {
			if x.Provider != "file" && x.Provider != "internal" && !seen[x.Name] {
				seen[x.Name] = true
				names = append(names, x.Name)
			}
		}
	}
	sort.Strings(names)
	return names
}

func strList(v any) []string {
	l, _ := v.([]any)
	out := []string{}
	for _, x := range l {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

func health(live *traefik.State, kind string, copies []traefik.Item, exists bool) (status, map[string]string) {
	switch {
	case !exists:
		return status{Level: "wait", Text: "Not applied yet"}, nil
	case !slices.Contains(traefik.ItemKinds, kind):
		return status{Level: "ok", Text: "In use"}, nil
	case live == nil:
		return status{Level: "wait", Text: "Traefik can't be reached"}, nil
	case len(copies) == 0:
		return status{Level: "bad", Text: "Traefik has not loaded this"}, nil
	}
	st, servers := status{Level: "ok", Text: "Working"}, map[string]string{}
	for _, c := range copies {
		for u, v := range c.ServerStatus {
			servers[u] = v
		}
		for _, e := range c.Errors {
			if !slices.Contains(st.Details, e) {
				st.Details = append(st.Details, e)
			}
		}
		if c.Status == "disabled" {
			st.Level, st.Text = "bad", "Not working"
		} else if c.Status == "warning" && st.Level == "ok" {
			st.Level, st.Text = "warn", "Working, with a warning"
		}
	}
	if strings.HasSuffix(kind, "/routers") {
		name := serviceName(copies[0])
		for _, svc := range live.Items[strings.TrimSuffix(kind, "routers")+"services"] {
			if svc.Name != name {
				continue
			}
			for u, v := range svc.ServerStatus {
				servers[u] = v
			}
		}
	}
	down := 0
	for _, v := range servers {
		if v != "UP" {
			down++
		}
	}
	if down > 0 && st.Level == "ok" {
		st.Level, st.Text = "warn", "Server down"
		if down == len(servers) {
			st = status{Level: "bad", Text: "All servers down"}
		}
	}
	return st, servers
}

func serviceName(r traefik.Item) string {
	n, _ := r.Raw["service"].(string)
	if n != "" && !strings.Contains(n, "@") {
		n += "@" + r.Provider
	}
	return n
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, p store.Person) {
	if !slices.Contains(config.Kinds, kindOf(r)) {
		problem(w, http.StatusNotFound, "There is no %s section.", kindOf(r))
		return
	}
	v, err := s.look(r)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, v.items(p, kindOf(r)))
}

func (s *Server) get(w http.ResponseWriter, r *http.Request, p store.Person) {
	v, err := s.look(r)
	if err != nil {
		fail(w, err)
		return
	}
	for _, it := range v.items(p, kindOf(r)) {
		if it.Name == r.PathValue("name") {
			reply(w, 200, it)
			return
		}
	}
	problem(w, http.StatusNotFound, "%s does not exist.", r.PathValue("name"))
}

type input struct {
	Definition map[string]any    `json:"definition"`
	Addresses  []traefik.Address `json:"addresses"`
	Extra      string            `json:"extra"`
	YAML       string            `json:"yaml"`
}

func parseYAML(s string) (map[string]any, error) {
	root, err := yamledit.Parse([]byte(s))
	if err != nil {
		return nil, fmt.Errorf("the YAML can't be read: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if root == nil {
		return map[string]any{}, nil
	}
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("write settings as name: value pairs")
	}
	v, err := yamledit.Value(root)
	if err != nil {
		return nil, err
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("write settings as name: value pairs")
	}
	return m, nil
}

func (in input) value(kind string) (map[string]any, error) {
	proto, what, _ := strings.Cut(kind, "/")
	if in.YAML != "" {
		if in.Definition != nil || in.Addresses != nil || in.Extra != "" {
			return nil, errors.New("send either yaml or a definition, not both")
		}
		v, err := parseYAML(in.YAML)
		if err == nil && what == "middlewares" && len(v) != 1 {
			err = errors.New("a middleware needs exactly one type")
		}
		return v, err
	}
	v := in.Definition
	if v == nil {
		v = map[string]any{}
	}
	if in.Addresses != nil {
		if what != "routers" || proto == "udp" {
			return nil, errors.New("only routes have addresses")
		}
		if len(in.Addresses) == 0 {
			return nil, errors.New("enter a domain")
		}
		for _, a := range in.Addresses {
			switch {
			case strings.TrimSpace(a.Host) == "" || strings.ContainsAny(a.Host, "` /"):
				return nil, fmt.Errorf("%q is not a valid domain", a.Host)
			case !slices.Contains([]string{"", "all", "prefix", "exact", "regex"}, a.Match):
				return nil, fmt.Errorf("%q is not a way to match a path", a.Match)
			case strings.Contains(a.Path, "`"):
				return nil, errors.New("remove the backtick from the path")
			case (a.Match == "prefix" || a.Match == "exact") && !strings.HasPrefix(a.Path, "/"):
				return nil, errors.New("start the path with a slash, such as /shop")
			case a.Match == "regex" && a.Path == "":
				return nil, errors.New("enter a pattern")
			}
			for _, c := range a.Also {
				if err := c.Check(proto); err != nil {
					return nil, err
				}
			}
		}
		v["rule"] = traefik.BuildRule(proto, in.Addresses)
	}
	if strings.TrimSpace(in.Extra) != "" {
		x, err := parseYAML(in.Extra)
		if err != nil {
			return nil, err
		}
		into := v
		if what == "services" {
			lb, ok := v["loadBalancer"].(map[string]any)
			if !ok {
				return nil, errors.New("extra settings need a loadBalancer")
			}
			into = lb
		}
		if what == "middlewares" {
			for _, t := range v {
				m, ok := t.(map[string]any)
				if !ok || len(v) != 1 {
					return nil, errors.New("extra settings need one type of middleware")
				}
				into = m
			}
		}
		for k, e := range x {
			for have := range into {
				if strings.EqualFold(have, k) {
					return nil, fmt.Errorf("%q is set by the fields above. Remove it here", k)
				}
			}
			into[k] = e
		}
	}
	if what == "middlewares" && len(v) != 1 {
		return nil, errors.New("a middleware needs exactly one type")
	}
	return v, nil
}

func (s *Server) readYAML(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct{ YAML string }
	if !readUpTo(w, r, &in, maxSettings) {
		return
	}
	v, err := parseYAML(in.YAML)
	if err != nil {
		problem(w, http.StatusUnprocessableEntity, "%s", sentence(err))
		return
	}
	reply(w, 200, map[string]any{"definition": v})
}

func sentence(err error) string {
	s := err.Error()
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

func (s *Server) save(create bool) handler {
	return func(w http.ResponseWriter, r *http.Request, p store.Person) {
		var in input
		if !readUpTo(w, r, &in, maxSettings) {
			return
		}
		kind := kindOf(r)
		if kind == config.Certificates {
			problem(w, http.StatusUnprocessableEntity, "Upload certificates instead.")
			return
		}
		v, err := in.value(kind)
		if err == nil && shortened(v) {
			err = errors.New("this list was shortened for display. Reload the page and edit it again")
		}
		if err != nil {
			problem(w, http.StatusUnprocessableEntity, "%s", sentence(err))
			return
		}
		if err := s.Config.Save(r.Context(), p.Name, kind, r.PathValue("name"), v, create); err != nil {
			fail(w, err)
			return
		}
		s.get(w, r, p)
	}
}

func (s *Server) remove(w http.ResponseWriter, r *http.Request, p store.Person) {
	if err := s.Config.Save(r.Context(), p.Name, kindOf(r), r.PathValue("name"), nil, false); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type change struct {
	config.Change
	BeforeYAML  string            `json:"beforeYaml"`
	AfterYAML   string            `json:"afterYaml"`
	BeforeRule  []traefik.Address `json:"beforeAddresses,omitempty"`
	AfterRule   []traefik.Address `json:"afterAddresses,omitempty"`
	Certificate *config.CertInfo  `json:"certificate,omitempty"`
}

type pending struct {
	Changes []change       `json:"changes"`
	Last    map[string]any `json:"lastApplied,omitempty"`
}

func (s *Server) shape(p store.Person, c config.Change) change {
	x := change{Change: c}
	if c.Kind == config.Certificates {
		v := c.After
		if v == nil {
			v = c.Before
		}
		if i, err := s.Config.CertInfo(v); err == nil {
			x.Certificate = &i
		}
	}
	before, after := c.Before, c.After
	if _, what, _ := strings.Cut(c.Kind, "/"); what == "middlewares" && full(p) {
		before, after = briefChange(before, after)
	}
	x.Before, x.BeforeYAML = shown(p, c.Kind, before)
	x.After, x.AfterYAML = shown(p, c.Kind, after)
	if proto, what, _ := strings.Cut(c.Kind, "/"); what == "routers" && proto != "udp" {
		parse := func(v map[string]any) []traefik.Address {
			r, _ := v["rule"].(string)
			if as := traefik.ParseRule(proto, r); full(p) || traefik.Simple(as) {
				return as
			}
			return nil
		}
		x.BeforeRule, x.AfterRule = parse(c.Before), parse(c.After)
	}
	return x
}

func (s *Server) pending(p store.Person, cs []config.Change) pending {
	out := pending{Changes: []change{}}
	for _, c := range cs {
		out.Changes = append(out.Changes, s.shape(p, c))
	}
	if a := s.Store.Get().Applied; a != nil {
		out.Last = map[string]any{"id": a.ID, "by": a.By, "at": a.At}
		if !a.Deadline.IsZero() {
			out.Last["confirmBy"] = a.Deadline
		}
	}
	return out
}

func (s *Server) changes(w http.ResponseWriter, _ *http.Request, p store.Person) {
	cs, err := s.Config.Changes()
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, s.pending(p, cs))
}

func (s *Server) discard(w http.ResponseWriter, r *http.Request, _ store.Person) {
	if err := s.Config.Discard(kindOf(r), r.PathValue("name")); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) apply(w http.ResponseWriter, r *http.Request, p store.Person) {
	ctx, cancel := detached(r, time.Minute)
	defer cancel()
	res, err := s.Config.Apply(ctx, p.Name, s.PublicURL)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, res)
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request, _ store.Person) {
	if err := s.Config.Confirm(r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request, p store.Person) {
	if err := s.Config.Undo(r.PathValue("id"), p.Name); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) testAddress(w http.ResponseWriter, r *http.Request, p store.Person) {
	var in struct {
		URL     string
		Name    string
		Route   *input
		Method  string
		IP      string
		Headers map[string]string
	}
	if !read(w, r, &in) {
		return
	}
	if !strings.Contains(in.URL, "://") {
		in.URL = "https://" + in.URL
	}
	u, err := url.Parse(in.URL)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		problem(w, http.StatusUnprocessableEntity, "That is not a valid web address.")
		return
	}
	if in.IP != "" && net.ParseIP(in.IP) == nil {
		problem(w, http.StatusUnprocessableEntity, "That is not a valid IP address.")
		return
	}
	_, draft, _, err := s.Config.Sets()
	if err != nil {
		fail(w, err)
		return
	}
	cs := draft.Candidates(s.Config.Live(r.Context()))
	if in.Route != nil {
		v, err := in.Route.value("http/routers")
		if err != nil {
			problem(w, http.StatusUnprocessableEntity, "%s", sentence(err))
			return
		}
		cs = slices.DeleteFunc(cs, func(c traefik.Candidate) bool { return c.Name == in.Name })
		c := traefik.Candidate{Name: in.Name, Rule: fmt.Sprint(v["rule"])}
		_, _ = fmt.Sscan(fmt.Sprint(v["priority"]), &c.Priority)
		if err := traefik.CheckRule("http", c.Rule, ""); err != nil {
			problem(w, http.StatusUnprocessableEntity, "%s", sentence(err))
			return
		}
		var eps []traefik.EntryPoint
		if live := s.Config.Live(r.Context()); live != nil {
			eps = live.EntryPoints
		}
		cs = append(cs, traefik.Schemes(c, v, eps)...)
	}
	hits := traefik.MatchRequest(traefik.Request{URL: u, Method: in.Method, IP: in.IP, Headers: in.Headers}, cs)
	if hits == nil {
		hits = []traefik.Candidate{}
	}
	if !full(p) {
		for i := range hits {
			hits[i].Rule = outlineRule("http", hits[i].Rule)
		}
	}
	reply(w, 200, map[string]any{"matches": hits})
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request, p store.Person) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		problem(w, http.StatusBadRequest, "Choose a certificate file and a key file, under 1 MB together.")
		return
	}
	part := func(n string) []byte {
		f, _, err := r.FormFile(n)
		if err != nil {
			return nil
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		return b
	}
	cert, key := part("certificate"), part("key")
	if cert == nil || key == nil {
		problem(w, http.StatusUnprocessableEntity, "Choose a certificate file and a key file.")
		return
	}
	id, info, err := s.Config.Upload(r.Context(), p.Name, cert, key, r.FormValue("replace"))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusCreated, map[string]any{"id": id, "domains": info.Domains, "notAfter": info.NotAfter})
}

type cert struct {
	ID       string    `json:"id,omitempty"`
	Source   string    `json:"source"`
	Domains  []string  `json:"domains"`
	Issuer   string    `json:"issuer"`
	From     time.Time `json:"notBefore,omitzero"`
	Until    time.Time `json:"notAfter,omitzero"`
	Change   string    `json:"change,omitempty"`
	ReadOnly string    `json:"readOnly,omitempty"`
	UsedBy   []string  `json:"usedBy"`
	Error    string    `json:"error,omitempty"`
}

func covers(cert, host string) bool {
	if strings.EqualFold(cert, host) {
		return true
	}
	c, ok := strings.CutPrefix(cert, "*.")
	_, h, dot := strings.Cut(host, ".")
	return ok && dot && strings.EqualFold(c, h)
}

func sameNames(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

func (s *Server) certs(v view, p store.Person) []cert {
	out := s.allCerts(v)
	for i := range out {
		if out[i].Error != "" && !full(p) {
			out[i].Error = askAdmin
		}
	}
	return out
}

func (s *Server) allCerts(v view) []cert {
	draft, drafts, live := v.draft, v.drafts, v.live
	out := []cert{}
	for _, e := range draft.Entries(config.Certificates) {
		c := cert{ID: e.Name, Source: "file", ReadOnly: e.ReadOnly}
		info, err := s.Config.CertInfo(e.Value)
		if err != nil {
			c.Error = sentence(err)
		}
		c.Domains, c.From, c.Until, c.Issuer = info.Domains, info.NotBefore, info.NotAfter, info.Issuer
		if _, ok := drafts[e.Key()]; ok {
			c.Change = "added"
		}
		out = append(out, c)
	}
	type use struct {
		name, resolver string
		hosts          []string
	}
	var uses []use
	add := func(name, proto string, v map[string]any) {
		t, ok := v["tls"].(map[string]any)
		res, _ := t["certResolver"].(string)
		if !ok {
			var ep traefik.EntryPoint
			if proto == "http" && live != nil {
				ep, ok = traefik.InheritedTLS(live.EntryPoints, v)
			}
			if !ok {
				return
			}
			res = ep.CertResolver
		}
		uses = append(uses, use{name, res, traefik.Domains(proto, fmt.Sprint(v["rule"]))})
	}
	for _, proto := range []string{"http", "tcp"} {
		for _, e := range draft.Entries(proto + "/routers") {
			add(e.Name, proto, e.Value)
		}
		if live != nil {
			for _, it := range live.Items[proto+"/routers"] {
				if it.Provider != "file" {
					add(it.Name, proto, it.Raw)
				}
			}
		}
	}
	if live != nil {
		for _, l := range live.Certificates {
			d := l.SANs
			if len(d) == 0 {
				d = []string{l.CommonName}
			}
			if slices.ContainsFunc(out, func(c cert) bool { return sameNames(c.Domains, d) && c.Until.Equal(l.NotAfter) }) {
				continue
			}
			issuer := l.IssuerCN
			if l.IssuerOrg != "" {
				issuer = l.IssuerOrg
			}
			c := cert{Source: "unknown", Domains: d, From: l.NotBefore, Until: l.NotAfter, Issuer: issuer}
			for _, u := range uses {
				if u.resolver != "" && slices.ContainsFunc(u.hosts, func(h string) bool { return slices.ContainsFunc(d, func(x string) bool { return covers(x, h) }) }) {
					c.Source = u.resolver
				}
			}
			out = append(out, c)
		}
	}
	if live != nil && live.HasCerts {
		for _, u := range uses {
			for _, h := range u.hosts {
				if u.resolver != "" && !slices.ContainsFunc(out, func(c cert) bool {
					return slices.ContainsFunc(c.Domains, func(d string) bool { return covers(d, h) })
				}) {
					out = append(out, cert{Source: u.resolver, Domains: []string{h}})
				}
			}
		}
	}
	var domains []string
	for i := range out {
		if out[i].Domains == nil {
			out[i].Domains = []string{}
		}
		out[i].UsedBy = []string{}
		for _, u := range uses {
			if slices.ContainsFunc(u.hosts, func(h string) bool {
				return slices.ContainsFunc(out[i].Domains, func(d string) bool { return covers(d, h) })
			}) {
				out[i].UsedBy = append(out[i].UsedBy, u.name)
			}
		}
		domains = append(domains, out[i].Domains...)
	}
	if s.LogFile != "" {
		why := traefik.RenewalErrors(s.LogFile, domains)
		for i, c := range out {
			if c.Source == "file" || !c.Until.IsZero() && s.Now().Before(c.Until.Add(-c.Until.Sub(c.From)/3)) {
				continue
			}
			for _, d := range c.Domains {
				if why[d] != "" {
					out[i].Error = why[d]
				}
			}
		}
	}
	return out
}

func (s *Server) certificates(w http.ResponseWriter, r *http.Request, p store.Person) {
	v, err := s.look(r)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, s.certs(v, p))
}

type resolver struct {
	Name      string `json:"name"`
	Challenge string `json:"challenge"`
}

func (s *Server) resolvers(live *traefik.State, draft config.Set) []resolver {
	out := []resolver{}
	var static struct {
		CertificatesResolvers map[string]struct {
			ACME map[string]any `yaml:"acme"`
		} `yaml:"certificatesResolvers"`
	}
	if s.StaticFile != "" {
		b, err := os.ReadFile(s.StaticFile)
		if err == nil {
			err = yaml.Unmarshal(b, &static)
		}
		if err != nil {
			slog.Warn("could not read Traefik's main config file", "error", err)
		}
	}
	for n, c := range static.CertificatesResolvers {
		x := resolver{Name: n}
		for _, k := range []string{"dns", "http", "tls"} {
			if _, ok := c.ACME[k+"Challenge"]; ok {
				x.Challenge = k
			}
		}
		out = append(out, x)
	}
	named := func(n string) {
		if n != "" && !slices.ContainsFunc(out, func(r resolver) bool { return r.Name == n }) {
			out = append(out, resolver{Name: n})
		}
	}
	add := func(v map[string]any) {
		t, _ := v["tls"].(map[string]any)
		n, _ := t["certResolver"].(string)
		named(n)
	}
	if live != nil {
		for _, e := range live.EntryPoints {
			named(e.CertResolver)
		}
	}
	for _, k := range []string{"http/routers", "tcp/routers"} {
		for _, e := range draft.Entries(k) {
			add(e.Value)
		}
		if live != nil {
			for _, it := range live.Items[k] {
				add(it.Raw)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

type overview struct {
	Connected   bool                 `json:"connected"`
	Version     string               `json:"version"`
	EntryPoints []traefik.EntryPoint `json:"entryPoints"`
	Resolvers   []resolver           `json:"resolvers"`
	Pending     int                  `json:"pending"`
	Self        string               `json:"self,omitempty"`
}

func (s *Server) summary(v view) overview {
	out := overview{EntryPoints: []traefik.EntryPoint{}, Resolvers: s.resolvers(v.live, v.draft), Pending: len(v.drafts)}
	if v.live != nil {
		out.Connected, out.Version = true, v.live.Version
		out.EntryPoints = append(out.EntryPoints, v.live.EntryPoints...)
	}
	if hits := traefik.Match(s.PublicURL, v.files.Candidates(v.live)); len(hits) > 0 {
		out.Self = hits[0].Name
	}
	return out
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request, _ store.Person) {
	v, err := s.look(r)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, s.summary(v))
}

func (s *Server) state(w http.ResponseWriter, r *http.Request, p store.Person) {
	out, err := s.snapshot(r, p)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, out)
}

func (s *Server) snapshot(r *http.Request, p store.Person) (map[string]any, error) {
	v, err := s.look(r)
	if err != nil {
		return nil, err
	}
	v.brief = true
	v = v.indexed()
	all := func(v view) map[string][]item {
		v = v.indexed()
		out := map[string][]item{}
		for _, k := range config.Kinds {
			if k != config.Certificates {
				out[k] = v.items(p, k)
			}
		}
		return out
	}
	ch := s.pending(p, config.Changes(v.files, v.drafts))
	draft := all(v)
	live := draft
	if len(v.drafts) > 0 {
		live = all(v.applied())
	}
	return map[string]any{
		"me": map[string]string{"id": p.ID, "name": p.Name, "role": p.Role}, "overview": s.summary(v), "live": live, "draft": draft,
		"certificates": s.certs(v, p), "counts": s.countState(), "history": s.historyState(), "changes": ch.Changes, "lastApplied": ch.Last, "notifications": s.notes(v, p), "policies": s.policies(), "canRestart": s.RestartSocket != "", "canUpdate": p.Role == store.Admin && s.canUpdate(r.Context()),
		"assist":  s.assistState(p),
		"version": version.Version, "source": version.Source(),
	}, nil
}

type note struct {
	Level string `json:"level"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Kind  string `json:"kind"`
	Name  string `json:"name,omitempty"`
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request, p store.Person) {
	v, err := s.look(r)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, s.notes(v, p))
}

func (s *Server) notes(v view, p store.Person) []note {
	out := []note{}
	v = v.applied().indexed()
	files, live := v.files, v.live
	if live == nil {
		out = append(out, note{Level: "bad", Title: "Traefik can't be reached", Text: "The manager could not read Traefik's API, so statuses are missing.", Kind: "overview"})
	}
	minor := -1
	if live != nil {
		minor = live.Minor
		if minor > traefik.LibraryMinor {
			out = append(out, note{Level: "warn", Title: "Traefik is newer than this manager", Text: fmt.Sprintf("The manager checks files with Traefik 3.%d, so it may refuse newer settings.", traefik.LibraryMinor), Kind: "overview"})
		}
	}
	if names := outside(live); len(names) > 0 {
		title := fmt.Sprintf("%d entries are not in the config files", len(names))
		if len(names) == 1 {
			title = "1 entry is not in the config files"
		}
		out = append(out, note{Level: "warn", Title: title, Text: "Traefik runs " + strings.Join(names, ", ") + ", which the manager doesn't show. Turn that provider off, or move them into the files.", Kind: "overview"})
	}
	for _, x := range files.FileProblems(minor) {
		why := x.Message + "."
		if !full(p) {
			why = askAdmin
		}
		out = append(out, note{"bad", x.File + " is broken", why + " Traefik ignores every change until this is fixed, and would lose all file routes if it restarted.", "file", x.File})
	}
	if live != nil {
		for _, kind := range []string{"http/routers", "tcp/routers", "udp/routers", "http/services", "tcp/services"} {
			for _, it := range v.items(store.Person{Role: store.Admin}, kind) {
				if it.Status.Level != "bad" && it.Status.Level != "warn" {
					continue
				}
				if strings.HasSuffix(kind, "/services") {
					var down []string
					servers := it.Servers
					if !full(p) {
						servers = places(servers)
					}
					for u, v := range servers {
						if v != "UP" {
							down = append(down, u)
						}
					}
					if len(down) > 0 {
						sort.Strings(down)
						out = append(out, note{it.Status.Level, fmt.Sprintf("%d of %d %s servers down", len(down), len(servers), it.Name), strings.Join(down, ", ") + " is failing its health check.", kind, it.Name})
					}
				} else if len(it.Status.Details) > 0 || it.Status.Text == "Traefik has not loaded this" {
					text := strings.Join(it.Status.Details, " ")
					if text == "" || !full(p) {
						text = it.Status.Text + "."
					}
					out = append(out, note{it.Status.Level, it.Name + " is not working properly", text, kind, it.Name})
				}
			}
		}
	}
	last := ""
	for _, b := range v.breaches {
		key := b.Kind + "/" + b.Route
		if key == last {
			out[len(out)-1].Text += " " + b.Message
			continue
		}
		last = key
		out = append(out, note{"warn", b.Route + " breaks a policy", b.Message, b.Kind, b.Route})
	}
	for _, c := range s.certs(v, p) {
		if c.Until.IsZero() {
			if c.Error != "" {
				out = append(out, note{"bad", "No certificate for " + strings.Join(c.Domains, ", "), c.Error, config.Certificates, c.ID})
			}
			continue
		}
		left := c.Until.Sub(s.Now())
		if left > 14*24*time.Hour && c.Error == "" {
			continue
		}
		when := fmt.Sprintf("expires in %d days", int(left.Hours()/24))
		lvl := "warn"
		if left <= 0 {
			lvl, when = "bad", "has expired"
		}
		out = append(out, note{lvl, fmt.Sprintf("The certificate for %s %s", strings.Join(c.Domains, ", "), when), c.Error, config.Certificates, c.ID})
	}
	return out
}

type restartState struct {
	State string `json:"state"`
	Error string `json:"error,omitempty"`
}

func (s *Server) setRestart(state, why string) {
	s.mu.Lock()
	s.again = restartState{state, why}
	s.mu.Unlock()
}

func (s *Server) restart(w http.ResponseWriter, r *http.Request, p store.Person) {
	if s.RestartSocket == "" {
		problem(w, http.StatusNotImplemented, "Restarting is not set up. The README explains how.")
		return
	}
	ps, err := s.Config.ReadyToRestart(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	if len(ps) > 0 {
		reply(w, http.StatusConflict, &config.Error{Message: "Traefik was not restarted, because it would lose its routes. Fix these files first.", Problems: ps})
		return
	}
	s.mu.Lock()
	busy := s.again.State == "restarting"
	if !busy {
		s.again = restartState{State: "restarting"}
	}
	s.mu.Unlock()
	if !busy {
		slog.Info("restarting Traefik", "by", p.Name)
		go s.doRestart()
	}
	reply(w, http.StatusAccepted, restartState{State: "restarting"})
}

func (s *Server) doRestart() {
	time.Sleep(500 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := restart.Traefik(ctx, s.RestartSocket); err != nil {
		slog.Error("restart failed", "error", err)
		s.setRestart("failed", sentence(err))
		return
	}
	for ctx.Err() == nil {
		if _, err := s.Config.Traefik.State(ctx, 0); err == nil {
			s.setRestart("running", "")
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	s.setRestart("failed", "Traefik was restarted, but its API has not come back. Check its log.")
}

func (s *Server) restartStatus(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reply(w, 200, s.again)
}

func (s *Server) hash(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct{ Password string }
	if !read(w, r, &in) {
		return
	}
	h, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if in.Password == "" || err != nil {
		problem(w, http.StatusUnprocessableEntity, "Use a password of 1 to 72 characters.")
		return
	}
	reply(w, 200, map[string]string{"hash": string(h)})
}
