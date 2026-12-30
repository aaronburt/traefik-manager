package server

import (
	"net/http"
	"testing"
)

func TestVisitorDetailsNeedASignIn(t *testing.T) {
	_, h, c := setup(t)
	for _, path := range []string{"/api/visits", "/api/visits/setup", "/api/logs/traefik", "/api/logs/requests"} {
		res, err := c.Get(h.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatal(path, res.Status)
		}
	}
}
