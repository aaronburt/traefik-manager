// Command since lists the settings that each Traefik 3.x release added.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
)

func fields(root string) map[string]bool {
	out := map[string]bool{}
	for _, p := range []string{"pkg/config/dynamic", "pkg/tls", "pkg/types"} {
		fs := token.NewFileSet()
		m, _ := filepath.Glob(filepath.Join(root, p, "*.go"))
		for _, fn := range m {
			if strings.HasSuffix(fn, "_test.go") {
				continue
			}
			f, e := parser.ParseFile(fs, fn, nil, 0)
			if e != nil {
				panic(e)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				ts, ok := n.(*ast.TypeSpec)
				if !ok {
					return true
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					return true
				}
				for _, fl := range st.Fields.List {
					if fl.Tag == nil {
						continue
					}
					tag := reflect.StructTag(strings.Trim(fl.Tag.Value, "`")).Get("yaml")
					name := strings.Split(tag, ",")[0]
					if name == "" || name == "-" {
						continue
					}
					out[filepath.Base(p)+"."+ts.Name.Name+"."+name] = true
				}
				return true
			})
		}
	}
	return out
}
func main() {
	dirs := os.Args[1:]
	sets := []map[string]bool{}
	for _, d := range dirs {
		sets = append(sets, fields(d))
	}
	last := sets[len(sets)-1]
	since := map[string]int{}
	for k := range last {
		first := 0
		for i := len(sets) - 1; i >= 0; i-- {
			if !sets[i][k] {
				first = i + 1
				break
			}
		}
		if first > 0 {
			since[k] = first
		}
	}
	ks := []string{}
	for k := range since {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		fmt.Fprintln(os.Stderr, since[k], k)
	}
	for i := range sets[:len(sets)-1] {
		for k := range sets[i] {
			if !sets[i+1][k] {
				fmt.Fprintln(os.Stderr, "REMOVED after", i, k)
			}
		}
	}
	b, _ := json.MarshalIndent(since, "", " ")
	os.WriteFile("since.json", b, 0644)
}
