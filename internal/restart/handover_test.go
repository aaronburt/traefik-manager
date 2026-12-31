package restart

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type fakeDocker struct {
	calls   []string
	others  string
	crashes bool
	env     []any
}

func (f *fakeDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const me = `{"Id":"old","Name":"/restarter","Image":"sha256:1","State":{"Running":true},"HostConfig":{"NetworkMode":"none"},
		"Config":{"Image":"app:latest","Env":["UPDATES=true","REPLACES_CONTAINER=older"]},
		"Mounts":[{"Type":"volume","Name":"shared","Destination":"FOLDER","RW":true}]}`
	path := r.URL.Path
	if r.Method != http.MethodGet {
		f.calls = append(f.calls, r.Method+" "+path)
	}
	switch {
	case path == "/containers/json":
		w.Write([]byte(`[{"Id":"old","Names":["/restarter"],"Mounts":[{"Name":"shared","RW":true}]},{"Id":"m","Names":["/manager"],"Mounts":[{"Name":"shared","RW":true}]}` + f.others + `]`))
	case path == "/containers/old/json":
		w.Write([]byte(strings.Replace(me, "FOLDER", r.Context().Value(folderKey{}).(string), 1)))
	case path == "/containers/new/json":
		running := "true"
		if f.crashes {
			running = "false"
		}
		w.Write([]byte(`{"Id":"new","State":{"Running":` + running + `}}`))
	case path == "/containers/create":
		var in struct{ Env []any }
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.env = in.Env
		w.Write([]byte(`{"Id":"new"}`))
	case strings.HasPrefix(path, "/images/sha256:1/"):
		w.Write([]byte(`{"Id":"sha256:1"}`))
	case strings.HasPrefix(path, "/images/"):
		w.Write([]byte(`{"Id":"sha256:2"}`))
	case strings.HasPrefix(path, "/containers/restarter"):
		w.WriteHeader(http.StatusNotFound)
	}
}

type folderKey struct{}

func handOverWith(t *testing.T, f *fakeDocker, answers bool) error {
	t.Helper()
	dir := t.TempDir()
	l, err := net.Listen("unix", filepath.Join(dir, "docker"))
	if err != nil {
		t.Fatal(err)
	}
	docker := &http.Server{BaseContext: func(net.Listener) context.Context { return context.WithValue(context.Background(), folderKey{}, dir) }}
	h := newHelper(Options{Docker: filepath.Join(dir, "docker"), Traefik: "traefik", Manager: "manager", Updates: true})
	h.socket, h.me, h.name, h.failed = filepath.Join(dir, "s"), "old", "restarter", make(chan error, 2)
	h.every, h.patience = time.Millisecond, 50*time.Millisecond
	h.server = &http.Server{Handler: h.handler()}
	next := &http.Server{Handler: h.handler()}
	docker.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if answers && r.URL.Path == "/containers/new/start" {
			n, err := net.Listen("unix", h.socket+waiting)
			if err != nil {
				t.Error(err)
				return
			}
			go next.Serve(n)
		}
		f.ServeHTTP(w, r)
	})
	go docker.Serve(l)
	t.Cleanup(func() { docker.Close(); next.Close(); h.server.Close() })
	err = h.handOver(context.Background())
	if err != nil && len(f.calls) > 0 {
		if _, err := Updates(context.Background(), h.socket); err != nil {
			t.Error("the old restarter no longer answers:", err)
		}
	}
	return err
}

func TestHandOverStopsItselfOnceTheNewOneAnswers(t *testing.T) {
	f := &fakeDocker{}
	if err := handOverWith(t, f, true); err != nil {
		t.Fatal(err)
	}
	if want := []string{"POST /containers/old/rename", "POST /containers/create", "POST /containers/new/start", "POST /containers/old/stop"}; !slices.Equal(f.calls, want) {
		t.Errorf("got %q", f.calls)
	}
	if want := []any{"UPDATES=true", replacesKey + "old"}; !slices.Equal(f.env, want) {
		t.Errorf("got %q", f.env)
	}
}

func TestHandOverCarriesOnWhenTheNewOneFails(t *testing.T) {
	for _, crashes := range []bool{true, false} {
		f := &fakeDocker{crashes: crashes}
		if err := handOverWith(t, f, false); err == nil || !strings.Contains(err.Error(), "the old one carries on") {
			t.Fatal(err)
		}
		if got := f.calls[len(f.calls)-2:]; !slices.Equal(got, []string{"DELETE /containers/new", "POST /containers/old/rename"}) {
			t.Errorf("got %q", f.calls)
		}
	}
}

func TestHandOverRefusesASecondRestarter(t *testing.T) {
	f := &fakeDocker{others: `,{"Id":"x","Names":["/other"],"Mounts":[{"Name":"shared","RW":true}]}`}
	if err := handOverWith(t, f, true); err == nil || !strings.Contains(err.Error(), "other can also write") || len(f.calls) > 0 {
		t.Fatal(err, f.calls)
	}
}

func TestContainerFile(t *testing.T) {
	id := strings.Repeat("0a", 32)
	if m := containerFile.FindStringSubmatch("1 2 254:0 /var/lib/docker/containers/" + id + "/hostname /etc/hostname rw - ext4 /dev/vda rw"); m == nil || m[1] != id {
		t.Error(m)
	}
	if m := containerFile.FindStringSubmatch("1 2 254:0 /var/lib/docker/containers/" + id + "/x.log /logs/x.log rw - ext4 /dev/vda rw"); m != nil {
		t.Error(m)
	}
}
