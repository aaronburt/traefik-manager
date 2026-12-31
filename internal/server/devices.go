package server

import (
	"cmp"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/aaronburt/traefik-manager/internal/alerts"
	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/store"
)

const (
	deviceIdle  = 90 * 24 * time.Hour
	maxDevices  = 10
	pairingLife = 5 * time.Minute
	maxMute     = 7 * 24 * 60
)

type pairing struct {
	person string
	until  time.Time
}

func bearer(r *http.Request) (string, bool) {
	t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return t, ok && t != ""
}

func unused(x store.Device, now time.Time) bool { return now.Sub(x.Seen) > deviceIdle }

func (s *Server) devicePerson(r *http.Request, key string) (store.Person, bool) {
	now, d := s.Now().UTC(), s.Store.Get()
	x, ok := d.Devices[key]
	if !ok || unused(x, now) {
		return store.Person{}, false
	}
	i := slices.IndexFunc(d.People, func(p store.Person) bool { return p.ID == x.Person })
	if i < 0 {
		return store.Person{}, false
	}
	if now.Sub(x.Seen) > time.Minute {
		_ = s.Store.Update(func(d *store.Data) error {
			if x, ok := d.Devices[key]; ok {
				x.Seen = now
				d.Devices[key] = x
			}
			if r.Header.Get("X-Background") == "" {
				for j := range d.People {
					if d.People[j].ID == x.Person {
						d.People[j].LastActive = now
					}
				}
			}
			return nil
		})
	}
	return d.People[i], true
}

func (s *Server) addDevice(person, name string) (string, error) {
	t, now := auth.Token(), s.Now().UTC()
	name = short(cmp.Or(strings.TrimSpace(name), "Phone"), 60)
	err := s.Store.Update(func(d *store.Data) error {
		var mine []string
		for k, x := range d.Devices {
			switch {
			case unused(x, now):
				delete(d.Devices, k)
			case x.Person == person:
				mine = append(mine, k)
			}
		}
		slices.SortFunc(mine, func(a, b string) int { return d.Devices[a].Seen.Compare(d.Devices[b].Seen) })
		for len(mine) >= maxDevices {
			delete(d.Devices, mine[0])
			mine = mine[1:]
		}
		d.Devices[auth.Digest(t)] = store.Device{ID: auth.Token()[:12], Person: person, Name: name, Created: now, Seen: now}
		return nil
	})
	return t, err
}

func (s *Server) pairDevice(w http.ResponseWriter, r *http.Request, p store.Person) {
	if !s.proved(w, r, p) {
		return
	}
	t, now := auth.Token(), s.Now()
	link := "traefikmanager://pair?" + url.Values{"server": {strings.TrimSuffix(s.PublicURL.String(), "/")}, "code": {t}}.Encode()
	img, err := qr.Encode(link, qr.M)
	if err != nil {
		fail(w, err)
		return
	}
	s.mu.Lock()
	for k, x := range s.pairs {
		if x.person == p.ID || now.After(x.until) {
			delete(s.pairs, k)
		}
	}
	s.pairs[auth.Digest(t)] = pairing{person: p.ID, until: now.Add(pairingLife)}
	s.mu.Unlock()
	reply(w, 200, map[string]string{"link": link, "qr": "data:image/png;base64," + base64.StdEncoding.EncodeToString(img.PNG())})
}

func (s *Server) proved(w http.ResponseWriter, r *http.Request, p store.Person) bool {
	if _, ok := bearer(r); !ok {
		return true
	}
	var in struct{ Code string }
	return read(w, r, &in) && s.code(w, r, p, in.Code)
}

func (s *Server) code(w http.ResponseWriter, r *http.Request, p store.Person, given string) bool {
	if p.TOTP == "" {
		problem(w, http.StatusForbidden, "Set up an authenticator app for your account on the web panel first.")
		return false
	}
	rules := s.Store.Get().Rules()
	undo, ok := s.take(w, rules, auth.Limit{Key: "app code " + p.ID, Max: rules.Tries})
	if !ok {
		s.missed(s.ip(r), p.Email, p.ID, stopped)
		return false
	}
	err := s.Store.Update(func(d *store.Data) error {
		for i := range d.People {
			if x := &d.People[i]; x.ID == p.ID {
				if step, ok := auth.CheckTOTP(x.TOTP, given, x.TOTPStep, s.Now()); ok {
					x.TOTPStep = step
					return nil
				}
			}
		}
		return errBadCode
	})
	switch {
	case errors.Is(err, errBadCode):
		s.missed(s.ip(r), p.Email, p.ID, wrongCode)
		problem(w, http.StatusUnprocessableEntity, "That code is not right. Wait for the next one and try again.")
		return false
	case err != nil:
		fail(w, err)
		return false
	}
	undo()
	return true
}

var errBadCode = errors.New("bad code")

