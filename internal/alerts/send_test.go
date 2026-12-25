package alerts

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aaronburt/traefik-manager/internal/store"
)

func TestFormats(t *testing.T) {
	var body string
	var header http.Header
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		b, _ := io.ReadAll(r.Body)
		body, header = string(b), r.Header
	}))
	defer h.Close()
	m := Message{Status: "problem", Level: Critical, Title: "All @everyone servers are down", Text: "why"}
	send := func(format string) {
		if err := Send(context.Background(), store.Webhook{Format: format, URL: h.URL, Token: "tk"}, m); err != nil {
			t.Fatal(err)
		}
	}
	send(Discord)
	if !strings.Contains(body, `"allowed_mentions":{"parse":[]}`) || !strings.Contains(body, `"embeds"`) || header.Get("Authorization") != "" {
		t.Fatal(body, header)
	}
	send(Ntfy)
	if body != "why" || header.Get("Title") != m.Title || header.Get("Priority") != "5" || header.Get("Authorization") != "Bearer tk" {
		t.Fatal(body, header)
	}
	send(JSON)
	if !strings.Contains(body, `"severity":"critical"`) {
		t.Fatal(body)
	}
	err := Send(context.Background(), store.Webhook{Format: JSON, URL: h.URL + "/moved"}, m)
	if err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatal(err)
	}
	err = Send(context.Background(), store.Webhook{Format: JSON, URL: "http://127.0.0.1:1/private-path"}, m)
	if err == nil || strings.Contains(err.Error(), "private-path") {
		t.Fatal(err)
	}
}
