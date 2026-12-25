package config

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
	"github.com/aaronburt/traefik-manager/internal/yamledit"
)

// Manager holds changes until they are applied, then writes them.
type Manager struct {
	Dir         string // the dynamic configuration folder, as the manager sees it
	TraefikDir  string // the same folder, as Traefik sees it
	DefaultFile string // where new entries go
	Store       *store.Store
	Traefik     *traefik.Client
	ConfirmTime time.Duration
	LandTime    time.Duration // how long to wait for Traefik to pick a change up

	mu    sync.Mutex // held while files or drafts change
	timer *time.Timer
	why   atomic.Value // the last reason Traefik could not be read
}

// Error is a refusal that the person can act on.
type Error struct {
	Message  string    `json:"error"`
	Problems []Problem `json:"problems,omitempty"`
	Conflict bool      `json:"-"`
}

func (e *Error) Error() string { return e.Message }

func refuse(f string, a ...any) error { return &Error{Message: fmt.Sprintf(f, a...)} }

// Live returns Traefik's state, or nil when it can't be reached.
func (m *Manager) Live(ctx context.Context) *traefik.State {
	s, err := m.Traefik.State(ctx, 2*time.Second)
	why := ""
	if err != nil {
		why = err.Error()
	}
	if old, _ := m.why.Swap(why).(string); old != why && why != "" {
		slog.Warn("can't read Traefik's API", "error", why)
	}
	return s
}

func minor(s *traefik.State) int {
	if s == nil {
		return -1
	}
	return s.Minor
}

// Sets returns the files as they are, and as they would be after applying.
func (m *Manager) Sets() (live, draft Set, drafts map[string]store.Draft, err error) {
	if live, err = Load(m.Dir); err != nil {
		return
	}
	drafts = m.Store.Get().Drafts
	draft, err = live.With(drafts)
	if err != nil {
		// A file was broken by hand after the drafts were saved. Show what is
		// there; Changes and Apply report the reason.
		return live, live, drafts, nil
	}
	return
}

var nameOK = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Save checks a change and keeps it until it is applied. A nil value deletes.
func (m *Manager) Save(ctx context.Context, by, kind, name string, value map[string]any, create bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !slices.Contains(Kinds, kind) {
		return refuse("There is no %s section.", kind)
	}
	files, now, drafts, err := m.Sets()
	if err != nil {
		return err
	}
	old, exists := files.Get(kind, name)
	cur, visible := now.Get(kind, name)
	d := store.Draft{Kind: kind, Name: name, File: m.DefaultFile, Value: value, By: by, At: time.Now().UTC()}
	switch {
	case visible && create:
		return &Error{Message: "That name is already used.", Conflict: true}
	case value == nil && !visible:
		return refuse("%s does not exist.", name)
	case value != nil && !visible && !create:
		return refuse("%s does not exist.", name)
	case !exists && kind != Certificates && !nameOK.MatchString(name):
		return refuse("Use letters, numbers, hyphens, dots and underscores for the name.")
	case visible && cur.ReadOnly != "":
		return refuse("%s", cur.ReadOnly)
	}
	if value == nil {
		if u := now.UsedBy(kind, name); len(u) > 0 {
			return &Error{Message: fmt.Sprintf("%s is used by %s. Choose something else there first.", name, strings.Join(u, ", ")), Conflict: true}
		}
	}
	if exists {
		d.File, d.Base = old.File, old.Value
		if p, ok := drafts[old.Key()]; ok {
			d.Base = p.Base // keep noticing edits made by hand since the first draft
		}
	}
	key := kind + "/" + name
	next := map[string]store.Draft{}
	for k, v := range drafts {
		next[k] = v
	}
	if value == nil && !exists || value != nil && exists && yamledit.Same(old.Value, value) {
		delete(next, key) // back to what the file says
	} else {
		next[key] = d
	}
	if value != nil {
		if err := m.check(ctx, files, next, now, key); err != nil {
			return err
		}
	} else if _, err := files.With(next); err != nil {
		return refuse("%s", err)
	}
	return m.Store.Update(func(s *store.Data) error { s.Drafts = next; return nil })
}