func (s *Server) claimDevice(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code, Name string }
	if !read(w, r, &in) {
		return
	}
	ip := s.ip(r)
	undo, ok := s.takeFrom(w, "pairing", ip)
	if !ok {
		return
	}
	key := auth.Digest(in.Code)
	s.mu.Lock()
	x, ok := s.pairs[key]
	delete(s.pairs, key)
	s.mu.Unlock()
	if !ok || s.Now().After(x.until) || !slices.ContainsFunc(s.Store.Get().People, func(p store.Person) bool { return p.ID == x.person }) {
		s.missed(ip, "", "", wrongPairing)
		problem(w, http.StatusUnauthorized, "That code has expired or was already used. Make a new one.")
		return
	}
	undo()
	t, err := s.addDevice(x.person, in.Name)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]string{"token": t})
}

type deviceInfo struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Person  string    `json:"person"`
	Created time.Time `json:"created"`
	Seen    time.Time `json:"seen"`
	Current bool      `json:"current"`
	Push    bool      `json:"push"`
}

func (s *Server) devices(w http.ResponseWriter, r *http.Request, p store.Person) {
	d, now := s.Store.Get(), s.Now().UTC()
	names := map[string]string{}
	for _, x := range d.People {
		names[x.ID] = x.Name
	}
	current := ""
	if t, ok := bearer(r); ok {
		current = auth.Digest(t)
	}
	out := []deviceInfo{}
	for k, x := range d.Devices {
		if unused(x, now) || x.Person != p.ID && !full(p) {
			continue
		}
		out = append(out, deviceInfo{ID: x.ID, Name: x.Name, Person: names[x.Person], Created: x.Created, Seen: x.Seen, Current: k == current, Push: x.Push != nil})
	}
	slices.SortFunc(out, func(a, b deviceInfo) int { return b.Seen.Compare(a.Seen) })
	reply(w, 200, out)
}

func (s *Server) removeDevice(w http.ResponseWriter, r *http.Request, p store.Person) {
	s.edit(w, func(d *store.Data) string {
		for k, x := range d.Devices {
			if x.ID == r.PathValue("id") && (x.Person == p.ID || full(p)) {
				delete(d.Devices, k)
				return ""
			}
		}
		return "That phone was already removed."
	}, none(w))
}

func (s *Server) onThisDevice(w http.ResponseWriter, r *http.Request, f func(*store.Device)) {
	t, ok := bearer(r)
	if !ok {
		problem(w, http.StatusBadRequest, "Only the app can do this.")
		return
	}
	s.edit(w, func(d *store.Data) string {
		key := auth.Digest(t)
		x, ok := d.Devices[key]
		if !ok {
			return "That phone was removed."
		}
		f(&x)
		d.Devices[key] = x
		return ""
	}, none(w))
}

func (s *Server) setPush(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in store.Push
	if !read(w, r, &in) {
		return
	}
	u, err := url.Parse(in.URL)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || len(in.URL) > 2000 {
		problem(w, http.StatusUnprocessableEntity, "The notification address is not valid.")
		return
	}
	if err := alerts.CheckPushKeys(in.P256dh, in.Auth); err != nil {
		problem(w, http.StatusUnprocessableEntity, "%s", sentence(err))
		return
	}
	s.onThisDevice(w, r, func(x *store.Device) { x.Push = &in })
}

func (s *Server) clearPush(w http.ResponseWriter, r *http.Request, _ store.Person) {
	s.onThisDevice(w, r, func(x *store.Device) { x.Push = nil })
}

func (s *Server) mute(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct {
		Key     string
		Minutes int
	}
	if !read(w, r, &in) {
		return
	}
	if in.Key == "" || len(in.Key) > 500 || in.Minutes < 0 || in.Minutes > maxMute {
		problem(w, http.StatusUnprocessableEntity, "Choose an alert and up to 7 days.")
		return
	}
	now := s.Now().UTC()
	s.onThisDevice(w, r, func(x *store.Device) {
		if x.Muted == nil {
			x.Muted = map[string]time.Time{}
		}
		for k, until := range x.Muted {
			if now.After(until) {
				delete(x.Muted, k)
			}
		}
		delete(x.Muted, in.Key)
		if in.Minutes > 0 && len(x.Muted) < 100 {
			x.Muted[in.Key] = now.Add(time.Duration(in.Minutes) * time.Minute)
		}
	})
}

func (s *Server) Hooks() []store.Webhook {
	d, now := s.Store.Get(), time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	admin := map[string]bool{}
	for _, p := range d.People {
		admin[p.ID] = full(p)
	}
	out := d.Webhooks
	for _, x := range d.Devices {
		if x.Push != nil && admin[x.Person] && !unused(x, now) {
			out = append(out, store.Webhook{ID: "device:" + x.ID, Name: x.Name, Format: alerts.Push, URL: x.Push.URL, P256dh: x.Push.P256dh, Auth: x.Push.Auth, Muted: x.Muted})
		}
	}
	return out
}
