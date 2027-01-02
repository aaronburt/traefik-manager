package config

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
)

func newManager(t *testing.T, files map[string]string) *Manager {
	dir := t.TempDir()
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &Manager{Dir: dir, TraefikDir: "/dyn", DefaultFile: "manager.yml", Store: st, ConfirmTime: time.Minute,
		Traefik: &traefik.Client{Base: "http://127.0.0.1:1", HTTP: http.DefaultClient}}
}

const base = "http:\n  routers:\n    a: {rule: Host(`a`), service: s}\n  services:\n    s:\n      loadBalancer:\n        servers: [{url: http://a}]\n"

func TestSaveRefuses(t *testing.T) {
	m := newManager(t, map[string]string{
		"a.yml":    base,
		"t.yml":    "http:\n  routers:\n    {{ range $i := until 2 }}\n    r{{ $i }}: {}\n    {{ end }}\n",
		"b.toml":   "[http.routers.tom]\nrule = \"Host(`t`)\"\nservice = \"s\"\n",
		"anch.yml": "http:\n  routers:\n    x: {rule: Host(`x`), service: s, tls: &t {certResolver: le}}\n    y: {rule: Host(`y`), service: s, tls: *t}\n",
	})
	router := func(rule string) map[string]any { return map[string]any{"rule": rule, "service": "s"} }
	for _, c := range []struct {
		name   string
		value  map[string]any
		create bool
		want   string
	}{
		{"new", router("Host(`{{ env \"HOME\" }}`)"), true, "template"},
		{"tom", router("Host(`z`)"), false, "TOML"},
		{"x", map[string]any{"rule": "Host(`x`)", "service": "s", "tls": map[string]any{"certResolver": "other"}}, false, "anchor"},
		{"a", router("Host(`z`)"), true, "already used"},
		{"zz", router("Host(`z`)"), false, "does not exist"},
		{"../x", router("Host(`z`)"), true, "for the name"},
		{"new", map[string]any{"rule": "Host(`z`)"}, true, "Choose a service"},
	} {
		err := m.Save(t.Context(), "me", "http/routers", c.name, c.value, c.create)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	if n := len(m.Store.Get().Drafts); n != 0 {
		t.Errorf("%d drafts were kept", n)
	}
	for _, rule := range []string{"Host(`z`)", "Host(`a`)"} {
		if err := m.Save(t.Context(), "me", "http/routers", "a", router(rule), false); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(m.Store.Get().Drafts); n != 0 {
		t.Error("a change back to the original is still pending")
	}
}

func TestDuplicatesAreReported(t *testing.T) {
	m := newManager(t, map[string]string{"a.yml": base, "b.yml": "http:\n  routers:\n    a: {rule: Host(`b`), service: s}\n"})
	s, err := Load(m.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := s.Problems(nil); len(p) != 1 || !strings.Contains(p[0].Message, "ignores both") {
		t.Fatal(p)
	}
}

func TestBrokenFileBlocksApply(t *testing.T) {
	m := newManager(t, map[string]string{"a.yml": base, "bad.yml": "http:\n  routers:\n    q: {rul: x}\n"})
	if err := m.Save(t.Context(), "me", "http/routers", "a", map[string]any{"rule": "Host(`n`)", "service": "s"}, false); err != nil {
		t.Fatal("a broken file elsewhere should not stop someone saving:", err)
	}
	_, err := m.Apply(t.Context(), "me", nil)
	e, ok := err.(*Error)
	if !ok || len(e.Problems) != 1 || e.Problems[0].File != "bad.yml" {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(m.Dir, "a.yml")); string(b) != base {
		t.Fatal("a file changed")
	}
}

func TestUndoRefusesAfterAHandEdit(t *testing.T) {
	m := newManager(t, map[string]string{"a.yml": base})
	if err := m.Save(t.Context(), "me", "http/routers", "a", map[string]any{"rule": "Host(`n`)", "service": "s"}, false); err != nil {
		t.Fatal(err)
	}
	r, err := m.Apply(t.Context(), "me", nil)
	if err != nil || r.Landed {
		t.Fatal(r, err)
	}
	p := filepath.Join(m.Dir, "a.yml")
	b, _ := os.ReadFile(p)
	if err := os.WriteFile(p, append(b, "# mine\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Undo(r.ID, "me"); err == nil {
		t.Fatal("undo overwrote a hand edit")
	}
}

func TestFilesAreReadAgainOnlyWhenTheyChange(t *testing.T) {
	m := newManager(t, map[string]string{"a.yml": base})
	p := filepath.Join(m.Dir, "a.yml")
	old := time.Now().Add(-time.Hour)
	touch := func() {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	rule := func(verify bool) (*File, string) {
		s, err := m.load(verify)
		if err != nil {
			t.Fatal(err)
		}
		e, _ := s.Get("http/routers", "a")
		return s["a.yml"], str(e.Value, "rule")
	}
	write := func(c string) {
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	touch()
	first, _ := rule(false)
	if again, _ := rule(false); again != first {
		t.Error("parsed again without a change")
	}
	if again, _ := rule(true); again != first {
		t.Error("parsed again although the content is the same")
	}
	write(strings.Replace(base, "Host(`a`)", "Host(`b`)", 1))
	touch()
	if _, got := rule(false); got != "Host(`a`)" {
		t.Error("size and time are the same, so the background check should keep the copy:", got)
	}
	if _, got := rule(true); got != "Host(`b`)" {
		t.Error("the check before saving missed the change:", got)
	}
	write(strings.Replace(base, "Host(`a`)", "Host(`cc`)", 1))
	if _, got := rule(false); got != "Host(`cc`)" {
		t.Error("missed a change of size:", got)
	}
	write(strings.Replace(base, "Host(`a`)", "Host(`dd`)", 1))
	if _, got := rule(false); got != "Host(`dd`)" {
		t.Error("missed a change right after a write:", got)
	}
}

func TestEditingALongListIsQuick(t *testing.T) {
	var b strings.Builder
	var ranges []any
	b.WriteString("http:\n  middlewares:\n    block:\n      ipAllowList:\n        sourceRange:\n")
	for i := range 30000 {
		r := fmt.Sprintf("10.%d.%d.0/24", i/256, i%256)
		ranges = append(ranges, r)
		fmt.Fprintf(&b, "          - %s # n%d\n", r, i)
	}
	m := newManager(t, map[string]string{"block.yml": b.String()})
	start := time.Now()
	value := map[string]any{"ipAllowList": map[string]any{"sourceRange": append(ranges, "192.0.2.1/32")}}
	if err := m.Save(t.Context(), "me", "http/middlewares", "block", value, false); err != nil {
		t.Fatal(err)
	}
	_, draft, _, err := m.Sets()
	if err != nil {
		t.Fatal(err)
	}
	if got := string(draft["block.yml"].Content); !strings.Contains(got, "10.0.5.0/24 # n5\n") || !strings.Contains(got, "192.0.2.1/32") {
		t.Error("the list was not kept")
	}
	if d := time.Since(start); d > time.Minute {
		t.Error("took", d)
	}
}
