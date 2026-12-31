package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestLongListsAreShortened(t *testing.T) {
	list := func(n int, more ...any) map[string]any {
		var l []any
		for i := range n {
			l = append(l, fmt.Sprint(i))
		}
		return map[string]any{"ipAllowList": map[string]any{"sourceRange": append(l, more...)}}
	}
	whole := list(1000)
	got, long := brief(whole)
	l := got["ipAllowList"].(map[string]any)["sourceRange"].([]any)
	if !long || len(l) != keptOf+1 || l[keptOf] != "… 995 more" || len(whole["ipAllowList"].(map[string]any)["sourceRange"].([]any)) != 1000 {
		t.Fatal(long, l)
	}
	if !shortened(got) || shortened(whole) {
		t.Fatal("a shortened copy must be told apart")
	}
	before, after := briefChange(list(1000), list(1000, "new"))
	if s := fmt.Sprint(before, after); !strings.Contains(s, "new") || !strings.Contains(s, "… 1000 unchanged") || len(s) > 200 {
		t.Fatal(s)
	}
	before, after = briefChange(nil, list(1000))
	if s := fmt.Sprint(before, after); len(s) > 200 {
		t.Fatal(s)
	}
}

func TestSavingAShortenedListIsRefused(t *testing.T) {
	s, h, c := setup(t)
	w := httptest.NewRecorder()
	if err := s.start(w, visitor(), "1"); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(h.URL)
	c.Jar.SetCookies(u, w.Result().Cookies())
	code := post(t, c, h.URL+"/api/config/http/middlewares/block", map[string]any{"definition": map[string]any{"ipAllowList": map[string]any{"sourceRange": []any{"10.0.0.1", "… 995 more"}}}})
	if code != http.StatusUnprocessableEntity || len(s.Store.Get().Drafts) != 0 {
		t.Fatal(code)
	}
}