// check refuses a draft that Traefik would reject. Problems that were there
// before, or that belong to other entries, don't block it.
func (m *Manager) check(ctx context.Context, files Set, next map[string]store.Draft, before Set, key string) error {
	after, err := files.With(next)
	if err != nil {
		return refuse("%s", err)
	}
	live := m.Live(ctx)
	old := before.FileProblems(minor(live))
	var ps []Problem
	for _, p := range after.FileProblems(minor(live)) {
		if !slices.Contains(old, p) {
			ps = append(ps, p)
		}
	}
	for _, p := range after.Problems(live) {
		if p.Key == key {
			ps = append(ps, p)
		}
	}
	if len(ps) > 0 {
		return &Error{Message: ps[0].Message, Problems: ps}
	}
	return nil
}

// Change is one saved change, ready to review.
type Change struct {
	Kind     string         `json:"kind"`
	Name     string         `json:"name"`
	File     string         `json:"file"`
	Action   string         `json:"action"` // added, edited or deleted
	Before   map[string]any `json:"before"`
	After    map[string]any `json:"after"`
	By       string         `json:"by"`
	At       time.Time      `json:"at"`
	Conflict string         `json:"conflict,omitempty"`
}

// Changes lists what the next apply would do.
func (m *Manager) Changes() ([]Change, error) {
	files, _, drafts, err := m.Sets()
	if err != nil {
		return nil, err
	}
	return changes(files, drafts), nil
}

func changes(files Set, drafts map[string]store.Draft) []Change {
	out := []Change{}
	for _, d := range drafts {
		c := Change{Kind: d.Kind, Name: d.Name, File: d.File, Before: d.Base, After: d.Value, By: d.By, At: d.At, Action: "edited"}
		switch {
		case d.Value == nil:
			c.Action = "deleted"
		case d.Base == nil:
			c.Action = "added"
		}
		now, exists := files.Get(d.Kind, d.Name)
		if exists != (d.Base != nil) || exists && !yamledit.Same(now.Value, d.Base) {
			c.Conflict = fmt.Sprintf("%s was changed in %s after you edited it here. Discard this change, then edit it again.", d.Name, d.File)
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind+"/"+out[i].Name < out[j].Kind+"/"+out[j].Name })
	return out
}

// Discard drops one saved change. Others that rely on it are checked on apply.
func (m *Manager) Discard(kind, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var d store.Draft
	err := m.Store.Update(func(s *store.Data) error {
		var ok bool
		if d, ok = s.Drafts[kind+"/"+name]; !ok {
			return refuse("There is no saved change to %s.", name)
		}
		delete(s.Drafts, kind+"/"+name)
		return nil
	})
	if err == nil && kind == Certificates && d.Base == nil {
		m.removeUnused(d.Value)
	}
	return err
}

// Result says what an apply did.
type Result struct {
	ID        string     `json:"id"`
	Applied   int        `json:"applied"`
	Landed    bool       `json:"landed"` // Traefik reports the new settings
	Problems  []Problem  `json:"problems,omitempty"`
	ConfirmBy *time.Time `json:"confirmBy,omitempty"` // undone at this time unless confirmed
}

