package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/aaronburt/traefik-manager/internal/store"
)

func TestPolicies(t *testing.T) {
	s, h, c := setup(t)
	w := httptest.NewRecorder()
	if err := s.start(w, visitor(), "1"); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(h.URL)
	c.Jar.SetCookies(u, w.Result().Cookies())
	call := func(method, path, body string) (int, string) {
		r, _ := http.NewRequest(method, h.URL+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		res, err := c.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	for _, bad := range []string{
		`{"all":true,"local":true}`, `{"name":"x","all":true}`, `{"name":"x","local":true}`,
		`{"name":"x","local":true,"routes":["app"]}`, `{"name":"x","all":true,"middlewares":[""]}`,
	} {
		if got, _ := call("POST", "/api/policies", bad); got != 422 {
			t.Errorf("%s: %d", bad, got)
		}
	}
	got, body := call("POST", "/api/policies", `{"name":" Private ","routes":["http/b","http/a","http/a"],"middlewares":["authelia@file"]}`)
	var made struct{ ID string }
	_ = json.Unmarshal([]byte(body), &made)
	if got != 201 || made.ID == "" {
		t.Fatal(got, body)
	}
	if _, body = call("GET", "/api/policies", ""); !strings.Contains(body, `"on":true`) || !strings.Contains(body, `"name":"Private","all":false,"routes":["http/a","http/b"],"middlewares":["authelia"]`) {
		t.Fatal(body)
	}
	if got, body = call("PUT", "/api/policies", `{"on":false}`); got != 204 || !s.Store.Get().PoliciesOff {
		t.Fatal(got, body)
	}
	if got, _ = call("PUT", "/api/policies/none", `{"name":"x","all":true,"local":true}`); got != 422 {
		t.Fatal(got)
	}
	if got, _ = call("PUT", "/api/policies/"+made.ID, `{"name":"x","all":true,"local":true}`); got != 204 || !s.Store.Get().Policies[0].Local {
		t.Fatal(got)
	}
	if _, body = call("GET", "/api/policies", ""); !strings.Contains(body, `"routes":[],"middlewares":[]`) {
		t.Fatal("empty lists have to be lists:", body)
	}
	_ = s.Store.Update(func(d *store.Data) error { d.People[0].Role = store.Viewer; return nil })
	if got, _ = call("DELETE", "/api/policies/"+made.ID, ""); got != 403 {
		t.Fatal("a viewer removed a policy:", got)
	}
	_ = s.Store.Update(func(d *store.Data) error { d.People[0].Role = store.Admin; return nil })
	if got, _ = call("DELETE", "/api/policies/"+made.ID, ""); got != 204 || len(s.Store.Get().Policies) != 0 {
		t.Fatal(got)
	}
}
