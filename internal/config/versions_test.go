package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/versions"
)

const commented = "# kept by hand\nhttp:\n  routers:\n    a: {rule: Host(`a`), service: s} # the a route\n  services:\n    s:\n      loadBalancer:\n        servers: [{url: http://a}]\n"

func newVersions(t *testing.T, files map[string]string) *Manager {
	m := newManager(t, files)
	m.Versions = &versions.Repo{Path: filepath.Join(t.TempDir(), "versions.git")}
	m.StaticFile = filepath.Join(t.TempDir(), "traefik.yml")
	m.put0(t, m.StaticFile, "api: {}\n")
	return m
}

func (m *Manager) put0(t *testing.T, path, content string) {
	t.Helper()
	if !filepath.IsAbs(path) {
		path = filepath.Join(m.Dir, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (m *Manager) tell(t *testing.T) string {
	t.Helper()
	list, live, why, err := m.VersionList()
	if err != nil || why != "" {
		t.Fatal(why, err)
	}
	var out []string
	for _, v := range list {
		var is []string
		for _, i := range v.Items {
			is = append(is, fmt.Sprintf("%s %s %s", i.Kind, i.Name, i.Action))
		}
		now := ""
		if v.ID == live {
			now = "*"
		}
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s%s[%s] %s", now, v.How, v.By, strings.Join(is, ", "))))
	}
	return strings.Join(out, "\n")
}

func expect(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func rule(host string) map[string]any {
	return map[string]any{"rule": "Host(`" + host + "`)", "service": "s"}
}

func (m *Manager) change(t *testing.T, name string, v map[string]any, create bool) *Result {
	t.Helper()
	if err := m.Save(t.Context(), "Sam", "http/routers", name, v, create); err != nil {
		t.Fatal(err)
	}
	r, err := m.Apply(t.Context(), "Sam", nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (m *Manager) at(t *testing.T, i int) string {
	t.Helper()
	list, err := m.Versions.List()
	if err != nil {
		t.Fatal(err)
	}
	return list[i].ID
}

func (m *Manager) file(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(m.Dir, name))
	if os.IsNotExist(err) {
		return "gone"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestVersionsFollowTheFiles(t *testing.T) {
	m := newVersions(t, map[string]string{"a.yml": commented})
	m.put0(t, "certs/x.key", "secret")
	r := m.change(t, "b", rule("b"), true)
	m.put0(t, "a.yml", strings.Replace(commented, "http://a", "http://b", 1))
	m.change(t, "a", rule("c"), false)
	if err := m.Undo(r.ID, "Sam"); err == nil {
		t.Fatal("an older apply was undone")
	}
	if err := m.Undo(m.Store.Get().Applied.ID, "Kim"); err != nil {
		t.Fatal(err)
	}
	if err := m.EditMain("Sam", versions.Main, func() error { return os.WriteFile(m.StaticFile, []byte("api: {}\nping: {}\n"), 0o644) }); err != nil {
		t.Fatal(err)
	}
	m.put0(t, "a.yml", "# only a note\n"+m.file(t, "a.yml"))
	old := time.Now().Add(-time.Minute)
	m.look()
	for _, p := range []string{filepath.Join(m.Dir, "a.yml"), filepath.Join(m.Dir, "manager.yml"), m.StaticFile, m.Dir} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	m.look()
	m.look()
	expect(t, m.tell(t), strings.TrimSpace(`
*file[] file a.yml edited
main[Sam] main traefik.yml edited
undo[Kim] http/routers a edited
apply[Sam] http/routers a edited
file[] http/services s edited
apply[Sam] http/routers b added
first[]`))
	files, err := m.Versions.Files(m.at(t, 0))
	if err != nil {
		t.Fatal(err)
	}
	for p := range files {
		if strings.Contains(p, "certs") {
			t.Fatal("a private key was saved:", p)
		}
	}
	_, ds, err := m.Version(m.at(t, 1))
	if err != nil || len(ds) != 1 || ds[0].Kind != MainFile || ds[0].Old != "api: {}\n" || ds[0].New != "api: {}\nping: {}\n" {
		t.Fatalf("%+v %v", ds, err)
	}
}

func TestUnconfirmedChangeMakesAVersion(t *testing.T) {
	m := newVersions(t, map[string]string{"a.yml": commented})
	m.ConfirmTime = 50 * time.Millisecond
	self, _ := url.Parse("http://a/")
	if err := m.Save(t.Context(), "Sam", "http/routers", "a", rule("z"), false); err != nil {
		t.Fatal(err)
	}
	if r, err := m.Apply(t.Context(), "Sam", self); err != nil || r.ConfirmBy == nil {
		t.Fatal(r, err)
	}
	for range 100 {
		if m.Store.Get().Applied == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	expect(t, m.tell(t), "*expired[Sam] http/routers a edited\napply[Sam] http/routers a edited\nfirst[]")
	expect(t, m.file(t, "a.yml"), commented)
}

func TestUnconfirmedRestoreIsUndone(t *testing.T) {
	m := newVersions(t, map[string]string{"a.yml": commented, "b.yml": "http:\n  routers:\n    b: {rule: Host(`b`), service: s}\n"})
	m.record(versions.First, "", time.Time{})
	m.ConfirmTime = 50 * time.Millisecond
	now := strings.Replace(commented, "Host(`a`)", "Host(`a`) && Path(`/x`)", 1)
	m.put0(t, "a.yml", now)
	m.put0(t, "c.yml", "http:\n  routers:\n    c: {rule: Host(`c`), service: s}\n")
	if err := os.Remove(filepath.Join(m.Dir, "b.yml")); err != nil {
		t.Fatal(err)
	}
	m.record(versions.File, "", time.Time{})
	self, _ := url.Parse("http://a/x")
	r, err := m.Restore(t.Context(), "Sam", m.at(t, 1), self)
	if err != nil || r.ConfirmBy == nil {
		t.Fatal(r, err)
	}
	for range 100 {
		if m.Store.Get().Applied == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	expect(t, m.file(t, "a.yml"), now)
	expect(t, m.file(t, "b.yml"), "gone")
	if m.file(t, "c.yml") == "gone" {
		t.Fatal("c.yml did not come back")
	}
	if got := m.tell(t); !strings.HasPrefix(got, "*expired[Sam] ") {
		t.Fatal(got)
	}
}

func TestRestoreBringsBackWholeFiles(t *testing.T) {
	m := newVersions(t, map[string]string{"a.yml": commented, "t.yml": "http:\n  routers:\n    {{ range $i := until 2 }}\n    r{{ $i }}: {rule: Host(`r{{ $i }}`), service: s}\n    {{ end }}\n"})
	m.put0(t, "deep/er/b.yml", "http:\n  routers:\n    deep: {rule: Host(`deep`), service: s}\n")
	m.change(t, "new", rule("new"), true)
	first := m.at(t, 1)
	want := map[string]string{"a.yml": m.file(t, "a.yml"), "t.yml": m.file(t, "t.yml"), "deep/er/b.yml": m.file(t, "deep/er/b.yml"), "manager.yml": "gone", "late.yml": "gone"}
	if err := os.RemoveAll(filepath.Join(m.Dir, "deep")); err != nil {
		t.Fatal(err)
	}
	m.put0(t, "a.yml", base)
	m.put0(t, "t.yml", "http: {}\n")
	m.put0(t, "late.yml", "http:\n  routers:\n    late: {rule: Host(`late`), service: s}\n")
	m.put0(t, m.StaticFile, "api: {}\nping: {}\n")
	now := map[string]string{}
	for n := range want {
		now[n] = m.file(t, n)
	}
	if err := m.Save(t.Context(), "Sam", "http/routers", "a", rule("pending"), false); err != nil {
		t.Fatal(err)
	}
	p, err := m.PlanRestore(first)
	if err != nil || !p.Main {
		t.Fatal(p, err)
	}
	var said []string
	for _, d := range p.Diffs {
		said = append(said, d.Kind+" "+d.Name+" "+d.Action)
	}
	expect(t, strings.Join(said, "\n"), "http/routers deep added\nhttp/routers late deleted\nhttp/routers new deleted\nfile a.yml edited\nfile t.yml edited")
	r, err := m.Restore(t.Context(), "Kim", first, nil)
	if err != nil {
		t.Fatal(err)
	}
	for n, c := range want {
		expect(t, m.file(t, n), c)
	}
	if b, _ := os.ReadFile(m.StaticFile); string(b) != "api: {}\nping: {}\n" {
		t.Fatal("the main config file was changed")
	}
	if len(m.Store.Get().Drafts) != 1 {
		t.Fatal("the pending change is gone")
	}
	if _, err := m.Restore(t.Context(), "Kim", first, nil); err == nil {
		t.Fatal("restored what is live")
	}
	if err := m.Undo(r.ID, "Kim"); err != nil {
		t.Fatal(err)
	}
	for n, c := range now {
		expect(t, m.file(t, n), c)
	}
	if got := m.tell(t); !strings.HasPrefix(got, "*undo[Kim] ") || !strings.Contains(got, "\nrestore[Kim] ") || !strings.Contains(got, "\nfile[] ") {
		t.Fatal(got)
	}
}

func TestRestoreIsChecked(t *testing.T) {
	m := newVersions(t, map[string]string{"a.yml": commented})
	m.put0(t, "certs/c.crt", "x")
	m.put0(t, "certs/c.key", "x")
	m.put0(t, "c.yml", "tls:\n  certificates:\n    - {certFile: /dyn/certs/c.crt, keyFile: /dyn/certs/c.key}\n")
	m.record(versions.First, "", time.Time{})
	m.put0(t, "c.yml", "# none\n")
	m.put0(t, "a.yml", "http:\n  routers:\n    a: {rul: x}\n")
	m.record(versions.File, "", time.Time{})
	m.put0(t, "a.yml", commented)
	m.record(versions.File, "", time.Time{})
	if _, err := m.Restore(t.Context(), "Sam", m.at(t, 1), nil); err == nil || !strings.Contains(err.Error(), "reject") {
		t.Fatal("a broken version was restored:", err)
	}
	os.Remove(filepath.Join(m.Dir, "certs/c.key"))
	_, err := m.Restore(t.Context(), "Sam", m.at(t, 2), nil)
	if e, ok := err.(*Error); !ok || len(e.Problems) != 1 || !strings.Contains(e.Problems[0].Message, "/dyn/certs/c.key no longer exists") {
		t.Fatalf("%+v", err)
	}
	if err := m.Store.Update(func(d *store.Data) error {
		d.Policies = []store.Policy{{ID: "1", Name: "Locked", All: true, Middlewares: []string{"lock"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m.put0(t, "certs/c.key", "x")
	m.put0(t, "a.yml", "http:\n  services:\n    s: {loadBalancer: {servers: [{url: http://a}]}}\n")
	m.record(versions.File, "", time.Time{})
	if _, err := m.Restore(t.Context(), "Sam", m.at(t, 1), nil); err == nil || !strings.Contains(err.Error(), "policy") {
		t.Fatalf("a restore broke a policy: %+v\n%s", err, m.tell(t))
	}
	expect(t, m.file(t, "c.yml"), "# none\n")
}

func TestPutBackOneItem(t *testing.T) {
	m := newVersions(t, map[string]string{"a.yml": commented, "x.yml": "http:\n  services:\n    odd/name: {loadBalancer: {servers: [{url: http://x}]}}\n"})
	m.change(t, "a", rule("changed"), false)
	m.put0(t, "x.yml", "")
	m.change(t, "a", map[string]any{"rule": "Host(`third`)", "service": "s"}, false)
	edit, gone := m.at(t, 2), m.at(t, 1)
	back := func(id, kind, name string, before bool) error {
		return m.PutBack(t.Context(), "Sam", id, kind, name, before)
	}
	if err := back(edit, "http/routers", "a", true); err != nil {
		t.Fatal(err)
	}
	if d := m.Store.Get().Drafts["http/routers/a"]; d.Value["rule"] != "Host(`a`)" || d.File != "a.yml" {
		t.Fatalf("%+v", d)
	}
	if err := back(edit, "http/routers", "a", true); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatal(err)
	}
	if err := back(gone, "http/services", "odd/name", true); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Apply(t.Context(), "Sam", nil); err != nil {
		t.Fatal(err)
	}
	expect(t, m.file(t, "a.yml"), strings.Replace(commented, " # the a route", "", 1))
	if got := m.file(t, "x.yml"); !strings.Contains(got, "odd/name") {
		t.Fatal("not put back in its own file:", got)
	}
	vs, err := m.ItemVersions("http/routers", "a")
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, v := range vs {
		said = append(said, fmt.Sprintf("%s %s %v>%v %v", v.How, v.Action, v.Before["rule"], v.After["rule"], v.Live))
	}
	expect(t, strings.Join(said, "\n"), "apply edited Host(`third`)>Host(`a`) true\napply edited Host(`changed`)>Host(`third`) false\napply edited Host(`a`)>Host(`changed`) false\nfirst  <nil>>Host(`a`) false")

	m.put0(t, "n.yml", "http:\n  services:\n    n: {loadBalancer: {servers: [{url: http://n}]}}\n")
	m.record(versions.File, "", time.Time{})
	if err := m.Save(t.Context(), "Sam", "http/routers", "uses", map[string]any{"rule": "Host(`n`)", "service": "n"}, true); err != nil {
		t.Fatal(err)
	}
	if err := back(m.at(t, 0), "http/services", "n", true); err == nil || !strings.Contains(err.Error(), "Service n is used by uses. Undo that first.") {
		t.Fatal(err)
	}
}

func TestLeftOutFilesAndSwitchingOff(t *testing.T) {
	m := newVersions(t, map[string]string{"a.yml": commented, "big.yml": "http:\n  routers:\n    big: {rule: Host(`1`), service: s}\n"})
	m.record(versions.First, "", time.Time{})
	set := func(on bool, left ...string) {
		t.Helper()
		if err := m.KeepVersions("Sam", on, left); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.KeepVersions("Sam", true, []string{"dynamic/none.yml"}); err == nil {
		t.Fatal("left out a file that isn't there")
	}
	set(true, "dynamic/big.yml", "traefik.yml")
	big := "http:\n  routers:\n    big: {rule: Host(`2`), service: s}\n"
	m.put0(t, "big.yml", big)
	m.put0(t, m.StaticFile, "ping: {}\n")
	m.change(t, "a", rule("2"), false)
	expect(t, m.tell(t), "*apply[Sam] http/routers a edited\nfirst[]")
	p, err := m.PlanRestore(m.at(t, 1))
	if err != nil || len(p.Diffs) != 1 || fmt.Sprint(p.Kept) != "[big.yml]" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := m.Restore(t.Context(), "Sam", m.at(t, 1), nil); err != nil {
		t.Fatal(err)
	}
	expect(t, m.file(t, "big.yml"), big)
	expect(t, m.file(t, "a.yml"), commented)
	set(false, "dynamic/big.yml", "traefik.yml")
	m.change(t, "a", rule("3"), false)
	set(true)
	expect(t, m.tell(t), "*on[Sam] http/routers a edited, http/routers big edited, main traefik.yml edited\nrestore[Sam] http/routers a edited\napply[Sam] http/routers a edited\nfirst[]")
	if err := m.ClearVersions(); err != nil {
		t.Fatal(err)
	}
	expect(t, m.tell(t), "*first[]")
	if _, err := m.PlanRestore("0000"); err == nil {
		t.Fatal("found a deleted version")
	}
	s, err := m.VersionSettings()
	if err != nil || !s.On || s.Count != 1 || len(s.Files) != 3 {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestFileThatStartedLeftOutIsNotDeleted(t *testing.T) {
	m := newVersions(t, map[string]string{"a.yml": commented, "big.yml": "http:\n  routers:\n    big: {rule: Host(`1`), service: s}\n"})
	if err := m.Store.Update(func(d *store.Data) error { d.Versions.Left = []string{"dynamic/big.yml"}; return nil }); err != nil {
		t.Fatal(err)
	}
	m.record(versions.First, "", time.Time{})
	if err := m.KeepVersions("Sam", true, nil); err != nil {
		t.Fatal(err)
	}
	m.change(t, "a", rule("2"), false)
	if _, err := m.Restore(t.Context(), "Sam", m.at(t, 2), nil); err != nil {
		t.Fatal(err)
	}
	if m.file(t, "big.yml") == "gone" {
		t.Fatal("a file that wasn't kept then was deleted")
	}
}
