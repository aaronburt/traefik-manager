// Package traefik holds everything the manager knows about Traefik v3. File
// decoding and rule matching use Traefik's own code, so the manager accepts
// exactly what Traefik accepts.
package traefik

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"github.com/traefik/paerser/file"
	"github.com/traefik/traefik/v3/pkg/config/dynamic"
	httpmuxer "github.com/traefik/traefik/v3/pkg/muxer/http"
	tcpmuxer "github.com/traefik/traefik/v3/pkg/muxer/tcp"
	"github.com/traefik/traefik/v3/pkg/tcp"
	"go.yaml.in/yaml/v4"
)

// LibraryMinor is the 3.x release whose code is compiled in.
const LibraryMinor = 8

// since.json lists the settings added after 3.0, with the 3.x release that
// added each one. tools/since regenerates it.
//
//go:embed since.json
var sinceJSON []byte

var since = func() map[string]int {
	m := map[string]int{}
	if err := json.Unmarshal(sinceJSON, &m); err != nil {
		panic(err)
	}
	return m
}()

var (
	notFound   = regexp.MustCompile(`^field not found, node: (.+)$`)
	standalone = regexp.MustCompile(`^(\S+) cannot be a standalone element`)
)

// Check reads a dynamic configuration file the way Traefik does. A nil error
// means Traefik loads it.
func Check(name, content string) error {
	err := file.DecodeContent(content, strings.ToLower(filepath.Ext(name)), &dynamic.Configuration{})
	if err == nil {
		return nil
	}
	if m := notFound.FindStringSubmatch(err.Error()); m != nil {
		return fmt.Errorf("Traefik has no setting called %q here", m[1])
	}
	if m := standalone.FindStringSubmatch(err.Error()); m != nil {
		return fmt.Errorf("%q is empty, which Traefik does not allow", m[1])
	}
	return err
}

// NewerSettings lists settings in the tree that Traefik 3.<minor> does not
// know yet. They would stop it from loading the whole file.
func NewerSettings(root *yaml.Node, minor int) []string {
	var out []string
	walk(root, reflect.TypeFor[dynamic.Configuration](), minor, &out)
	return out
}

func walk(n *yaml.Node, t reflect.Type, minor int, out *[]string) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if n == nil {
		return
	}
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	switch {
	case n.Kind == yaml.SequenceNode && t.Kind() == reflect.Slice:
		for _, c := range n.Content {
			walk(c, t.Elem(), minor, out)
		}
	case n.Kind == yaml.MappingNode && t.Kind() == reflect.Map:
		for i := 1; i < len(n.Content); i += 2 {
			walk(n.Content[i], t.Elem(), minor, out)
		}
	case n.Kind == yaml.MappingNode && t.Kind() == reflect.Struct:
		for i := 0; i+1 < len(n.Content); i += 2 {
			f, owner, tag, ok := field(t, n.Content[i].Value)
			if !ok {
				continue
			}
			key := filepath.Base(owner.PkgPath()) + "." + owner.Name() + "." + tag
			if v := since[key]; v > minor {
				*out = append(*out, fmt.Sprintf("%q needs Traefik 3.%d or newer", tag, v))
				continue
			}
			walk(n.Content[i+1], f.Type, minor, out)
		}
	}
}

func field(t reflect.Type, name string) (reflect.StructField, reflect.Type, string, bool) {
	for i := range t.NumField() {
		f := t.Field(i)
		tag, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		if tag == "" && f.Anonymous && f.Type.Kind() == reflect.Struct {
			if g, o, n, ok := field(f.Type, name); ok {
				return g, o, n, true
			}
		}
		if tag != "" && tag != "-" && strings.EqualFold(tag, name) {
			return f, t, tag, true
		}
	}
	return reflect.StructField{}, nil, "", false
}

var parser = func() httpmuxer.SyntaxParser {
	p, err := httpmuxer.NewSyntaxParser()
	if err != nil {
		panic(err)
	}
	return p
}()

// CheckRule reports whether Traefik can parse a router rule.
func CheckRule(proto, rule, syntax string) error {
	if strings.TrimSpace(rule) == "" {
		return fmt.Errorf("enter a rule")
	}
	var err error
	if proto == "tcp" {
		var m *tcpmuxer.Muxer
		if m, err = tcpmuxer.NewMuxer(nil); err == nil {
			err = m.AddRoute(rule, syntax, 0, "file", tcp.HandlerFunc(func(tcp.WriteCloser) {}))
		}
	} else {
		err = httpmuxer.NewMuxer(parser, nil).AddRoute(rule, syntax, 0, "file", nil)
	}
	if err != nil {
		msg := err.Error()
		if i := strings.LastIndex(msg, rule+": "); i >= 0 {
			msg = msg[i+len(rule)+2:]
		}
		return fmt.Errorf("Traefik can't read this rule: %s", msg)
	}
	return nil
}
