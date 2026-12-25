package config

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"
	"go.yaml.in/yaml/v4"

	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
	"github.com/aaronburt/traefik-manager/internal/yamledit"
)

const Certificates = "tls/certificates"

var Kinds = []string{
	"http/routers", "http/services", "http/middlewares", "http/serversTransports",
	"tcp/routers", "tcp/services", "tcp/middlewares", "tcp/serversTransports",
	"udp/routers", "udp/services",
	"tls/options", "tls/stores", Certificates,
}

type Entry struct {
	Kind     string         `json:"kind"`
	Name     string         `json:"name"`
	File     string         `json:"file"`
	Value    map[string]any `json:"definition"`
	ReadOnly string         `json:"readOnly,omitempty"`
	memo     *memo
}

type memo struct {
	once sync.Once
	yaml string
}

func (e Entry) YAML() string {
	if e.memo == nil {
		return YAML(e.Value)
	}
	e.memo.once.Do(func() { e.memo.yaml = YAML(e.Value) })
	return e.memo.yaml
}

func (e Entry) Key() string { return e.Kind + "/" + e.Name }

type File struct {
	Name     string
	Content  []byte
	Root     *yaml.Node
	ReadOnly string
	Err      error
	Opaque   bool
	entries  []Entry
	mu       sync.Mutex
	newer    map[int][]string
}

func (f *File) newerSettings(minor int) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out, ok := f.newer[minor]
	if !ok {
		if f.newer == nil {
			f.newer = map[int][]string{}
		}
		out = traefik.NewerSettings(f.Root, minor)
		f.newer[minor] = out
	}
	return out
}

type Set map[string]*File

type Problem struct {
	Key     string `json:"key,omitempty"`
	File    string `json:"file,omitempty"`
	Message string `json:"message"`
}

func parse(name string, content []byte) *File {
	f := &File{Name: name, Content: content}
	if strings.Contains(string(content), "{{") {
		f.ReadOnly, f.Opaque = "This file uses Go templates, so it can only be edited by hand.", true
		return f
	}
	f.Err = traefik.Check(name, string(content))
	var all map[string]any
	if strings.EqualFold(filepath.Ext(name), ".toml") {
		f.ReadOnly = "This is a TOML file. The manager edits YAML files only."
		if err := toml.Unmarshal(content, &all); err != nil {
			f.Opaque = true
			return f
		}
	} else {
		root, err := yamledit.Parse(content)
		if err != nil {
			f.Opaque = true
			if f.Err == nil {
				f.Err = err
			}
			return f
		}
		f.Root = root
		v, _ := yamledit.Value(root)
		all, _ = v.(map[string]any)
	}
	for _, k := range Kinds {
		top, sub, _ := strings.Cut(k, "/")
		sec, _ := fold(all, top).(map[string]any)
		if k == Certificates {
			l, _ := fold(sec, sub).([]any)
			for _, c := range l {
				if m, ok := c.(map[string]any); ok {
					f.entries = append(f.entries, Entry{k, CertID(m), name, m, f.ReadOnly, &memo{}})
				}
			}
			continue
		}
		m, _ := fold(sec, sub).(map[string]any)
		for n, v := range m {
			def, _ := v.(map[string]any)
			if def == nil {
				def = map[string]any{}
			}
			f.entries = append(f.entries, Entry{k, n, name, def, f.ReadOnly, &memo{}})
		}
	}
	return f
}

func fold(m map[string]any, key string) any {
	if v, ok := m[key]; ok {
		return v
	}
	for k, v := range m {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return nil
}

func CertID(v map[string]any) string {
	s := sha256.Sum256([]byte(fmt.Sprint(fold(v, "certFile"))))
	return hex.EncodeToString(s[:6])
}

const settle = 2 * time.Second

type cached struct {
	info os.FileInfo
	read time.Time
	file *File
}

func (c cached) unchanged(st os.FileInfo) bool {
	return os.SameFile(c.info, st) && c.info.Size() == st.Size() && c.info.ModTime().Equal(st.ModTime()) && c.read.Sub(st.ModTime()) > settle
}

func Load(dir string) (Set, error) {
	set, _, err := load(dir, nil, true)
	return set, err
}

func load(dir string, was map[string]cached, verify bool) (Set, map[string]cached, error) {
	set, now := Set{}, map[string]cached{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".yml", ".yaml", ".toml":
		default:
			return nil
		}
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		c, ok := was[rel]
		if !ok || verify || !c.unchanged(st) {
			at := time.Now()
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if !ok || !bytes.Equal(c.file.Content, b) {
				c.file = parse(rel, b)
			}
			c.info, c.read = st, at
		}
		set[rel], now[rel] = c.file, c
		return nil
	})
	return set, now, err
}

