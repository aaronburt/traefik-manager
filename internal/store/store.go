package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	Viewer = "viewer"
	Admin  = "admin"
)

type Person struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	Role       string    `json:"role"`
	Password   string    `json:"password,omitempty"`
	TOTP       string    `json:"totp,omitempty"`
	TOTPStep   int64     `json:"totpStep,omitempty"`
	Setup      string    `json:"setup,omitempty"`
	SetupUntil time.Time `json:"setupUntil,omitzero"`
	LastActive time.Time `json:"lastActive,omitzero"`
	Passkeys   []Passkey `json:"passkeys,omitempty"`
}

type Passkey struct {
	ID      string              `json:"id"`
	Name    string              `json:"name"`
	Created time.Time           `json:"created"`
	Used    time.Time           `json:"used,omitzero"`
	Key     webauthn.Credential `json:"key"`
}

type Session struct {
	Person  string    `json:"person"`
	Created time.Time `json:"created"`
	Seen    time.Time `json:"seen"`
	Agent   string    `json:"agent,omitempty"`
	Address string    `json:"address,omitempty"`
	Browser string    `json:"browser,omitempty"`
}

type Browser struct {
	Person string    `json:"person"`
	Used   time.Time `json:"used"`
}

type SignInRules struct {
	Tries       int  `json:"tries"`
	WaitMinutes int  `json:"waitMinutes"`
	Remember    bool `json:"remember"`
	LimitPerson bool `json:"limitPerson"`
	KeepDays    int  `json:"keepDays"`
	AlertAfter  int  `json:"alertAfter"`
}

type Plugin struct {
	On       bool              `json:"on"`
	Button   string            `json:"button,omitempty"`
	Settings map[string]string `json:"settings,omitempty"`
}

type Policy struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	All         bool     `json:"all"`
	Routes      []string `json:"routes"`
	Middlewares []string `json:"middlewares"`
	Local       bool     `json:"local"`
}

type Webhook struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Format string `json:"format"`
	URL    string `json:"url"`
	Token  string `json:"token,omitempty"`

	P256dh string               `json:"-"`
	Auth   string               `json:"-"`
	Muted  map[string]time.Time `json:"-"`
}

type Push struct {
	URL    string `json:"url"`
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}

type Device struct {
	ID      string               `json:"id"`
	Person  string               `json:"person"`
	Name    string               `json:"name"`
	Created time.Time            `json:"created"`
	Seen    time.Time            `json:"seen"`
	Push    *Push                `json:"push,omitempty"`
	Muted   map[string]time.Time `json:"muted,omitempty"`
}

type Assist struct {
	On       bool   `json:"on"`
	Provider string `json:"provider"`
	Address  string `json:"address,omitempty"`
	Model    string `json:"model"`
	Key      string `json:"key,omitempty"`

	Skip []string `json:"skip,omitempty"`
}

type History struct {
	Days int  `json:"days"`
	GB   int  `json:"gb"`
	Seen bool `json:"seen,omitempty"`
}

type Versions struct {
	Off  bool     `json:"off,omitempty"`
	Left []string `json:"left,omitempty"`
}

type Draft struct {
	Kind  string         `json:"kind"`
	Name  string         `json:"name"`
	File  string         `json:"file"`
	Value map[string]any `json:"value"`
	Base  map[string]any `json:"base"`
	By    string         `json:"by"`
	At    time.Time      `json:"at"`
}

type Applied struct {
	ID       string            `json:"id"`
	By       string            `json:"by"`
	At       time.Time         `json:"at"`
	Before   map[string]string `json:"before"`
	After    map[string]string `json:"after"`
	Created  []string          `json:"created"`
	Removed  []string          `json:"removed,omitempty"`
	Deadline time.Time         `json:"deadline,omitzero"`
}

type Data struct {
	People      []Person           `json:"people"`
	Sessions    map[string]Session `json:"sessions"`
	Devices     map[string]Device  `json:"devices,omitempty"`
	Browsers    map[string]Browser `json:"browsers,omitempty"`
	IdleMinutes int                `json:"idleMinutes"`
	SignIn      *SignInRules       `json:"signIn,omitempty"`
	Plugins     map[string]Plugin  `json:"plugins,omitempty"`
	Drafts      map[string]Draft   `json:"drafts"`
	Applied     *Applied           `json:"applied,omitempty"`
	Webhooks    []Webhook          `json:"webhooks,omitempty"`
	Policies    []Policy           `json:"policies,omitempty"`
	PoliciesOff bool               `json:"policiesOff,omitempty"`
	Assist      *Assist            `json:"assist,omitempty"`
	History     *History           `json:"history,omitempty"`
	Versions    Versions           `json:"versions,omitzero"`
}

func (d *Data) KeepHistory() History {
	if d.History != nil {
		return *d.History
	}
	return History{Days: 365, GB: 5}
}

func (d *Data) ActivePolicies() []Policy {
	if d.PoliciesOff {
		return nil
	}
	return d.Policies
}

func (d *Data) Rules() SignInRules {
	if d.SignIn != nil {
		return *d.SignIn
	}
	return SignInRules{Tries: 5, WaitMinutes: 15, Remember: true, LimitPerson: true, KeepDays: 30, AlertAfter: 20}
}

func (d *Data) DropSessions(person, keep string) {
	d.DropBrowsers(person, keep)
	d.DropDevices(person, keep)
}

func (d *Data) DropBrowsers(person, keep string) {
	mine := d.Sessions[keep].Browser
	for k, x := range d.Sessions {
		if x.Person == person && k != keep {
			delete(d.Sessions, k)
		}
	}
	for k, x := range d.Browsers {
		if x.Person == person && k != mine {
			delete(d.Browsers, k)
		}
	}
}

func (d *Data) DropDevices(person, keep string) {
	for k, x := range d.Devices {
		if x.Person == person && k != keep {
			delete(d.Devices, k)
		}
	}
}

type Store struct {
	path string
	lock *os.File
	mu   sync.Mutex
	raw  []byte
}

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

func (s *Store) Close() error { return s.lock.Close() }

func (s *Store) decode() *Data {
	d := &Data{}
	if err := json.Unmarshal(s.raw, d); err != nil {
		panic(err)
	}
	if d.Sessions == nil {
		d.Sessions = map[string]Session{}
	}
	if d.Devices == nil {
		d.Devices = map[string]Device{}
	}
	if d.Browsers == nil {
		d.Browsers = map[string]Browser{}
	}
	if d.Drafts == nil {
		d.Drafts = map[string]Draft{}
	}
	return d
}

func (s *Store) Get() *Data {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.decode()
}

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
