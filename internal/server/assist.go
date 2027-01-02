package server

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/aaronburt/traefik-manager/internal/assist"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
)

const keptAnswers = 200

var assistPlaces = []string{"logs", "rules", "yaml"}

type assistInfo struct {
	On       bool   `json:"on"`
	Provider string `json:"provider"`
	Address  string `json:"address"`
	Model    string `json:"model"`
	HasKey   bool   `json:"hasKey"`

	Places []string `json:"places"`
}

type assistState struct {
	Who    string   `json:"who"`
	Places []string `json:"places"`
}

func (s *Server) assistState(p store.Person) *assistState {
	a := s.Store.Get().Assist
	if p.Role != store.Admin || a == nil || !a.On {
		return nil
	}
	return &assistState{assist.Who(*a), except(assistPlaces, a.Skip)}
}

func assistAt(a *store.Assist, place string) bool {
	return a != nil && a.On && !slices.Contains(a.Skip, place)
}

type logLine struct {
	traefik.Line
	Ask string `json:"ask,omitempty"`
}

func (s *Server) askable(l []traefik.Line) ([]logLine, string) {
	a := s.Store.Get().Assist
	out := make([]logLine, len(l))
	for i, x := range l {
		out[i].Line = x
		if assistAt(a, "logs") && traefik.LogLevels[x.Level] >= traefik.LogLevels["warn"] {
			out[i].Ask = assist.Question(x)
		}
	}
	if !assistAt(a, "logs") {
		return out, ""
	}
	return out, assist.Who(*a)
}

func (s *Server) getAssist(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	a := s.Store.Get().Assist
	if a == nil {
		a = &store.Assist{Provider: assist.Anthropic}
	}
	reply(w, http.StatusOK, assistInfo{On: a.On, Provider: a.Provider, Address: a.Address, Model: a.Model, HasKey: a.Key != "", Places: except(assistPlaces, a.Skip)})
}

func except(all, some []string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(x string) bool { return slices.Contains(some, x) })
}

func assistProblem(a store.Assist) string {
	u, err := url.Parse(a.Address)
	switch {
	case assist.Names[a.Provider] == "":
		return "Choose a provider."
	case a.Provider == assist.OpenAI && (err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(a.Address) > 500):
		return "Enter the full address, starting with https:// or http://."
	case a.Model == "":
		return "Enter a model."
	case len(a.Model) > 200 || strings.ContainsFunc(a.Model, func(c rune) bool { return c <= ' ' || c > '~' }):
		return "The model name has characters that can't be used."
	case a.Key == "" && a.Provider != assist.OpenAI:
		return "Enter the API key for " + assist.Names[a.Provider] + "."
	case len(a.Key) > 1000 || strings.ContainsFunc(a.Key, func(c rune) bool { return c < '!' || c > '~' }):
		return "The API key has characters that can't be sent."
	}
	return ""
}

func (s *Server) setAssist(w http.ResponseWriter, r *http.Request, p store.Person) {
	var in struct {
		On                            bool
		Provider, Address, Model, Key string
		Places                        []string
	}
	if !read(w, r, &in) {
		return
	}
	a := store.Assist{On: in.On, Provider: in.Provider, Model: strings.TrimSpace(in.Model), Key: strings.TrimSpace(in.Key)}
	if a.Provider == assist.OpenAI {
		a.Address = strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(in.Address), "/"), "/chat/completions")
	}
	old := s.Store.Get().Assist
	if in.Places != nil {
		a.Skip = except(assistPlaces, in.Places)
	} else if old != nil {
		a.Skip = old.Skip
	}
	if a.Key == "" && old != nil && old.Provider == a.Provider && old.Address == a.Address {
		a.Key = old.Key
	}
	if a.On {
		if why := assistProblem(a); why != "" {
			problem(w, http.StatusUnprocessableEntity, "%s", why)
			return
		}
		ctx, cancel := detached(r, 15*time.Second)
		defer cancel()
		if err := assist.Check(ctx, a); err != nil {
			assistFailed(w, err)
			return
		}
	} else if assist.Names[a.Provider] == "" {
		problem(w, http.StatusUnprocessableEntity, "Choose a provider.")
		return
	}
	s.edit(w, func(d *store.Data) string { d.Assist = &a; return "" }, func() { s.getAssist(w, r, p) })
}

func (s *Server) forgetAssist(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	s.edit(w, func(d *store.Data) string { d.Assist = nil; return "" }, none(w))
}

func assistFailed(w http.ResponseWriter, err error) {
	var p *assist.Problem
	if errors.As(err, &p) {
		problem(w, http.StatusUnprocessableEntity, "%s", p.Text)
		return
	}
	fail(w, err)
}

func (s *Server) explain(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct{ Text string }
	if !read(w, r, &in) {
		return
	}
	a := s.Store.Get().Assist
	switch {
	case !assistAt(a, "logs"):
		problem(w, http.StatusConflict, "Assist is turned off.")
		return
	case strings.TrimSpace(in.Text) == "":
		problem(w, http.StatusUnprocessableEntity, "There is nothing to explain.")
		return
	}
	text := assist.Cut(assist.Mask(in.Text))
	key := sha256.Sum256([]byte(strings.Join([]string{a.Provider, a.Address, a.Model, text}, "\x00")))
	s.mu.Lock()
	answer, ok := s.answers[key]
	s.mu.Unlock()
	if !ok {
		ctx, cancel := detached(r, time.Minute)
		defer cancel()
		var err error
		if answer, err = assist.Explain(ctx, *a, text); err != nil {
			assistFailed(w, err)
			return
		}
		s.mu.Lock()
		if s.answers == nil || len(s.answers) >= keptAnswers {
			s.answers = map[[sha256.Size]byte]string{}
		}
		s.answers[key] = answer
		s.mu.Unlock()
	}
	reply(w, http.StatusOK, map[string]string{"answer": answer, "model": a.Model})
}
