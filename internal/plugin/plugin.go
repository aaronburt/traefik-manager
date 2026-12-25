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

const Protocol = 1

const SignIn = "sign-in"

type Field struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Required bool   `json:"required,omitempty"`
}

type Manifest struct {
	Protocol int     `json:"protocol"`
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Version  string  `json:"version"`
	Button   string  `json:"button"`
	Fields   []Field `json:"fields"`
}

type CheckRequest struct {
	Settings map[string]string `json:"settings"`
}

type StartRequest struct {
	Settings    map[string]string `json:"settings"`
	RedirectURL string            `json:"redirectUrl"`
	State       string            `json:"state"`
}

type StartResponse struct {
	URL  string            `json:"url"`
	Data map[string]string `json:"data"`
}

type FinishRequest struct {
	Settings    map[string]string `json:"settings"`
	RedirectURL string            `json:"redirectUrl"`
	Query       map[string]string `json:"query"`
	Data        map[string]string `json:"data"`
}

const (
	FailedProvider = "provider"
	FailedEmail    = "email"
)

type FinishResponse struct {
	Email   string `json:"email,omitempty"`
	Failure string `json:"failure,omitempty"`
}

type Plugin struct {
	ID  string
	URL string
}

var id = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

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
	Timeout:       30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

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

func (p Plugin) Check(ctx context.Context, settings map[string]string) error {
	return p.call(ctx, http.MethodPost, "/check", CheckRequest{settings}, nil)
}

func (p Plugin) Start(ctx context.Context, in StartRequest) (out StartResponse, err error) {
	err = p.call(ctx, http.MethodPost, "/sign-in/start", in, &out)
	return out, err
}

func (p Plugin) Finish(ctx context.Context, in FinishRequest) (out FinishResponse, err error) {
	err = p.call(ctx, http.MethodPost, "/sign-in/finish", in, &out)
	return out, err
}
