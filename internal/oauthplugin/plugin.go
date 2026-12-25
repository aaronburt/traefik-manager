// Package oauthplugin signs people in with an OpenID Connect provider. It
// answers the calls in package plugin and keeps nothing.
package oauthplugin

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/aaronburt/traefik-manager/internal/plugin"
)

// Version is shown in the manager's list of plugins.
const Version = "1.0.0"

var manifest = plugin.Manifest{
	Protocol: plugin.Protocol,
	Name:     "OAuth sign-in",
	Type:     plugin.SignIn,
	Version:  Version,
	Button:   "Sign in with single sign-on",
	Fields: []plugin.Field{
		{Key: "issuer", Label: "Provider address (issuer URL)", Kind: "url", Required: true},
		{Key: "clientId", Label: "Client ID", Kind: "text", Required: true},
		{Key: "clientSecret", Label: "Client secret", Kind: "secret"},
	},
}

func provider(ctx context.Context, s map[string]string, redirect string) (*oidc.Provider, *oauth2.Config, error) {
	p, err := oidc.NewProvider(ctx, s["issuer"])
	if err != nil {
		return nil, nil, err
	}
	return p, &oauth2.Config{ClientID: s["clientId"], ClientSecret: s["clientSecret"], Endpoint: p.Endpoint(), RedirectURL: redirect, Scopes: []string{oidc.ScopeOpenID, "email", "profile"}}, nil
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// handle reads the request's JSON and gives the provider calls a time limit.
func handle[T any](f func(context.Context, http.ResponseWriter, T)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in T
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in); err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "The request is not valid."})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		f(ctx, w, in)
	}
}

// Handler answers the manager. now is the clock that tokens are checked against.
func Handler(now func() time.Time) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /plugin", func(w http.ResponseWriter, _ *http.Request) { reply(w, 200, manifest) })

	mux.HandleFunc("POST /check", handle(func(ctx context.Context, w http.ResponseWriter, in plugin.CheckRequest) {
		refuse := func(why string) { reply(w, http.StatusUnprocessableEntity, map[string]string{"error": why}) }
		u, err := url.Parse(in.Settings["issuer"])
		if err != nil || u.Scheme != "https" || u.Host == "" || in.Settings["clientId"] == "" {
			refuse("Enter the provider address, starting with https://, and the client ID.")
			return
		}
		if _, _, err := provider(ctx, in.Settings, ""); err != nil {
			refuse("The provider did not answer as expected: " + err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("POST /sign-in/start", handle(func(ctx context.Context, w http.ResponseWriter, in plugin.StartRequest) {
		_, o, err := provider(ctx, in.Settings, in.RedirectURL)
		if err != nil {
			slog.Warn("the provider did not answer", "error", err)
			reply(w, http.StatusBadGateway, map[string]string{"error": "The provider did not answer."})
			return
		}
		nonce, verifier := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
		reply(w, 200, plugin.StartResponse{
			URL:  o.AuthCodeURL(in.State, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)),
			Data: map[string]string{"nonce": nonce, "verifier": verifier},
		})
	}))

	mux.HandleFunc("POST /sign-in/finish", handle(func(ctx context.Context, w http.ResponseWriter, in plugin.FinishRequest) {
		failed := func(why string, err error) {
			slog.Warn("single sign-on failed", "why", why, "error", err)
			reply(w, 200, plugin.FinishResponse{Failure: why})
		}
		p, o, err := provider(ctx, in.Settings, in.RedirectURL)
		if err != nil {
			failed(plugin.FailedProvider, err)
			return
		}
		tok, err := o.Exchange(ctx, in.Query["code"], oauth2.VerifierOption(in.Data["verifier"]))
		if err != nil {
			failed(plugin.FailedProvider, err)
			return
		}
		raw, _ := tok.Extra("id_token").(string)
		id, err := p.Verifier(&oidc.Config{ClientID: in.Settings["clientId"], Now: now}).Verify(ctx, raw)
		if err != nil || in.Data["nonce"] == "" || id.Nonce != in.Data["nonce"] {
			failed(plugin.FailedProvider, err)
			return
		}
		var claims struct {
			Email    string `json:"email"`
			Verified bool   `json:"email_verified"`
		}
		if err := id.Claims(&claims); err != nil || claims.Email == "" || !claims.Verified {
			failed(plugin.FailedEmail, err)
			return
		}
		reply(w, 200, plugin.FinishResponse{Email: claims.Email})
	}))
	return mux
}
