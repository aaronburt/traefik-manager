package signins

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestAttemptsAreGroupedAndKept(t *testing.T) {
	path, now := filepath.Join(t.TempDir(), "signins.json"), time.Now()
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		r.Add(Attempt{Address: "1.1.1.1", Name: "sam", Known: true, Why: "password"}, now, true)
	}
	r.Add(Attempt{Address: "1.1.1.1", Name: "sam", Known: true, Why: "blocked"}, now, true)
	r.Add(Attempt{Address: "1.1.1.1", Name: "root", Why: "blocked"}, now, true)
	r.Add(Attempt{Address: "2.2.2.2", Name: "admin", Why: "password"}, now.Add(time.Minute), true)
	r.Save(now, 30)
	if r, err = Open(path); err != nil {
		t.Fatal(err)
	}
	l := r.List(now.Add(time.Minute), 30)
	if len(l) != 3 || l[0].Name != "admin" || !l[1].Several || l[1].Known || l[1].N != 2 || l[2].N != 3 || !l[2].Known {
		t.Fatal(l)
	}
	if l := r.List(now.Add(8*24*time.Hour), 7); len(l) != 0 {
		t.Fatal("kept too long", l)
	}
}

func TestFloodStaysSmall(t *testing.T) {
	r, now := &Recorder{}, time.Now()
	for i := range 2 * most {
		r.Add(Attempt{Address: fmt.Sprint(i), Why: "password"}, now, true)
	}
	if n := len(r.List(now, 1)); n != most {
		t.Fatal(n)
	}
}

func TestBurst(t *testing.T) {
	r, now := &Recorder{}, time.Now()
	for i := range 6 {
		r.Add(Attempt{Address: fmt.Sprint(i / 4), Why: "password"}, now, false)
	}
	if n, from, busiest := r.Recent(now); n != 6 || from != 2 || busiest != "0" {
		t.Fatal(n, from, busiest)
	}
	if len(r.List(now, 30)) != 0 {
		t.Fatal("kept while turned off")
	}
	if n, _, _ := r.Recent(now.Add(Window + time.Second)); n != 0 {
		t.Fatal("the burst never ends")
	}
}