func (s Set) names() []string {
	n := make([]string, 0, len(s))
	for k := range s {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

func (s Set) Entries(kind string) []Entry {
	var out []Entry
	for _, n := range s.names() {
		for _, e := range s[n].entries {
			if kind == "" || e.Kind == kind {
				out = append(out, e)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Entry) int { return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name)) })
	return out
}

func (s Set) Get(kind, name string) (Entry, bool) {
	for _, n := range s.names() {
		for _, e := range s[n].entries {
			if (kind == "" || e.Kind == kind) && e.Name == name {
				return e, true
			}
		}
	}
	return Entry{}, false
}

type applied struct {
	base *File
	key  string
	out  *File
}

func (s Set) With(drafts map[string]store.Draft) (Set, error) {
	return s.with(drafts, nil)
}

func (s Set) with(drafts map[string]store.Draft, done map[string]applied) (Set, error) {
	byFile := map[string][]store.Draft{}
	for _, d := range drafts {
		byFile[d.File] = append(byFile[d.File], d)
	}
	out := Set{}
	for n, f := range s {
		out[n] = f
	}
	for name, ds := range byFile {
		sort.Slice(ds, func(i, j int) bool { return ds[i].Kind+"/"+ds[i].Name < ds[j].Kind+"/"+ds[j].Name })
		key := ""
		if done != nil {
			k, err := json.Marshal(ds)
			if err != nil {
				return nil, err
			}
			key = string(k)
			if a, ok := done[name]; ok && a.base == s[name] && a.key == key {
				out[name] = a.out
				continue
			}
		}
		var src []byte
		root := yamledit.NewMap()
		if f := s[name]; f != nil {
			if f.ReadOnly != "" {
				return nil, errors.New(f.ReadOnly)
			}
			if f.Opaque {
				return nil, fmt.Errorf("%s can't be read: %w", name, f.Err)
			}
			src = f.Content
			if f.Root != nil {
				root = yamledit.Clone(f.Root)
			}
		}
		for _, d := range ds {
			if err := put(root, d); err != nil {
				return nil, fmt.Errorf("%s: %w", d.Name, err)
			}
		}
		b, err := yamledit.Apply(src, root)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if strings.Contains(string(b), "{{") {
			return nil, errors.New("remove the {{, because Traefik would run it as a template")
		}
		out[name] = parse(name, b)
		if done != nil {
			done[name] = applied{s[name], key, out[name]}
		}
	}
	return out, nil
}

func put(root *yaml.Node, d store.Draft) error {
	top, sub, _ := strings.Cut(d.Kind, "/")
	sec, err := section(root, top, yaml.MappingNode, d.Value != nil)
	if err != nil || sec == nil {
		return err
	}
	kind := yaml.Kind(yaml.MappingNode)
	if d.Kind == Certificates {
		kind = yaml.SequenceNode
	}
	list, err := section(sec, sub, kind, d.Value != nil)
	if err != nil || list == nil {
		return err
	}
	var node *yaml.Node
	if d.Value != nil {
		if node, err = ordered(d.Value); err != nil {
			return err
		}
	}
	if d.Kind == Certificates {
		at := slices.IndexFunc(list.Content, func(n *yaml.Node) bool {
			v, _ := yamledit.Value(n)
			m, _ := v.(map[string]any)
			return m != nil && CertID(m) == d.Name
		})
		switch {
		case at < 0 && node != nil:
			list.Content = append(list.Content, node)
		case at >= 0 && node != nil:
			list.Content[at] = node
		case at >= 0:
			list.Content = slices.Delete(list.Content, at, at+1)
		}
	} else if node != nil {
		yamledit.Put(list, d.Name, node)
	} else if i := yamledit.Find(list, d.Name, false); i >= 0 {
		yamledit.Remove(list, i)
	}
	if len(list.Content) == 0 {
		yamledit.Remove(sec, yamledit.Find(sec, sub, true))
	}
	if len(sec.Content) == 0 {
		yamledit.Remove(root, yamledit.Find(root, top, true))
	}
	return nil
}

func section(m *yaml.Node, key string, kind yaml.Kind, create bool) (*yaml.Node, error) {
	i := yamledit.Find(m, key, true)
	if i >= 0 && m.Content[i].Kind == kind {
		return m.Content[i], nil
	}
	if i >= 0 && m.Content[i].Kind != yaml.ScalarNode {
		return nil, fmt.Errorf("the %q section uses a YAML alias or an unexpected layout, so it can only be edited by hand", key)
	}
	if !create {
		return nil, nil
	}
	n := &yaml.Node{Kind: kind}
	if i >= 0 {
		m.Content[i] = n
	} else {
		yamledit.Put(m, key, n)
	}
	return n, nil
}

var order = []string{"rule", "entryPoints", "middlewares", "service", "priority", "tls", "certResolver", "options", "domains", "main", "sans",
	"certFile", "keyFile", "loadBalancer", "strategy", "servers", "url", "address", "healthCheck", "path", "interval", "timeout", "sticky", "name", "weight"}

func ordered(v any) (*yaml.Node, error) {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		rank := func(k string) int {
			if i := slices.Index(order, k); i >= 0 {
				return i
			}
			return len(order)
		}
		sort.Slice(keys, func(i, j int) bool {
			if a, b := rank(keys[i]), rank(keys[j]); a != b {
				return a < b
			}
			return keys[i] < keys[j]
		})
		m := yamledit.NewMap()
		for _, k := range keys {
			n, err := ordered(x[k])
			if err != nil {
				return nil, err
			}
			yamledit.Put(m, k, n)
		}
		if len(keys) == 0 {
			m.Style = yaml.FlowStyle
		}
		return m, nil
	case []any:
		l := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, c := range x {
			n, err := ordered(c)
			if err != nil {
				return nil, err
			}
			l.Content = append(l.Content, n)
		}
		if len(x) == 0 {
			l.Style = yaml.FlowStyle
		}
		return l, nil
	case float64:
		if x == float64(int64(x)) {
			return yamledit.Node(int64(x))
		}
	}
	return yamledit.Node(v)
}

func YAML(v map[string]any) string {
	n, err := ordered(v)
	if err != nil {
		return ""
	}
	b, err := yamledit.Apply(nil, n)
	if err != nil {
		return ""
	}
	return string(b)
}
