package yamledit

import (
	"errors"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func sample(t *testing.T) string {
	b, err := os.ReadFile("testdata/sample.yml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func at(t *testing.T, n *yaml.Node, path ...string) *yaml.Node {
	for _, p := range path {
		i := Find(n, p, false)
		if i < 0 {
			t.Fatalf("no %s", p)
		}
		n = n.Content[i]
	}
	return n
}

func change(t *testing.T, src string, f func(root *yaml.Node)) (string, error) {
	t.Helper()
	root, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	w := Clone(root)
	if w == nil {
		w = NewMap()
	}
	f(w)
	out, err := Apply([]byte(src), w)
	return string(out), err
}

func node(t *testing.T, v any) *yaml.Node {
	n, err := Node(v)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOnlyTheEditedLinesChange(t *testing.T) {
	src := sample(t)
	cases := []struct {
		name string
		edit func(*yaml.Node)
		want string
	}{
		{"rule", func(r *yaml.Node) { Put(at(t, r, "http", "routers", "shop"), "rule", node(t, "Host(`new.example`)")) },
			strings.Replace(src, "\"Host(`harbour.example`) || Host(`www.harbour.example`)\"", "\"Host(`new.example`)\"", 1)},
		{"value with a trailing comment", func(r *yaml.Node) { Put(at(t, r, "http", "routers", "shop"), "service", node(t, "other")) },
			strings.Replace(src, "service: shop-web   # the old one", "service: other   # the old one", 1)},
		{"flow mapping", func(r *yaml.Node) {
			Put(at(t, r, "http", "routers", "shop"), "tls", node(t, map[string]any{"certResolver": "dns"}))
		}, strings.Replace(src, "{certResolver: letsencrypt}", "{certResolver: dns}", 1)},
		{"multi-line value", func(r *yaml.Node) { Put(at(t, r, "http", "routers", "legacy"), "rule", node(t, "Host(`x`)")) },
			strings.Replace(src, "rule: >-\n        Host(`old.harbour.example`) &&\n        PathPrefix(`/v1`)\n", "rule: Host(`x`)\n", 1)},
		{"list keeps item comments", func(r *yaml.Node) {
			Put(at(t, r, "http", "middlewares", "office-only", "ipAllowList"), "sourceRange", node(t, []string{"10.0.0.0/8", "1.1.1.1/32"}))
		}, strings.Replace(src, "          - \"10.0.0.0/8\"      # LAN\n          - \"203.0.113.40/32\" # VPN\n", "          - \"10.0.0.0/8\" # LAN\n          - 1.1.1.1/32\n", 1)},
		{"new key", func(r *yaml.Node) { Put(at(t, r, "http", "routers", "shop"), "priority", node(t, 5)) },
			strings.Replace(src, "      tls: {certResolver: letsencrypt}\n", "      tls: {certResolver: letsencrypt}\n      priority: 5\n", 1)},
		{"delete", func(r *yaml.Node) {
			m := at(t, r, "http", "routers")
			Remove(m, Find(m, "legacy", false))
		}, strings.Replace(src, "    legacy:\n      rule: >-\n        Host(`old.harbour.example`) &&\n        PathPrefix(`/v1`)\n      service: shop-api\n      tls: *tls\n", "", 1)},
		{"delete first entry", func(r *yaml.Node) {
			m := at(t, r, "http", "middlewares")
			Remove(m, Find(m, "office-only", false))
			Put(m, "z", node(t, map[string]any{"compress": map[string]any{}}))
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := change(t, src, c.edit)
			if err != nil {
				t.Fatal(err)
			}
			if c.want != "" && got != c.want {
				t.Fatalf("got:\n%s\nwant:\n%s", got, c.want)
			}
			// The same edit on a Windows file keeps its line endings.
			win, err := change(t, strings.ReplaceAll(src, "\n", "\r\n"), c.edit)
			if err != nil || strings.ReplaceAll(win, "\r\n", "\n") != got || strings.Count(win, "\n") != strings.Count(win, "\r\n") {
				t.Fatalf("CRLF: %v", err)
			}
		})
	}
}

func TestSharedAnchorIsRefused(t *testing.T) {
	_, err := change(t, sample(t), func(r *yaml.Node) {
		Put(at(t, r, "http", "routers", "shop-api", "tls"), "options", node(t, "default"))
	})
	if !errors.Is(err, ErrShared) {
		t.Fatalf("got %v", err)
	}
}

func TestEmptyAndCommentOnlyFiles(t *testing.T) {
	for _, src := range []string{"", "# mine\n", "# no newline"} {
		got, err := change(t, src, func(r *yaml.Node) { Put(r, "a", node(t, 1)) })
		if err != nil || !strings.HasSuffix(got, "a: 1\n") || !strings.HasPrefix(got, src) {
			t.Fatalf("%q -> %q %v", src, got, err)
		}
	}
	got, err := change(t, "# keep\na: 1\n", func(r *yaml.Node) { r.Content = nil })
	if err != nil || got != "# keep\n" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestLiteralBlockEndingInHash(t *testing.T) {
	src := "a:\n  text: |\n    one\n    # not a comment\n  b: 1\nc: 2\n"
	got, err := change(t, src, func(r *yaml.Node) { Put(at(t, r, "a"), "text", node(t, "x")) })
	if err != nil {
		t.Fatal(err)
	}
	if !means(got, map[string]any{"a": map[string]any{"text": "x", "b": 1}, "c": 2}) {
		t.Fatal(got)
	}
}

// Any single-key edit anywhere must keep the meaning of everything else.
func FuzzApply(f *testing.F) {
	b, _ := os.ReadFile("testdata/sample.yml")
	f.Add(string(b), "service", "x: # y")
	f.Add("a: {b: [1, 2]}\n", "b", "- z")
	f.Fuzz(func(t *testing.T, src, key, val string) {
		root, err := Parse([]byte(src))
		if err != nil || root == nil || root.Kind != yaml.MappingNode {
			return
		}
		w := Clone(root)
		Put(w, key, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: val})
		goal, err := Value(w)
		if err != nil {
			return
		}
		out, err := Apply([]byte(src), w)
		if err == nil && !means(string(out), goal) {
			t.Fatalf("%q\n->\n%q", src, out)
		}
	})
}

func TestSameNumber(t *testing.T) {
	// 31536000 comes back from JSON as a float.
	if !Same(map[string]any{"stsSeconds": 31536000}, map[string]any{"stsSeconds": 31536000.0}) || Same(1, 1.5) {
		t.Fatal("numbers compared wrongly")
	}
}
