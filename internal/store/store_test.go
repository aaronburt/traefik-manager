package store

import (
	"os"
	"path/filepath"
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
