package server

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/aaronburt/traefik-manager/internal/assist"
	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
)

type suggestInput struct {
	Kind    string   `json:"kind"`
	Part    string   `json:"part"`
	Type    string   `json:"type"`
	Ask     string   `json:"ask"`
	Now     string   `json:"now"`
	Problem string   `json:"problem"`
	Set     []string `json:"set"`
	Preview bool     `json:"preview"`
}

type suggestion struct {
	Note      string            `json:"note"`
	Result    string            `json:"result,omitempty"`
	Addresses []traefik.Address `json:"addresses,omitempty"`
	Model     string            `json:"model"`
}

var things = map[string]string{"routers": "route", "services": "service", "middlewares": "middleware", "serversTransports": "servers transport", "options": "TLS options"}

func (in suggestInput) question() (assist.Ask, error) {
	proto, what, _ := strings.Cut(in.Kind, "/")
	q := assist.Ask{Text: in.Ask, Now: in.Now, Problem: in.Problem, Set: in.Set}
	if !slices.Contains(config.Kinds, in.Kind) || things[what] == "" {
		return q, errors.New("Assist can't help with this")
	}
	name := strings.ToUpper(proto) + " " + things[what]
	if proto == "tls" {
		name = things[what]
	}
	var sub []string
	switch in.Part {
	case "rule":
		if what != "routers" || proto == "udp" {
			return q, errors.New("Only HTTP and TCP routes have a rule")
		}
		q.Rule, q.Thing = true, "the rule of one "+name
		return q, nil
	case "yaml":
		q.Thing = "all settings of one " + name
	case "extra":
		q.Thing = "extra settings of one " + name
		switch what {
		case "services":
			sub, q.Thing = []string{"loadBalancer"}, q.Thing+", inside loadBalancer"
		case "middlewares":
			sub, q.Thing = []string{in.Type}, q.Thing+", inside "+in.Type
		}
	default:
		return q, errors.New("Assist can't help with this")
	}
	t, ok := traefik.SettingsType(in.Kind, sub...)
	if !ok {
		return q, errors.New("Traefik has no such setting")
	}
	q.Settings = t
	return q, nil
}

func (in suggestInput) check(result string, minor int) error {
	proto, what, _ := strings.Cut(in.Kind, "/")
	if in.Part == "rule" {
		return traefik.CheckRule(proto, result, "")
	}
	def, set := input{YAML: result}, map[string]any{}
	if in.Part == "extra" {
		for _, k := range in.Set {
			set[k] = nil
		}
		def = input{Extra: result, Definition: set}
		switch what {
		case "services":
			def.Definition = map[string]any{"loadBalancer": set}
		case "middlewares":
			def.Definition = map[string]any{in.Type: set}
		}
	}
	v, err := def.value(in.Kind)
	if err != nil {
		return err
	}
	for _, k := range in.Set {
		delete(set, k)
	}
	return config.Fits(in.Kind, v, minor)
}

func (s *Server) suggest(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in suggestInput
	if !read(w, r, &in) {
		return
	}
	a := s.Store.Get().Assist
	place := "yaml"
	if in.Part == "rule" {
		place = "rules"
	}
	if !assistAt(a, place) {
		problem(w, http.StatusConflict, "Assist is turned off here.")
		return
	}
	q, err := in.question()
	switch {
	case err != nil:
		problem(w, http.StatusUnprocessableEntity, "%s", sentence(err))
		return
	case len(in.Now) > assist.LongestText:
		problem(w, http.StatusUnprocessableEntity, "This is too long for Assist. It can take about %d lines.", assist.LongestText/40)
		return
	case len(in.Ask) > assist.LongestAsk || len(in.Problem) > assist.LongestAsk || len(strings.Join(in.Set, "")) > assist.LongestAsk:
		problem(w, http.StatusUnprocessableEntity, "Ask for less at once.")
		return
	}
	minor := -1
	if live := s.Config.Live(r.Context()); live != nil {
		q.Version, minor = live.Version, live.Minor
	}
	if in.Preview {
		text, m := q.Question()
		reply(w, http.StatusOK, map[string]any{"question": text, "masked": m.Count()})
		return
	}
	if strings.TrimSpace(in.Ask) == "" {
		problem(w, http.StatusUnprocessableEntity, "Say what you want first.")
		return
	}
	ctx, cancel := detached(r, 95*time.Second)
	defer cancel()
	got, err := assist.Suggest(ctx, *a, q)
	if err != nil {
		assistFailed(w, err)
		return
	}
	out := suggestion{Note: got.Note, Result: got.Result, Model: a.Model}
	if out.Result != "" {
		if err := in.check(out.Result, minor); err != nil {
			problem(w, http.StatusUnprocessableEntity, "Assist's suggestion wouldn't work in Traefik, so it isn't shown. %s Ask again in other words.", sentence(err))
			return
		}
		if in.Part == "rule" {
			proto, _, _ := strings.Cut(in.Kind, "/")
			out.Addresses = traefik.ParseRule(proto, out.Result)
		}
	}
	reply(w, http.StatusOK, out)
}