// Apply writes every saved change and waits for Traefik to pick it up. self is
// the address that the manager is reached on.
func (m *Manager) Apply(ctx context.Context, by string, self *url.URL) (*Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	files, err := Load(m.Dir)
	if err != nil {
		return nil, err
	}
	data := m.Store.Get()
	if a := data.Applied; a != nil && !a.Deadline.IsZero() {
		return nil, &Error{Message: "The last change is still waiting to be confirmed.", Conflict: true}
	}
	if len(data.Drafts) == 0 {
		return nil, refuse("There is nothing to apply.")
	}
	cs := changes(files, data.Drafts)
	var ps []Problem
	for _, c := range cs {
		if c.Conflict != "" {
			ps = append(ps, Problem{c.Kind + "/" + c.Name, c.File, c.Conflict})
		}
	}
	if len(ps) > 0 {
		return nil, &Error{Message: ps[0].Message, Problems: ps, Conflict: true}
	}
	after, err := files.With(data.Drafts)
	if err != nil {
		return nil, refuse("%s", err)
	}
	live := m.Live(ctx)
	ps = after.FileProblems(minor(live))
	old := files.Problems(live)
	for _, p := range after.Problems(live) {
		if _, mine := data.Drafts[p.Key]; mine || !slices.Contains(old, p) {
			ps = append(ps, p)
		}
	}
	if len(ps) > 0 {
		return nil, &Error{Message: "Nothing was applied, because Traefik would reject it.", Problems: ps}
	}

	id := make([]byte, 8)
	_, _ = rand.Read(id)
	a := &store.Applied{ID: hex.EncodeToString(id), By: by, At: time.Now().UTC(), Before: map[string]string{}, After: map[string]string{}}
	for n, f := range after {
		was := files[n]
		if was != nil && string(was.Content) == string(f.Content) {
			continue
		}
		if was == nil {
			a.Created = append(a.Created, n)
		} else {
			a.Before[n] = string(was.Content)
		}
		a.After[n] = string(f.Content)
	}
	res := &Result{ID: a.ID, Applied: len(cs)}
	if self != nil && touchesSelf(self, files, after, live, data.Drafts) {
		a.Deadline = time.Now().UTC().Add(m.ConfirmTime)
		res.ConfirmBy = &a.Deadline
	}
	// The record goes first, so a crash halfway through can still be undone.
	if err := m.Store.Update(func(s *store.Data) error { s.Applied = a; return nil }); err != nil {
		return nil, err
	}
	if err := m.write(a.After); err != nil {
		if rerr := m.restore(a); rerr != nil {
			return nil, fmt.Errorf("writing failed (%w), and so did putting the files back: %v", err, rerr)
		}
		return nil, fmt.Errorf("nothing was applied: %w", err)
	}
	if err := m.Store.Update(func(s *store.Data) error { s.Drafts = nil; return nil }); err != nil {
		return nil, err
	}
	m.arm(a)
	res.Landed, res.Problems = m.land(ctx, cs, after)
	return res, nil
}

func (m *Manager) write(files map[string]string) error {
	for n, c := range files {
		p, err := filepath.EvalSymlinks(filepath.Join(m.Dir, n))
		mode := os.FileMode(0o644)
		var st os.FileInfo
		if errors.Is(err, os.ErrNotExist) {
			p = filepath.Join(m.Dir, n)
		} else if err != nil {
			return err
		} else if st, err = os.Stat(p); err != nil {
			return err
		} else {
			mode = st.Mode().Perm()
		}
		if err := store.WriteFile(p, []byte(c), mode); err != nil {
			return err
		}
		if st != nil { // keep the owner, where the manager is allowed to
			store.KeepOwner(p, st)
		}
	}
	return nil
}

