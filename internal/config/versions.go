package config

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/versions"
	"github.com/aaronburt/traefik-manager/internal/yamledit"
)

const (
	WholeFile = "file"
	MainFile  = "main"

	dynamic    = "dynamic/"
	lookEvery  = time.Minute
	quietFor   = 20 * time.Second
	mostInItem = 100
)

type Diff struct {
	Change
	Old, New string
}

type side struct {
	files map[string]string
	data  map[string][]byte
	repo  *versions.Repo
	seen  map[string]*File
}

func (s side) read(p string) ([]byte, error) {
	if b, ok := s.data[p]; ok {
		return b, nil
	}
	return s.repo.Read(s.files[p])
}

func (s side) parsed(p string) (*File, error) {
	h, ok := s.files[p]
	if !ok {
		return nil, nil
	}
	n := filepath.FromSlash(strings.TrimPrefix(p, dynamic))
	if f := s.seen[n+"\n"+h]; f != nil {
		return f, nil
	}
	b, err := s.read(p)
	if err != nil {
		return nil, err
	}
	f := parse(n, b)
	s.seen[n+"\n"+h] = f
	return f, nil
}

func (s side) paths() []string {
	out := make([]string, 0, len(s.files))
	for p := range s.files {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

func (s side) mainFile() string {
	for _, p := range s.paths() {
		if !strings.HasPrefix(p, dynamic) {
			return p
		}
	}
	return ""
}

func (m *Manager) asSide(files Set) side {
	s := side{files: map[string]string{}, data: map[string][]byte{}, seen: map[string]*File{}}
	add := func(p string, b []byte) { s.files[p], s.data[p] = versions.Hash(b), b }
	for n, f := range files {
		p := dynamic + filepath.ToSlash(n)
		add(p, f.Content)
		s.seen[n+"\n"+s.files[p]] = f
	}
	if m.StaticFile != "" {
		if b, err := os.ReadFile(m.StaticFile); err == nil {
			add(filepath.Base(m.StaticFile), b)
		} else {
			slog.Warn("could not read Traefik's main config file", "error", err)
		}
	}
	return s
}

func (m *Manager) pastSide(id string, seen map[string]*File) (side, error) {
	files := map[string]string{}
	var err error
	if id != "" {
		files, err = m.Versions.Files(id)
	}
	return side{files: files, repo: m.Versions, seen: seen}, err
}

func between(a, b side) ([]Diff, error) {
	before, after, whole := Set{}, Set{}, map[string]bool{}
	var out []Diff
	paths := append(a.paths(), b.paths()...)
	slices.Sort(paths)
	for _, p := range slices.Compact(paths) {
		if a.files[p] == b.files[p] {
			continue
		}
		n, inside := strings.CutPrefix(p, dynamic)
		n = filepath.FromSlash(n)
		if !inside {
			whole[p] = true
			continue
		}
		x, err := a.parsed(p)
		if err != nil {
			return nil, err
		}
		y, err := b.parsed(p)
		if err != nil {
			return nil, err
		}
		whole[p] = true
		if x != nil && x.Opaque || y != nil && y.Opaque {
			continue
		}
		if x != nil {
			before[n] = x
		}
		if y != nil {
			after[n] = y
		}
	}
	old, now := map[string]Entry{}, map[string]Entry{}
	for _, e := range before.Entries("") {
		old[e.Key()] = e
	}
	for _, e := range after.Entries("") {
		now[e.Key()] = e
	}
	said := func(e Entry) { delete(whole, dynamic+filepath.ToSlash(e.File)) }
	for k, x := range old {
		y, kept := now[k]
		if kept && yamledit.Same(x.Value, y.Value) {
			continue
		}
		d := Diff{Change: Change{Kind: x.Kind, Name: x.Name, File: x.File, Action: "deleted", Before: x.Value}}
		if kept {
			d.Action, d.File, d.After = "edited", y.File, y.Value
			said(y)
		}
		said(x)
		out = append(out, d)
	}
	for k, y := range now {
		if _, ok := old[k]; !ok {
			out = append(out, Diff{Change: Change{Kind: y.Kind, Name: y.Name, File: y.File, Action: "added", After: y.Value}})
			said(y)
		}
	}
	for p := range whole {
		name, inside := strings.CutPrefix(p, dynamic)
		d := Diff{Change: Change{Kind: WholeFile, Name: name, File: filepath.FromSlash(name), Action: "edited"}}
		if !inside {
			d.Kind = MainFile
		}
		for _, x := range []struct {
			from    side
			to      *string
			without string
		}{{a, &d.Old, "added"}, {b, &d.New, "deleted"}} {
			if _, ok := x.from.files[p]; !ok {
				d.Action = x.without
				continue
			}
			c, err := x.from.read(p)
			if err != nil {
				return nil, err
			}
			*x.to = string(c)
		}
		out = append(out, d)
	}
	rank := func(kind string) int {
		if i := slices.Index(Kinds, kind); i >= 0 {
			return i
		}
		if kind == WholeFile {
			return len(Kinds)
		}
		return len(Kinds) + 1
	}
	slices.SortFunc(out, func(x, y Diff) int {
		return cmp.Or(cmp.Compare(rank(x.Kind), rank(y.Kind)), cmp.Compare(x.Name, y.Name))
	})
	return out, nil
}

func (m *Manager) record(how, by string, of time.Time) {
	why := ""
	if err := m.addVersion(how, by, of); err != nil {
		why = "The newest changes could not be saved as a version."
		slog.Error("could not save a version", "error", err)
	}
	m.lost.Store(why)
}

func (m *Manager) addVersion(how, by string, of time.Time) error {
	keep := m.Store.Get().Versions
	if m.Versions == nil || keep.Off {
		return nil
	}
	files, err := m.load(true)
	if err != nil {
		return err
	}
	list, err := m.Versions.List()
	if err != nil {
		return err
	}
	now, seen := m.asSide(files), map[string]*File{}
	head := ""
	if len(list) > 0 {
		head = list[0].ID
	}
	old, err := m.pastSide(head, seen)
	if err != nil {
		return err
	}
	carried := map[string]string{}
	carry := func(p string) {
		delete(now.files, p)
		delete(now.data, p)
		if h, ok := old.files[p]; ok {
			carried[p] = h
		}
	}
	for _, p := range keep.Left {
		carry(p)
	}
	if p := old.mainFile(); p != "" && now.mainFile() == "" {
		carry(p)
	}
	next := side{files: map[string]string{}, data: now.data, repo: m.Versions, seen: now.seen}
	for _, from := range []map[string]string{now.files, carried} {
		for p, h := range from {
			next.files[p] = h
		}
	}
	v := versions.Version{At: time.Now(), By: by, How: how, Of: of, Left: keep.Left}
	if head == "" {
		v.How, v.By, v.Of = versions.First, "", time.Time{}
	} else {
		cs, err := between(old, next)
		if err != nil {
			return err
		}
		if len(cs) == 0 {
			return nil
		}
		for _, c := range cs {
			v.Items = append(v.Items, versions.Item{Kind: c.Kind, Name: c.Name, Label: m.Label(c.Change), File: c.File, Action: c.Action})
		}
	}
	_, err = m.Versions.Add(now.data, carried, v)
	return err
}

func (m *Manager) Label(c Change) string {
	if c.Kind != Certificates {
		return ""
	}
	v := c.After
	if v == nil {
		v = c.Before
	}
	if i, err := m.CertInfo(v); err == nil && len(i.Domains) > 0 {
		return i.Domains[0]
	}
	if f := str(v, "certFile"); !strings.Contains(f, "-----BEGIN") {
		return path.Base(f)
	}
	return ""
}

func (m *Manager) Watch(ctx context.Context) {
	t := time.NewTicker(lookEvery)
	defer t.Stop()
	for {
		m.look()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (m *Manager) look() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Versions == nil || m.Store.Get().Versions.Off {
		return
	}
	if list, err := m.Versions.List(); err == nil && len(list) > 0 && !m.quiet() {
		return
	}
	m.record(versions.File, "", time.Time{})
	if err := m.Versions.Tidy(); err != nil {
		slog.Warn("could not pack the versions", "error", err)
	}
}

func (m *Manager) quiet() bool {
	if _, err := m.load(true); err != nil {
		return true
	}
	at := []time.Time{}
	m.read.Lock()
	for _, c := range m.files {
		at = append(at, c.info.ModTime())
	}
	m.read.Unlock()
	for _, p := range []string{m.Dir, m.StaticFile} {
		if st, err := os.Stat(p); err == nil {
			at = append(at, st.ModTime())
		}
	}
	return !slices.ContainsFunc(at, func(t time.Time) bool { d := time.Since(t); return d >= 0 && d < quietFor })
}

func (m *Manager) EditMain(by, how string, write func() error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.record(versions.File, "", time.Time{})
	err := write()
	m.record(how, by, time.Time{})
	return err
}

func (m *Manager) VersionList() (list []versions.Version, live string, why string, err error) {
	if m.Versions == nil {
		return []versions.Version{}, "", "", nil
	}
	if list, err = m.Versions.List(); err != nil {
		slog.Error("could not read the versions", "error", err)
		return []versions.Version{}, "", "The saved versions can't be read. Deleting them all starts again.", nil
	}
	why, _ = m.lost.Load().(string)
	if len(list) == 0 {
		return []versions.Version{}, "", why, nil
	}
	same, err := m.sameAs(list[0].ID)
	if same {
		live = list[0].ID
	}
	return list, live, why, err
}

func (m *Manager) sameAs(id string) (bool, error) {
	files, err := m.load(false)
	if err != nil {
		return false, err
	}
	now := m.asSide(files)
	then, err := m.pastSide(id, now.seen)
	if err != nil {
		return false, err
	}
	left := m.Store.Get().Versions.Left
	for _, p := range append(now.paths(), then.paths()...) {
		if !slices.Contains(left, p) && now.files[p] != then.files[p] && (strings.HasPrefix(p, dynamic) || now.files[p] != "") {
			return false, nil
		}
	}
	return true, nil
}

func (m *Manager) findVersion(id string) (v, parent versions.Version, err error) {
	if m.Versions == nil {
		return v, parent, &Error{Message: "This version is no longer kept.", Conflict: true}
	}
	if v, parent, err = m.Versions.Get(id); errors.Is(err, versions.ErrGone) {
		err = &Error{Message: "This version is no longer kept.", Conflict: true}
	}
	return v, parent, err
}

func (m *Manager) Version(id string) (versions.Version, []Diff, error) {
	v, parent, err := m.findVersion(id)
	if err != nil || v.How == versions.First {
		return v, []Diff{}, err
	}
	seen := map[string]*File{}
	a, err := m.pastSide(parent.ID, seen)
	if err != nil {
		return v, nil, err
	}
	b, err := m.pastSide(v.ID, seen)
	if err != nil {
		return v, nil, err
	}
	ds, err := between(a, b)
	return v, ds, err
}

type RestorePlan struct {
	Version versions.Version
	Diffs   []Diff
	Main    bool
	Kept    []string
	files   Set
	after   Set
}

func (m *Manager) PlanRestore(id string) (*RestorePlan, error) {
	v, _, err := m.findVersion(id)
	if err != nil {
		return nil, err
	}
	files, err := m.load(true)
	if err != nil {
		return nil, err
	}
	now := m.asSide(files)
	then, err := m.pastSide(id, now.seen)
	if err != nil {
		return nil, err
	}
	p := &RestorePlan{Version: v, files: files, after: Set{}}
	left := m.Store.Get().Versions.Left
	target := side{files: map[string]string{}, repo: m.Versions, data: now.data, seen: now.seen}
	all := append(now.paths(), then.paths()...)
	slices.Sort(all)
	for _, x := range slices.Compact(all) {
		name, inside := strings.CutPrefix(x, dynamic)
		n := filepath.FromSlash(name)
		if !inside {
			p.Main = p.Main || now.files[x] != "" && then.files[x] != "" && now.files[x] != then.files[x]
			continue
		}
		if slices.Contains(left, x) || slices.Contains(v.Left, x) {
			if files[n] != nil {
				p.after[n], target.files[x] = files[n], now.files[x]
			}
			if now.files[x] != then.files[x] {
				p.Kept = append(p.Kept, name)
			}
			continue
		}
		if then.files[x] == "" {
			continue
		}
		if !filepath.IsLocal(n) {
			return nil, fmt.Errorf("version %s holds the file name %q", id, n)
		}
		f, err := then.parsed(x)
		if err != nil {
			return nil, err
		}
		p.after[n], target.files[x] = f, then.files[x]
	}
	now.files = withoutMain(now.files)
	p.Diffs, err = between(now, target)
	return p, err
}

func withoutMain(files map[string]string) map[string]string {
	out := map[string]string{}
	for p, h := range files {
		if strings.HasPrefix(p, dynamic) {
			out[p] = h
		}
	}
	return out
}

func (m *Manager) lostCertificate(v map[string]any) string {
	for _, k := range []string{"certFile", "keyFile"} {
		s := str(v, k)
		if p, ok := m.local(s); ok && !strings.Contains(s, "-----BEGIN") {
			if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
				return s
			}
		}
	}
	return ""
}

func (m *Manager) Restore(ctx context.Context, by, id string, self *url.URL) (*Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a := m.Store.Get().Applied; a != nil && !a.Deadline.IsZero() {
		return nil, &Error{Message: "The last change is still waiting to be confirmed.", Conflict: true}
	}
	p, err := m.PlanRestore(id)
	if err != nil {
		return nil, err
	}
	if len(p.Diffs) == 0 {
		return nil, refuse("This version is the same as what is live.")
	}
	e := edit{by: by, how: versions.Restore, of: p.Version.At, files: p.files, after: p.after}
	var ps []Problem
	for _, d := range p.Diffs {
		e.changes = append(e.changes, d.Change)
		for _, f := range []*File{p.files[d.File], p.after[d.File]} {
			e.blind = e.blind || d.Kind == WholeFile && f != nil && f.Opaque
		}
		if d.Kind == Certificates && d.After != nil {
			if f := m.lostCertificate(d.After); f != "" {
				ps = append(ps, Problem{d.Kind + "/" + d.Name, d.File, fmt.Sprintf("%s no longer exists, so this version can't be restored.", f)})
			}
		}
	}
	if len(ps) > 0 {
		return nil, &Error{Message: "Nothing was applied, because a certificate file is missing.", Problems: ps}
	}
	return m.put(ctx, self, e)
}

func find(s side, kind, name, hint string) (Entry, bool, error) {
	paths := s.paths()
	if h := dynamic + filepath.ToSlash(hint); slices.Contains(paths, h) {
		paths = append([]string{h}, paths...)
	}
	for _, p := range paths {
		if !strings.HasPrefix(p, dynamic) {
			continue
		}
		f, err := s.parsed(p)
		if err != nil {
			return Entry{}, false, err
		}
		if e, ok := (Set{f.Name: f}).Get(kind, name); ok {
			return e, true, nil
		}
	}
	return Entry{}, false, nil
}

func (m *Manager) PutBack(ctx context.Context, by, id, kind, name string, before bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, parent, err := m.findVersion(id)
	if err != nil {
		return err
	}
	if before {
		v = parent
	}
	s, err := m.pastSide(v.ID, map[string]*File{})
	if err != nil {
		return err
	}
	was, ok, err := find(s, kind, name, "")
	if err != nil {
		return err
	}
	_, now, _, err := m.sets(true)
	if err != nil {
		return err
	}
	cur, exists := now.Get(kind, name)
	switch {
	case ok == exists && (!ok || yamledit.Same(cur.Value, was.Value)):
		return refuse("%s %s is already like that.", noun(kind), name)
	case !ok:
		if u := now.UsedBy(kind, name); len(u) > 0 {
			return &Error{Message: fmt.Sprintf("%s %s is used by %s. Undo that first.", noun(kind), name, strings.Join(u, ", ")), Conflict: true}
		}
		return m.save(ctx, by, kind, name, nil, false, "")
	}
	if kind == Certificates {
		if f := m.lostCertificate(was.Value); f != "" {
			return refuse("%s no longer exists, so this certificate can't come back.", f)
		}
	}
	return m.save(ctx, by, kind, name, was.Value, !exists, was.File)
}

func (m *Manager) Differs(d Diff, draft Set) bool {
	if d.Kind == WholeFile || d.Kind == MainFile {
		return false
	}
	now, ok := draft.Get(d.Kind, d.Name)
	if ok && now.ReadOnly != "" {
		return false
	}
	return ok != (d.Before != nil) || ok && !yamledit.Same(now.Value, d.Before)
}

type ItemVersion struct {
	versions.Version
	Diff
	Live bool
}

func (m *Manager) ItemVersions(kind, name string) ([]ItemVersion, error) {
	out := []ItemVersion{}
	if m.Versions == nil {
		return out, nil
	}
	list, err := m.Versions.List()
	if err != nil {
		return out, err
	}
	seen := map[string]*File{}
	at := func(v versions.Version, file string) (Entry, error) {
		s, err := m.pastSide(v.ID, seen)
		if err != nil {
			return Entry{}, err
		}
		e, _, err := find(s, kind, name, file)
		return e, err
	}
	for i, v := range list {
		j := slices.IndexFunc(v.Items, func(x versions.Item) bool { return x.Kind == kind && x.Name == name })
		if j < 0 && v.How != versions.First || len(out) >= mostInItem {
			continue
		}
		x := ItemVersion{Version: v, Diff: Diff{Change: Change{Kind: kind, Name: name}}}
		file := ""
		if j >= 0 {
			file, x.Action = v.Items[j].File, v.Items[j].Action
		}
		if x.Action != "deleted" {
			e, err := at(v, file)
			if err != nil {
				return out, err
			}
			if x.After = e.Value; x.After == nil {
				continue
			}
		}
		if x.Action != "added" && i+1 < len(list) {
			e, err := at(list[i+1], file)
			if err != nil {
				return out, err
			}
			x.Before = e.Value
		}
		out = append(out, x)
	}
	if len(out) > 0 && out[0].After != nil {
		files, err := m.load(false)
		if err != nil {
			return out, err
		}
		now, ok := files.Get(kind, name)
		out[0].Live = ok && yamledit.Same(now.Value, out[0].After)
	}
	return out, nil
}

type VersionFile struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size int    `json:"size"`
	On   bool   `json:"on"`
}

type VersionSettings struct {
	On    bool          `json:"on"`
	Path  string        `json:"path"`
	Files []VersionFile `json:"files"`
	Count int           `json:"count"`
}

func (m *Manager) VersionSettings() (VersionSettings, error) {
	out := VersionSettings{Files: []VersionFile{}}
	if m.Versions == nil {
		return out, nil
	}
	keep := m.Store.Get().Versions
	out.On, out.Path = !keep.Off, m.Versions.Path
	files, err := m.load(false)
	if err != nil {
		return out, err
	}
	now := m.asSide(files)
	for _, p := range now.paths() {
		out.Files = append(out.Files, VersionFile{p, strings.TrimPrefix(p, dynamic), len(now.data[p]), !slices.Contains(keep.Left, p)})
	}
	if list, err := m.Versions.List(); err == nil {
		out.Count = len(list)
	}
	return out, nil
}

func (m *Manager) KeepVersions(by string, on bool, left []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Versions == nil {
		return refuse("Versions are not set up.")
	}
	files, err := m.load(false)
	if err != nil {
		return err
	}
	now, was := m.asSide(files), m.Store.Get().Versions.Left
	slices.Sort(left)
	left = slices.Compact(left)
	for _, p := range left {
		if _, ok := now.files[p]; !ok && !slices.Contains(was, p) {
			return refuse("There is no file %s.", strings.TrimPrefix(p, dynamic))
		}
	}
	m.record(versions.File, "", time.Time{})
	if err := m.Store.Update(func(d *store.Data) error { d.Versions = store.Versions{Off: !on, Left: left}; return nil }); err != nil {
		return err
	}
	m.record(versions.On, by, time.Time{})
	return nil
}

func (m *Manager) ClearVersions() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Versions == nil {
		return nil
	}
	if err := m.Versions.Clear(); err != nil {
		return err
	}
	m.record(versions.First, "", time.Time{})
	return nil
}
