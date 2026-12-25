// Package plugin is how the manager talks to a plugin, which runs in its own
// container. Plugins keep nothing: the manager stores their settings and sends
// them with each request.
//
// The only type so far is "sign-in". It proves who a person is and answers
// with their email address. The manager decides whether that person has an
// account, so a plugin can't add one. It can sign in as any existing person,
// which is why plugins are added in the compose file and not from the page.
package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Protocol is the version of the calls below.
const Protocol = 1

// SignIn is the type of a plugin that signs people in.
const SignIn = "sign-in"

// Field is one setting, which the manager shows as a form field.
type Field struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Kind     string `json:"kind"` // text, url or secret
	Required bool   `json:"required,omitempty"`
}

// Manifest answers GET /plugin.
type Manifest struct {
	Protocol int     `json:"protocol"`
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Version  string  `json:"version"`
	Button   string  `json:"button"` // on the sign-in page
	Fields   []Field `json:"fields"`
}

// CheckRequest is sent to POST /check before a plugin is turned on. It answers
// 204, or 422 with {"error": "..."}.
type CheckRequest struct {
	Settings map[string]string `json:"settings"`
}

// StartRequest is sent to POST /sign-in/start.
type StartRequest struct {
	Settings    map[string]string `json:"settings"`
	RedirectURL string            `json:"redirectUrl"` // where the provider sends the person back
	State       string            `json:"state"`       // has to come back with them as ?state=
}

// StartResponse says where to send the person. Data is held by the manager
// and returned to the plugin when they come back.
type StartResponse struct {
	URL  string            `json:"url"`
	Data map[string]string `json:"data"`
}

// FinishRequest is sent to POST /sign-in/finish.
type FinishRequest struct {
	Settings    map[string]string `json:"settings"`
	RedirectURL string            `json:"redirectUrl"`
	Query       map[string]string `json:"query"` // what the provider sent back
	Data        map[string]string `json:"data"`
}

// The reasons a sign-in can fail.
const (
	FailedProvider = "provider" // the provider did not answer as expected
	FailedEmail    = "email"    // there is no verified email address
)

// FinishResponse holds a verified email address, or why there is none.
type FinishResponse struct {
	Email   string `json:"email,omitempty"`
	Failure string `json:"failure,omitempty"`
}

// Plugin is one plugin named in the manager's configuration.
type Plugin struct {
	ID  string
	URL string
}

var id = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// Parse reads a list such as "oauth=http://oauth:9100".
func Parse(list string) ([]Plugin, error) {
	var out []Plugin
	seen := map[string]bool{}
	for _, part := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' }) {
		name, address, _ := strings.Cut(part, "=")
		u, err := url.Parse(address)
		if !id.MatchString(name) || seen[name] || err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
			return nil, fmt.Errorf("%q should look like oauth=http://oauth:9100, with a different name for each", part)
		}
		seen[name] = true
		out = append(out, Plugin{ID: name, URL: strings.TrimSuffix(address, "/")})
	}
	return out, nil
}

var client = &http.Client{
	Timeout: 30 * time.Second,
	// A plugin answers for itself. Settings are never sent on elsewhere.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Refused is a plugin's own reason for turning something down.
type Refused string

func (r Refused) Error() string { return string(r) }

func (p Plugin) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.URL+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	answer := json.NewDecoder(io.LimitReader(res.Body, 1<<18))
	if res.StatusCode == http.StatusUnprocessableEntity {
		var e struct{ Error string }
		if answer.Decode(&e) == nil && e.Error != "" {
			return Refused(e.Error)
		}
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("the plugin answered %s", res.Status)
	}
	if out == nil {
		return nil
	}
	return answer.Decode(out)
}

// Manifest asks the plugin what it is.
func (p Plugin) Manifest(ctx context.Context) (*Manifest, error) {
	m := &Manifest{}
	if err := p.call(ctx, http.MethodGet, "/plugin", nil, m); err != nil {
		return nil, err
	}
	if m.Protocol != Protocol || m.Type != SignIn {
		return nil, errors.New("this version of the manager can't use that plugin")
	}
	return m, nil
}

// Check asks whether the settings work.
func (p Plugin) Check(ctx context.Context, settings map[string]string) error {
	return p.call(ctx, http.MethodPost, "/check", CheckRequest{settings}, nil)
}

// Start begins a sign-in.
func (p Plugin) Start(ctx context.Context, in StartRequest) (out StartResponse, err error) {
	err = p.call(ctx, http.MethodPost, "/sign-in/start", in, &out)
	return out, err
}

// Finish ends a sign-in.
func (p Plugin) Finish(ctx context.Context, in FinishRequest) (out FinishResponse, err error) {
	err = p.call(ctx, http.MethodPost, "/sign-in/finish", in, &out)
	return out, err
}