func (m *Manager) restore(a *store.Applied) error {
	if err := m.write(a.Before); err != nil {
		return err
	}
	for _, n := range a.Created {
		if err := os.Remove(filepath.Join(m.Dir, n)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// land waits until Traefik's API shows the changes.
func (m *Manager) land(ctx context.Context, cs []Change, after Set) (bool, []Problem) {
	end := time.Now().Add(m.LandTime)
	for {
		s, err := m.Traefik.State(ctx, 0)
		if err == nil && m.landed(s, cs) {
			// Traefik fills in the errors a moment after it lists the entries.
			time.Sleep(300 * time.Millisecond)
			if s2, err := m.Traefik.State(ctx, 0); err == nil {
				s = s2
			}
			return true, liveProblems(s, cs, after)
		}
		if time.Now().After(end) || ctx.Err() != nil {
			why := "Traefik has not picked the change up yet. Check its log."
			if err != nil {
				why = "Traefik's API can't be reached, so the change is not confirmed."
			}
			return false, []Problem{{Message: why}}
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func (m *Manager) landed(s *traefik.State, cs []Change) bool {
	for _, c := range cs {
		if c.Kind == Certificates && c.After != nil && s.HasCerts {
			ci, err := m.CertInfo(c.After)
			if err == nil && !slices.ContainsFunc(s.Certificates, func(x traefik.Certificate) bool {
				return strings.EqualFold(strings.ReplaceAll(x.Fingerprint, ":", ""), ci.sum)
			}) {
				return false
			}
		}
		if !slices.Contains(traefik.ItemKinds, c.Kind) {
			continue // the API does not serve these
		}
		items := s.Live(c.Kind, c.Name)
		if c.After == nil {
			if len(items) > 0 {
				return false
			}
			continue
		}
		if len(items) == 0 {
			return false
		}
		for _, it := range items {
			if !contains(it.Raw, c.After, c.Kind == "http/routers" || c.Kind == "tcp/routers") {
				return false
			}
		}
	}
	return true
}

// contains reports whether the API's copy holds what the file says. The API
// leaves out empty values. Entry points and middlewares are skipped on routers,
// because an entry point's own defaults change them.
func contains(have map[string]any, want map[string]any, router bool) bool {
	for k, w := range want {
		if router && (strings.EqualFold(k, "entryPoints") || strings.EqualFold(k, "middlewares")) {
			continue
		}
		h := fold(have, k)
		switch x := w.(type) {
		case map[string]any:
			hm, _ := h.(map[string]any)
			if len(x) > 0 && !contains(hm, x, false) {
				return false
			}
		case []any:
			hl, _ := h.([]any)
			if len(hl) != len(x) {
				return false
			}
			for i := range x {
				if xm, ok := x[i].(map[string]any); ok {
					if hm, _ := hl[i].(map[string]any); !contains(hm, xm, false) {
						return false
					}
				} else if !yamledit.Same(hl[i], x[i]) {
					return false
				}
			}
		default:
			if t := fmt.Sprint(w); h == nil && t != "false" && t != "0" && t != "" && w != nil || h != nil && !loose(h, w) {
				return false
			}
		}
	}
	return true
}

// loose compares two scalars, ignoring that JSON numbers are floats and that
// 60s and 1m0s are the same time.
func loose(a, b any) bool {
	x, y := yamledit.Text(a), yamledit.Text(b)
	if strings.EqualFold(x, y) {
		return true
	}
	secs := func(s string) (time.Duration, error) {
		if s != "" && strings.Trim(s, "0123456789") == "" {
			s += "s"
		}
		return time.ParseDuration(s)
	}
	d1, e1 := secs(x)
	d2, e2 := secs(y)
	return e1 == nil && e2 == nil && d1 == d2
}

func liveProblems(s *traefik.State, cs []Change, after Set) []Problem {
	var out []Problem
	add := func(kind, name string) {
		for _, it := range s.Live(kind, name) {
			for _, e := range it.Errors {
				if p := (Problem{Key: kind + "/" + name, Message: e}); !slices.Contains(out, p) {
					out = append(out, p)
				}
			}
		}
	}
	for _, c := range cs {
		add(c.Kind, c.Name)
		proto, what, _ := strings.Cut(c.Kind, "/")
		if what == "services" || what == "middlewares" {
			for _, u := range after.UsedBy(c.Kind, c.Name) {
				add(proto+"/routers", u)
			}
		}
	}
	return out
}

// touchesSelf reports whether the changes reach the route that serves the
// manager, which could lock everyone out.
func touchesSelf(self *url.URL, before, after Set, live *traefik.State, drafts map[string]store.Draft) bool {
	name := func(s Set) string {
		if hits := traefik.Match(self, s.Candidates(live)); len(hits) > 0 {
			return hits[0].Name
		}
		return ""
	}
	a, b := name(before), name(after)
	if a == "" {
		return false // reached some other way, such as a published port
	}
	if a != b {
		return true
	}
	todo, seen := []Ref{{"http/routers", a}}, map[Ref]bool{}
	for len(todo) > 0 {
		r := todo[0]
		todo = todo[1:]
		r.Name = strings.TrimSuffix(r.Name, "@file")
		if seen[r] {
			continue
		}
		seen[r] = true
		if _, ok := drafts[r.Kind+"/"+r.Name]; ok {
			return true
		}
		for _, s := range []Set{before, after} {
			if e, ok := s.Get(r.Kind, r.Name); ok {
				todo = append(todo, e.Refs()...)
			}
		}
	}
	return false
}

// Candidates lists every web route that could answer a request: the ones in
// the files, and the ones Traefik gets from elsewhere, such as Docker labels.
func (s Set) Candidates(live *traefik.State) []traefik.Candidate {
	var out []traefik.Candidate
	tlsOn := map[string]bool{}
	if live != nil {
		for _, e := range live.EntryPoints {
			tlsOn[e.Name] = e.TLS
		}
	}
	add := func(name string, v map[string]any) {
		c := traefik.Candidate{Name: name, Rule: str(v, "rule"), Syntax: str(v, "ruleSyntax")}
		_, _ = fmt.Sscan(str(v, "priority"), &c.Priority)
		_, c.TLS = v["tls"]
		for _, e := range strs(v, "entryPoints") {
			c.TLS = c.TLS || tlsOn[e]
		}
		out = append(out, c)
	}
	for _, e := range s.Entries("http/routers") {
		add(e.Name, e.Value)
	}
	if live != nil {
		for _, it := range live.Items["http/routers"] {
			if it.Provider != "file" && it.Provider != "internal" {
				add(it.Name, it.Raw)
			}
		}
	}
	return out
}

// Confirm keeps a change that was waiting for confirmation.
func (m *Manager) Confirm(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Store.Update(func(s *store.Data) error {
		if s.Applied == nil || s.Applied.ID != id {
			return refuse("That change was already undone or replaced.")
		}
		s.Applied.Deadline = time.Time{}
		return nil
	})
}

// Undo puts the files back as they were before the last apply.
func (m *Manager) Undo(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.undo(id)
}

func (m *Manager) undo(id string) error {
	a := m.Store.Get().Applied
	if a == nil || a.ID != id {
		return refuse("Only the last change can be undone.")
	}
	for n, want := range a.After {
		b, err := os.ReadFile(filepath.Join(m.Dir, n))
		if err != nil || string(b) != want {
			return &Error{Message: fmt.Sprintf("%s was changed since, so it can't be undone from here.", n), Conflict: true}
		}
	}
	if err := m.restore(a); err != nil {
		return err
	}
	return m.Store.Update(func(s *store.Data) error { s.Applied = nil; return nil })
}

// Resume picks up a confirmation that was running when the manager stopped.
func (m *Manager) Resume() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a := m.Store.Get().Applied; a != nil {
		m.arm(a)
	}
}

func (m *Manager) arm(a *store.Applied) {
	if m.timer != nil {
		m.timer.Stop()
	}
	if a.Deadline.IsZero() {
		return
	}
	m.timer = time.AfterFunc(time.Until(a.Deadline), func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if now := m.Store.Get().Applied; now == nil || now.ID != a.ID || now.Deadline.IsZero() {
			return
		}
		if err := m.undo(a.ID); err != nil {
			slog.Error("could not undo an unconfirmed change", "error", err)
			// Stop asking for a confirmation that can no longer help.
			_ = m.Store.Update(func(s *store.Data) error { s.Applied.Deadline = time.Time{}; return nil })
			return
		}
		slog.Warn("undid a change to the manager's own route, because nobody confirmed it")
	})
}

// ReadyToRestart lists reasons why a restarted Traefik would lose its routes.
func (m *Manager) ReadyToRestart(ctx context.Context) ([]Problem, error) {
	files, err := Load(m.Dir)
	if err != nil {
		return nil, err
	}
	return files.FileProblems(minor(m.Live(ctx))), nil
}

// CertInfo describes an uploaded certificate.
type CertInfo struct {
	Domains   []string  `json:"domains"`
	NotBefore time.Time `json:"notBefore"`
	NotAfter  time.Time `json:"notAfter"`
	Issuer    string    `json:"issuer"`
	sum       string
}

func info(c *x509.Certificate) CertInfo {
	d := c.DNSNames
	if len(d) == 0 && c.Subject.CommonName != "" {
		d = []string{c.Subject.CommonName}
	}
	sum := sha256.Sum256(c.Raw)
	return CertInfo{d, c.NotBefore, c.NotAfter, c.Issuer.CommonName, hex.EncodeToString(sum[:])}
}

// CertInfo reads the certificate that a definition points to.
func (m *Manager) CertInfo(v map[string]any) (CertInfo, error) {
	s := str(v, "certFile")
	b := []byte(s)
	if !strings.Contains(s, "-----BEGIN") {
		p, ok := m.local(s)
		if !ok {
			return CertInfo{}, fmt.Errorf("%s is outside the folder that the manager can read", s)
		}
		var err error
		if b, err = os.ReadFile(p); err != nil {
			return CertInfo{}, fmt.Errorf("%s can't be read", s)
		}
	}
	for {
		var bl *pem.Block
		if bl, b = pem.Decode(b); bl == nil {
			return CertInfo{}, errors.New("this file holds no certificate")
		}
		if bl.Type == "CERTIFICATE" {
			c, err := x509.ParseCertificate(bl.Bytes)
			if err != nil {
				return CertInfo{}, err
			}
			return info(c), nil
		}
	}
}

// local turns a path that Traefik sees into one that the manager sees.
func (m *Manager) local(p string) (string, bool) {
	rel, ok := strings.CutPrefix(path.Clean(p), path.Clean(m.TraefikDir)+"/")
	return filepath.Join(m.Dir, filepath.FromSlash(rel)), ok
}

// Upload stores a certificate and saves a change that makes Traefik use it.
// replace names an uploaded certificate that it takes over from, if any.
func (m *Manager) Upload(ctx context.Context, by string, cert, key []byte, replace string) (string, CertInfo, error) {
	pair, err := tls.X509KeyPair(cert, key)
	if err != nil {
		return "", CertInfo{}, refuse("The certificate and key can't be used together: %s", strings.TrimPrefix(err.Error(), "tls: "))
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return "", CertInfo{}, refuse("The certificate can't be read: %s", err)
	}
	ci := info(leaf)
	if time.Now().After(ci.NotAfter) {
		return "", ci, refuse("This certificate expired on %s.", ci.NotAfter.Format("2 January 2006"))
	}
	// A new name for each upload makes Traefik notice the change, since it
	// watches the YAML files and not the certificates.
	name := "cert"
	if len(ci.Domains) > 0 {
		name = strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ReplaceAll(strings.ToLower(ci.Domains[0]), "*", "wildcard"), "-"), "-")
	}
	sum := sha256.Sum256(append(slices.Clone(cert), key...))
	name += "-" + hex.EncodeToString(sum[:4])
	value := map[string]any{
		"certFile": path.Join(m.TraefikDir, "certs", name+".crt"),
		"keyFile":  path.Join(m.TraefikDir, "certs", name+".key"),
	}
	dir := filepath.Join(m.Dir, "certs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", ci, err
	}
	if err := store.WriteFile(filepath.Join(dir, name+".crt"), cert, 0o644); err != nil {
		return "", ci, err
	}
	if err := store.WriteFile(filepath.Join(dir, name+".key"), key, 0o600); err != nil {
		return "", ci, err
	}
	id := CertID(value)
	if replace == id {
		return id, ci, nil
	}
	if replace != "" {
		if err := m.Save(ctx, by, Certificates, replace, nil, false); err != nil {
			m.removeUnused(value)
			return "", ci, err
		}
	}
	if err := m.Save(ctx, by, Certificates, id, value, true); err != nil {
		if replace != "" {
			_ = m.Discard(Certificates, replace)
		}
		var e *Error
		if !errors.As(err, &e) || !e.Conflict {
			m.removeUnused(value)
		}
		return "", ci, err
	}
	return id, ci, nil
}

// removeUnused deletes the files of an upload that was never applied.
func (m *Manager) removeUnused(v map[string]any) {
	files, draft, _, err := m.Sets()
	if err != nil {
		return
	}
	for _, s := range []Set{files, draft} {
		if _, used := s.Get(Certificates, CertID(v)); used {
			return
		}
	}
	for _, k := range []string{"certFile", "keyFile"} {
		if p, ok := m.local(str(v, k)); ok && filepath.Dir(p) == filepath.Join(m.Dir, "certs") {
			_ = os.Remove(p)
		}
	}
}
