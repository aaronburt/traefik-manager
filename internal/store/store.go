// Package store keeps the manager's own data (people, sessions, settings and
// changes waiting to be applied) in one JSON file.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Roles. A viewer can only look, and an admin can do everything.
const (
	Viewer = "viewer"
	Admin  = "admin"
)

// Person can sign in to the manager.
type Person struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	Role       string    `json:"role"`
	Password   string    `json:"password,omitempty"` // argon2id hash
	TOTP       string    `json:"totp,omitempty"`
	TOTPStep   int64     `json:"totpStep,omitempty"` // last code used, so none works twice
	Setup      string    `json:"setup,omitempty"`    // hash of the setup link's token
	SetupUntil time.Time `json:"setupUntil,omitzero"`
	LastActive time.Time `json:"lastActive,omitzero"`
}

// Session is one signed-in browser, keyed by a hash of its cookie.
type Session struct {
	Person  string    `json:"person"`
	Created time.Time `json:"created"`
	Seen    time.Time `json:"seen"`
}

// Plugin is what an admin chose for one plugin. Plugins are off until turned on.
type Plugin struct {
	On       bool              `json:"on"`
	Button   string            `json:"button,omitempty"` // kept, so the sign-in page needs no call to the plugin
	Settings map[string]string `json:"settings,omitempty"`
}

// Draft is one change waiting to be applied. A nil Value deletes the entry.
type Draft struct {
	Kind  string         `json:"kind"`
	Name  string         `json:"name"`
	File  string         `json:"file"`
	Value map[string]any `json:"value"`
	Base  map[string]any `json:"base"` // what the file held when editing began
	By    string         `json:"by"`
	At    time.Time      `json:"at"`
}

// Applied records what the last apply wrote, so that it can be undone.
type Applied struct {
	ID      string            `json:"id"`
	By      string            `json:"by"`
	At      time.Time         `json:"at"`
	Before  map[string]string `json:"before"`
	After   map[string]string `json:"after"`
	Created []string          `json:"created"` // files that did not exist before
	// Deadline is set while a change to the manager's own route waits for
	// confirmation. The change is undone when it passes.
	Deadline time.Time `json:"deadline,omitzero"`
}

// Data is everything in the file.
type Data struct {
	People      []Person           `json:"people"`
	Sessions    map[string]Session `json:"sessions"`
	IdleMinutes int                `json:"idleMinutes"`
	Plugins     map[string]Plugin  `json:"plugins,omitempty"`
	Drafts      map[string]Draft   `json:"drafts"`
	Applied     *Applied           `json:"applied,omitempty"`
}

// DropSessions signs a person out everywhere, apart from the session keep.
func (d *Data) DropSessions(person, keep string) {
	for k, x := range d.Sessions {
		if x.Person == person && k != keep {
			delete(d.Sessions, k)
		}
	}
}

// Store guards the data file. Only one process can hold it at a time.
type Store struct {
	path string
	lock *os.File
	mu   sync.Mutex
	raw  []byte
}

// Open reads or creates the data file in dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("the manager can't write to %s: %w", dir, err)
	}
	s := &Store{path: filepath.Join(dir, "manager.json")}
	var err error
	if s.lock, err = os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600); err != nil {
		return nil, fmt.Errorf("the manager can't write to %s: %w", dir, err)
	}
	if err := lock(s.lock); err != nil {
		return nil, fmt.Errorf("another manager is using %s; stop it first", dir)
	}
	s.raw, err = os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.raw, err = []byte(`{"idleMinutes":30}`), nil
	}
	if err != nil {
		return nil, err
	}
	var d Data
	if err := json.Unmarshal(s.raw, &d); err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", s.path, err)
	}
	// Older versions had an editor role between the two. Its people become
	// viewers, because nobody gets more access without an admin's say.
	for i := range d.People {
		if d.People[i].Role == "editor" {
			d.People[i].Role = Viewer
			if s.raw, err = json.Marshal(d); err != nil {
				return nil, err
			}
		}
	}
	return s, nil
}

// Close lets another process open the data.
func (s *Store) Close() error { return s.lock.Close() }

func (s *Store) decode() *Data {
	d := &Data{}
	if err := json.Unmarshal(s.raw, d); err != nil {
		panic(err) // raw only ever holds JSON that this process wrote or checked
	}
	if d.Sessions == nil {
		d.Sessions = map[string]Session{}
	}
	if d.Drafts == nil {
		d.Drafts = map[string]Draft{}
	}
	return d
}

// Get returns a private copy of the data.
func (s *Store) Get() *Data {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.decode()
}

// Update changes the data and saves it. Nothing changes if f fails.
func (s *Store) Update(f func(*Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.decode()
	if err := f(d); err != nil {
		return err
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	if err := WriteFile(s.path, b, 0o600); err != nil {
		return err
	}
	s.raw = b
	return nil
}

// WriteFile replaces a file in one step, so a reader sees the old content or
// the new and never half of it.
func WriteFile(path string, b []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".manager-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
