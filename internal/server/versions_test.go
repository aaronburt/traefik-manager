package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/versions"
)

func TestVersionsThroughTheAPI(t *testing.T) {
	s, h, _ := setup(t)
	s.Config.DefaultFile = "manager.yml"
	s.Config.Versions = &versions.Repo{Path: filepath.Join(t.TempDir(), "versions.git")}
	list := "http:\n  middlewares:\n    geo:\n      ipAllowList:\n        sourceRange:\n"
	for i := range 300 {
		list += fmt.Sprintf("          - 10.0.%d.0/24\n", i%250)
	}
	if err := os.WriteFile(filepath.Join(s.Config.Dir, "geo.yml"), []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = s.Store.Update(func(d *store.Data) error {
		d.People = append(d.People, store.Person{ID: "2", Name: "Vi", Email: "vi@x.example", Role: store.Viewer})
		return nil
	})
	u, _ := url.Parse(h.URL)
	client := func(id string) *http.Client {
		w := httptest.NewRecorder()
		if err := s.start(w, visitor(), id); err != nil {
			t.Fatal(err)
		}
		j, _ := cookiejar.New(nil)
		j.SetCookies(u, w.Result().Cookies())
		return &http.Client{Jar: j}
	}
	admin, viewer := client("1"), client("2")
	call := func(c *http.Client, method, path, body string, want int, out any) string {
		t.Helper()
		req, _ := http.NewRequest(method, h.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, b)
		}
		if out != nil {
			if err := json.Unmarshal(b, out); err != nil {
				t.Fatal(err)
			}
		}
		return string(b)
	}
	call(admin, "POST", "/api/config/http/services/app", `{"definition":{"loadBalancer":{"servers":[{"url":"http://a"}]}}}`, 200, nil)
	call(admin, "POST", "/api/apply", "", 200, nil)
	call(admin, "PUT", "/api/config/http/services/app", `{"definition":{"loadBalancer":{"servers":[{"url":"http://b"}]}}}`, 200, nil)
	call(admin, "PUT", "/api/config/http/middlewares/geo", `{"yaml":"ipAllowList:\n  sourceRange: [10.0.0.0/8]\n"}`, 200, nil)
	call(admin, "POST", "/api/apply", "", 200, nil)

	var all struct {
		On       bool
		Live     string
		Versions []versions.Version
	}
	call(admin, "GET", "/api/versions", "", 200, &all)
	if !all.On || len(all.Versions) != 3 || all.Live != all.Versions[0].ID || all.Versions[0].By != "Sam" || len(all.Versions[0].Items) != 2 {
		t.Fatalf("%+v", all)
	}
	type page struct {
		Live    bool
		Changes []struct {
			Name  string
			Lines [][2]string
			Undo  bool
		}
	}
	var v page
	newest, oldest := "/api/versions/"+all.Versions[0].ID, "/api/versions/"+all.Versions[2].ID
	if body := call(admin, "GET", newest, "", 200, &v); len(body) > 5000 {
		t.Fatal("a long list was sent whole:", len(body))
	}
	if !v.Live || len(v.Changes) != 2 || v.Changes[0].Name != "app" || !v.Changes[0].Undo {
		t.Fatalf("%+v", v)
	}
	if got := fmt.Sprint(v.Changes[0].Lines); !strings.Contains(got, "[-           - url: http://a] [+           - url: http://b]") || !strings.HasPrefix(got, "[[  http:] [    services:]") {
		t.Fatal(got)
	}
	call(admin, "POST", newest+"/put-back", `{"kind":"http/services","name":"app","before":true}`, 204, nil)
	call(admin, "GET", newest, "", 200, &v)
	if v.Changes[0].Undo {
		t.Fatal("it can be undone twice")
	}
	var item struct{ Versions []map[string]any }
	call(admin, "GET", "/api/config/http/services/app/versions", "", 200, &item)
	if len(item.Versions) != 2 || item.Versions[0]["live"] != true {
		t.Fatalf("%+v", item)
	}
	var plan struct{ page }
	call(admin, "GET", oldest+"/restore", "", 200, &plan)
	if len(plan.Changes) != 2 {
		t.Fatalf("%+v", plan)
	}
	call(admin, "POST", oldest+"/restore", "", 200, nil)
	if b, _ := os.ReadFile(filepath.Join(s.Config.Dir, "geo.yml")); string(b) != list {
		t.Fatal("the file is not back to what it was")
	}
	call(admin, "PUT", "/api/settings/versions", `{"on":true,"left":["dynamic/geo.yml"]}`, 200, nil)
	if got := call(admin, "GET", "/api/settings/versions", "", 200, nil); !strings.Contains(got, `"name":"geo.yml","size":`) || !strings.Contains(got, `"count":4`) {
		t.Fatal(got)
	}
	for _, x := range [][2]string{{"GET", "/api/versions"}, {"DELETE", "/api/versions"}, {"GET", newest}, {"GET", newest + "/restore"}, {"POST", newest + "/restore"}, {"POST", newest + "/put-back"}, {"GET", "/api/config/http/services/app/versions"}, {"GET", "/api/settings/versions"}, {"PUT", "/api/settings/versions"}} {
		call(viewer, x[0], x[1], "{}", 403, nil)
	}
	call(admin, "DELETE", "/api/versions", "", 204, nil)
	call(admin, "GET", newest, "", 409, nil)
}

func TestLineDiffKeepsItShort(t *testing.T) {
	a := strings.Split("1 2 3 4 5 6 7 8 9 10 11 12", " ")
	b := append([]string{}, a...)
	b[6] = "x"
	got := fmt.Sprint(lineDiff(strings.Join(a, "\n")+"\n", strings.Join(b, "\n")+"\n", 3))
	if want := "[[  … 3 unchanged lines] [  4] [  5] [  6] [- 7] [+ x] [  8] [  9] [  10] [  … 2 unchanged lines]]"; got != want {
		t.Fatal(got)
	}
	if got := lineDiff("", strings.Repeat("line\n", 1000), 3); len(got) != mostLines+1 || got[mostLines][1] != "… 600 more lines" {
		t.Fatal(len(got), got[len(got)-1])
	}
}
