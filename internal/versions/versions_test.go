package versions

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func add(t *testing.T, r *Repo, files map[string]string, keep map[string]string, v Version) Version {
	t.Helper()
	all := map[string][]byte{}
	for n, c := range files {
		all[n] = []byte(c)
	}
	if v.At.IsZero() {
		v.At = time.Now()
	}
	out, err := r.Add(all, keep, v)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func content(t *testing.T, r *Repo, id string) map[string]string {
	t.Helper()
	files, err := r.Files(id)
	if err != nil {
		t.Fatal(err)
	}
	for n, h := range files {
		b, err := r.Read(h)
		if err != nil {
			t.Fatal(err)
		}
		files[n] = string(b)
	}
	return files
}

func TestVersionsSurviveReopening(t *testing.T) {
	r := &Repo{Path: filepath.Join(t.TempDir(), "versions.git")}
	if l, err := r.List(); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
	one := add(t, r, map[string]string{"traefik.yml": "a: 1\n", "dynamic/a.yml": "x", "dynamic/a/b.yml": "y", "dynamic/a-b.yml": "z"}, nil, Version{How: First})
	kept := map[string]string{"traefik.yml": Hash([]byte("a: 1\n"))}
	two := add(t, r, map[string]string{"dynamic/a.yml": "x2"}, kept, Version{How: Apply, By: "Sam <sam>\n", Left: []string{"traefik.yml"}, Items: []Item{{Kind: "http/routers", Name: "a", Action: "added"}}})
	r = &Repo{Path: r.Path}
	l, err := r.List()
	if err != nil || len(l) != 2 || l[0].ID != two.ID || l[1].ID != one.ID {
		t.Fatal(l, err)
	}
	if l[0].By != "Sam <sam>\n" || l[0].Items[0].Name != "a" || l[0].Left[0] != "traefik.yml" || l[1].How != First {
		t.Fatalf("%+v", l)
	}
	if got := fmt.Sprint(content(t, r, one.ID)); got != "map[dynamic/a-b.yml:z dynamic/a.yml:x dynamic/a/b.yml:y traefik.yml:a: 1\n]" {
		t.Fatal(got)
	}
	if got := fmt.Sprint(content(t, r, two.ID)); got != "map[dynamic/a.yml:x2 traefik.yml:a: 1\n]" {
		t.Fatal(got)
	}
	if v, p, err := r.Get(two.ID); err != nil || v.ID != two.ID || p.ID != one.ID {
		t.Fatal(v, p, err)
	}
	if _, _, err := r.Get("nope"); err != ErrGone {
		t.Fatal(err)
	}
	if st, _ := os.Stat(r.Path); st.Mode().Perm() != 0o700 {
		t.Fatal(st.Mode())
	}
	if git, err := exec.LookPath("git"); err == nil {
		out, err := exec.Command(git, "--git-dir", r.Path, "fsck", "--strict", "--no-dangling").CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		out, _ = exec.Command(git, "--git-dir", r.Path, "log", "--format=%an|%ae|%s").CombinedOutput()
		if want := "Sam  sam||a added\nTraefik Manager||First version\n"; string(out) != want {
			t.Fatalf("%q", out)
		}
	}
	if err := r.Clear(); err != nil {
		t.Fatal(err)
	}
	if l, err := r.List(); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
}

func TestTidyKeepsEveryVersion(t *testing.T) {
	r := &Repo{Path: filepath.Join(t.TempDir(), "versions.git")}
	var big strings.Builder
	for range 4000 {
		fmt.Fprintf(&big, "- 10.%d.%d.0/24\n", rand.IntN(256), rand.IntN(256))
	}
	size := func() (n int64) {
		_ = filepath.Walk(r.Path, func(_ string, st os.FileInfo, _ error) error {
			if !st.IsDir() {
				n += st.Size()
			}
			return nil
		})
		return n
	}
	for round := range 2 {
		var ids []string
		for i := range 130 {
			ids = append(ids, add(t, r, map[string]string{"dynamic/big.yml": fmt.Sprintf("%s- %d.%d\n", big.String(), round, i)}, nil, Version{How: Apply}).ID)
		}
		before := size()
		if err := r.Tidy(); err != nil {
			t.Fatal(err)
		}
		if after := size(); after > before/10 {
			t.Fatalf("still %d of %d bytes", after, before)
		}
		packs, _ := filepath.Glob(filepath.Join(r.Path, "objects/pack/*.pack"))
		if len(packs) != 1 {
			t.Fatal(packs)
		}
		r = &Repo{Path: r.Path}
		if l, err := r.List(); err != nil || len(l) != 130*(round+1) {
			t.Fatal(len(l), err)
		}
		for i, id := range ids {
			if got := content(t, r, id)["dynamic/big.yml"]; !strings.HasSuffix(got, fmt.Sprintf("- %d.%d\n", round, i)) || !strings.HasPrefix(got, big.String()) {
				t.Fatal("version", i, "changed")
			}
		}
	}
}
