package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditorsBecomeViewers(t *testing.T) {
	dir := t.TempDir()
	old := `{"idleMinutes":30,"people":[{"id":"1","name":"Sam","role":"admin"},{"id":"2","name":"Ed","role":"editor"},{"id":"3","name":"Vi","role":"viewer"}]}`
	if err := os.WriteFile(filepath.Join(dir, "manager.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := s.Get()
	for i, want := range []string{Admin, Viewer, Viewer} {
		if d.People[i].Role != want {
			t.Errorf("%s is %s, not %s", d.People[i].Name, d.People[i].Role, want)
		}
	}
	if d.IdleMinutes != 30 {
		t.Error("lost the other settings")
	}
}

func TestOpenUnwritableDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to read-only directories")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	_, err := Open(dir)
	if err == nil {
		t.Fatal("expected an error for an unwritable directory")
	}
	if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), "can't write to "+dir) {
		t.Fatalf("unexpected error: %v", err)
	}
}
