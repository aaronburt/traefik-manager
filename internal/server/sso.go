package server

import (
	"context"
	"crypto/subtle"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/aaronburt/traefik-manager/internal/auth"
	"github.com/aaronburt/traefik-manager/internal/store"
)

type ssoState struct {
	nonce, verifier string
	until           time.Time
}

func (s *Server) callback() string {
	return strings.TrimSuffix(s.PublicURL.String(), "/") + "/auth/callback"
}

func (s *Server) provider(ctx context.Context, c store.SSO) (*oidc.Provider, *oauth2.Config, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	p, err := oidc.NewProvider(ctx, c.Issuer)
	if err != nil {
		return nil, nil, err
	}
	return p, &oauth2.Config{ClientID: c.ClientID, ClientSecret: c.Secret, Endpoint: p.Endpoint(), RedirectURL: s.callback(), Scopes: []string{oidc.ScopeOpenID, "email", "profile"}}, nil
}

func (s *Server) stateCookie() string {
	if s.PublicURL.Scheme == "https" {
		return "__Host-sso"
	}
	return "sso"
}

func (s *Server) ssoStart(w http.ResponseWriter, r *http.Request) {
	c := s.Store.Get().SSO
	if !c.On {
		problem(w, http.StatusNotFound, "Single sign-on is off.")
		return
	}
	_, o, err := s.provider(r.Context(), c)
	if err != nil {
		s.ssoFailed(w, r, "provider", err)
		return
	}
	state := auth.Token()
	x := ssoState{auth.Token(), oauth2.GenerateVerifier(), s.Now().Add(10 * time.Minute)}
	s.mu.Lock()
	for k, v := range s.sso {
		if s.Now().After(v.until) {
			delete(s.sso, k)
		}
	}
	full := len(s.sso) >= 10_000
	if !full {
		s.sso[state] = x
	}
	s.mu.Unlock()
	if full {
		problem(w, http.StatusTooManyRequests, "Too many sign-ins at once. Try again in a few minutes.")
		return
	}
	http.SetCookie(w, s.cookie(s.stateCookie(), state, 600, http.SameSiteLaxMode))
	http.Redirect(w, r, o.AuthCodeURL(state, oidc.Nonce(x.nonce), oauth2.S256ChallengeOption(x.verifier)), http.StatusFound)
}

func (s *Server) ssoFailed(w http.ResponseWriter, r *http.Request, why string, err error) {
	logSSO(why, err)
	http.Redirect(w, r, "/#sign-in-failed-"+why, http.StatusFound)
}

func (s *Server) ssoCallback(w http.ResponseWriter, r *http.Request) {
	c := s.Store.Get().SSO
	state := r.URL.Query().Get("state")
	ck, err := r.Cookie(s.stateCookie())
	http.SetCookie(w, s.cookie(s.stateCookie(), "", -1, http.SameSiteLaxMode))
	s.mu.Lock()
	x, ok := s.sso[state]
	delete(s.sso, state)
	s.mu.Unlock()
	if !c.On || !ok || err != nil || subtle.ConstantTimeCompare([]byte(ck.Value), []byte(state)) != 1 || s.Now().After(x.until) {
		s.ssoFailed(w, r, "expired", err)
		return
	}
	p, o, err := s.provider(r.Context(), c)
	if err != nil {
		s.ssoFailed(w, r, "provider", err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	tok, err := o.Exchange(ctx, r.URL.Query().Get("code"), oauth2.VerifierOption(x.verifier))
	if err != nil {
		s.ssoFailed(w, r, "provider", err)
		return
	}
	raw, _ := tok.Extra("id_token").(string)
	id, err := p.Verifier(&oidc.Config{ClientID: c.ClientID, Now: s.Now}).Verify(ctx, raw)
	if err != nil || id.Nonce != x.nonce {
		s.ssoFailed(w, r, "provider", err)
		return
	}
	var claims struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
	}
	if err := id.Claims(&claims); err != nil || claims.Email == "" || !claims.Verified {
		s.ssoFailed(w, r, "email", err)
		return
	}
	// Single sign-on only opens accounts that an admin has added.
	people := s.Store.Get().People
	i := slices.IndexFunc(people, func(p store.Person) bool { return strings.EqualFold(p.Email, claims.Email) })
	if i < 0 {
		s.ssoFailed(w, r, "unknown", nil)
		return
	}
	if err := s.start(w, people[i].ID); err != nil {
		fail(w, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusFound)
}
