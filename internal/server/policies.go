package server

import (
	"net/http"
	"slices"
	"strings"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/store"
)

const maxPolicies = 50

type policyState struct {
	On    bool           `json:"on"`
	Rules []store.Policy `json:"rules"`
}

func (s *Server) policies() policyState {
	d := s.Store.Get()
	return policyState{!d.PoliciesOff, append([]store.Policy{}, d.Policies...)}
}

func (s *Server) listPolicies(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	reply(w, 200, s.policies())
}

func (s *Server) switchPolicies(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct{ On *bool }
	if !read(w, r, &in) {
		return
	}
	if in.On == nil {
		problem(w, http.StatusUnprocessableEntity, "Say whether policies are on.")
		return
	}
	s.edit(w, func(d *store.Data) string {
		d.PoliciesOff = !*in.On
		return ""
	}, none(w))
}

type policyInput struct {
	Name        string   `json:"name"`
	All         bool     `json:"all"`
	Routes      []string `json:"routes"`
	Middlewares []string `json:"middlewares"`
	Local       bool     `json:"local"`
}

func tidy(l []string) []string {
	return append([]string{}, slices.Compact(slices.Sorted(slices.Values(l)))...)
}

func (in policyInput) policy(id string) (store.Policy, string) {
	p := store.Policy{ID: id, Name: strings.TrimSpace(in.Name), All: in.All, Routes: tidy(in.Routes), Local: in.Local}
	for _, m := range in.Middlewares {
		p.Middlewares = append(p.Middlewares, strings.TrimSuffix(m, "@file"))
	}
	p.Middlewares = tidy(p.Middlewares)
	switch {
	case p.Name == "":
		return p, "Enter a name."
	case len([]rune(p.Name)) > 60:
		return p, "Use a shorter name."
	case slices.Contains(p.Middlewares, ""):
		return p, "A middleware has no name."
	case slices.ContainsFunc(p.Routes, func(r string) bool {
		proto, name, _ := strings.Cut(r, "/")
		return name == "" || proto != "http" && proto != "tcp" && proto != "udp"
	}):
		return p, "Write each route as http/name, tcp/name or udp/name."
	case !p.All && len(p.Routes) == 0:
		return p, "Choose at least one route."
	case !p.Local && len(p.Middlewares) == 0:
		return p, "Choose what the routes need."
	}
	return p, ""
}

func (s *Server) readPolicy(w http.ResponseWriter, r *http.Request, id string) (store.Policy, bool) {
	var in policyInput
	if !read(w, r, &in) {
		return store.Policy{}, false
	}
	p, why := in.policy(id)
	if why != "" {
		problem(w, http.StatusUnprocessableEntity, "%s", why)
	}
	return p, why == ""
}

func (s *Server) addPolicy(w http.ResponseWriter, r *http.Request, _ store.Person) {
	p, ok := s.readPolicy(w, r, auth.Token()[:16])
	if !ok {
		return
	}
	s.edit(w, func(d *store.Data) string {
		if len(d.Policies) >= maxPolicies {
			return "Remove a policy first. There can be 50."
		}
		d.Policies = append(d.Policies, p)
		return ""
	}, func() { reply(w, http.StatusCreated, map[string]string{"id": p.ID}) })
}

const noPolicy = "That policy no longer exists."

func (s *Server) changePolicy(w http.ResponseWriter, r *http.Request, _ store.Person) {
	p, ok := s.readPolicy(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	s.edit(w, func(d *store.Data) string {
		i := slices.IndexFunc(d.Policies, func(x store.Policy) bool { return x.ID == p.ID })
		if i < 0 {
			return noPolicy
		}
		d.Policies[i] = p
		return ""
	}, none(w))
}

func (s *Server) removePolicy(w http.ResponseWriter, r *http.Request, _ store.Person) {
	s.edit(w, func(d *store.Data) string {
		n := len(d.Policies)
		d.Policies = slices.DeleteFunc(d.Policies, func(x store.Policy) bool { return x.ID == r.PathValue("id") })
		if len(d.Policies) == n {
			return noPolicy
		}
		return ""
	}, none(w))
}

func (s *Server) checkPolicy(w http.ResponseWriter, r *http.Request, _ store.Person) {
	p, ok := s.readPolicy(w, r, "")
	if !ok {
		return
	}
	v, err := s.look(r)
	if err != nil {
		fail(w, err)
		return
	}
	if v.live == nil {
		problem(w, http.StatusUnprocessableEntity, "Traefik can't be reached, so routes can't be checked.")
		return
	}
	v.policies = []store.Policy{p}
	reply(w, 200, map[string]any{"breaches": v.judged()})
}
