package assist

import (
	"reflect"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/aaronburt/traefik-manager/internal/traefik"
	"github.com/aaronburt/traefik-manager/internal/yamledit"
)

type treatment int

const (
	keep treatment = iota
	text
	domain
	rule
	secret
)

var (
	duration = regexp.MustCompile(`^(?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))+$`)
	crypto   = regexp.MustCompile(`^(?:TLS_[A-Z0-9_]{1,60}|VersionTLS1[0-3]|(?:Curve)?[PX]\d{3,5}|(?:CurveP|X|Sec[Pp])\d{3,5}(?:r1)?(?:MLKEM\d{3,4})?|MLKEM\d{3,4})$`)
	setting  = regexp.MustCompile(`^(\s*(?:- +)*)([\w.-]+)(\s*:)(?:(\s+)(.*))?$`)
	item     = regexp.MustCompile(`^(\s*(?:- *)*)(.*)$`)
	simple   = regexp.MustCompile(`^(?i:true|false|null|~|\||>|)$`)
	property = regexp.MustCompile(`^(?:[&!][^\s,\[\]{}]*\s+)+`)

	domains = []string{"main", "sans", "sslhost", "servername", "allowedhosts"}
	ciphers = []string{"ciphersuites", "curvepreferences", "minversion", "maxversion"}
)

type scalar struct {
	node *yaml.Node
	how  treatment
}

type plan struct {
	how  map[*yaml.Node]treatment
	seen map[visit]bool
}

type visit struct {
	node *yaml.Node
	t    reflect.Type
	name string
	all  bool
}

func (m *Masker) Settings(src string, t reflect.Type) string {
	src = reserved.ReplaceAllString(strings.ReplaceAll(src, "\r\n", "\n"), " ")
	if strings.TrimSpace(src) == "" {
		return src
	}
	root, err := yamledit.Parse([]byte(src))
	if err != nil {
		return m.render(m.lines(src))
	}
	before := slices.Clone(m.marks)
	p := plan{how: map[*yaml.Node]treatment{}, seen: map[visit]bool{}}
	if root != nil {
		p.walk(root, t, "", t == nil)
	}
	if out, ok := m.spans(src, p); ok && p.same(m, root, out) {
		return m.render(out)
	}
	m.marks = before
	return m.render(m.lines(src))
}

func (p plan) set(n *yaml.Node, how treatment) {
	if old, ok := p.how[n]; !ok || how > old {
		p.how[n] = how
	}
}

func (p plan) walk(n *yaml.Node, t reflect.Type, name string, all bool) {
	v := visit{n, t, name, all}
	if p.seen[v] {
		return
	}
	p.seen[v] = true
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	all = all || t == nil || t.Kind() == reflect.Interface
	switch n.Kind {
	case yaml.AliasNode:
		p.walk(n.Alias, t, name, all)
	case yaml.ScalarNode:
		p.set(n, choose(n, t, name, all))
	case yaml.SequenceNode:
		var e reflect.Type
		if !all && t.Kind() == reflect.Slice {
			e = t.Elem()
		}
		for _, c := range n.Content {
			p.walk(c, e, name, all || e == nil)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			p.set(k, text)
			switch {
			case k.Value == "<<":
				p.walk(v, t, name, all)
			case all:
				p.walk(v, nil, k.Value, true)
			case t.Kind() == reflect.Map:
				e := t.Elem()
				p.walk(v, e, name, e.Kind() == reflect.String || e.Kind() == reflect.Slice)
			default:
				f, ok := traefik.Setting(t, k.Value)
				p.walk(v, f.Type, strings.ToLower(k.Value), !ok || f.Tag.Get("loggable") == "false")
			}
		}
	}
}

func choose(n *yaml.Node, t reflect.Type, name string, all bool) treatment {
	switch n.ShortTag() {
	case "!!null", "!!bool":
		return keep
	case "!!int", "!!float":
		if !all {
			return keep
		}
	}
	switch {
	case all:
		return secret
	case t.Kind() != reflect.String:
		if duration.MatchString(n.Value) {
			return keep
		}
		return secret
	case strings.Contains(strings.TrimSpace(n.Value), "\n") && name != "rule":
		return secret
	case name == "rule":
		return rule
	case slices.Contains(domains, name) && strings.Contains(n.Value, "."):
		return domain
	case slices.Contains(ciphers, name) && crypto.MatchString(n.Value):
		return keep
	}
	return text
}

func (m *Masker) treat(how treatment, s string) string {
	switch how {
	case keep:
		return s
	case text:
		return m.clean(marked.ReplaceAllStringFunc(s, m.hide))
	case domain:
		return m.stand("domain", s)
	case rule:
		return m.rule(marked.ReplaceAllStringFunc(s, m.hide))
	}
	if s == "" {
		return s
	}
	return m.hide(s)
}

func (m *Masker) spans(src string, p plan) (string, bool) {
	lines := strings.SplitAfter(src, "\n")
	starts := make([]int, len(lines)+1)
	for i, l := range lines {
		starts[i+1] = starts[i] + len(l)
	}
	var out strings.Builder
	at := 0
	nodes := make([]scalar, 0, len(p.how))
	for n, how := range p.how {
		nodes = append(nodes, scalar{n, how})
	}
	slices.SortFunc(nodes, func(a, b scalar) int {
		if a.node.Line != b.node.Line {
			return a.node.Line - b.node.Line
		}
		return a.node.Column - b.node.Column
	})
	for _, x := range nodes {
		n := x.node
		if n.Line < 1 || n.Line > len(lines) {
			return "", false
		}
		line := []rune(lines[n.Line-1])
		if n.Column < 1 || n.Column-1 > len(line) {
			return "", false
		}
		from := starts[n.Line-1] + len(string(line[:n.Column-1]))
		if from < at {
			return "", false
		}
		if n.Value == "" && n.ShortTag() == "!!null" && n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) == 0 {
			continue
		}
		from += len(property.FindString(src[from:]))
		to, quoted, ok := end(src, from, n)
		if !ok {
			return "", false
		}
		out.WriteString(m.comments(src[at:from]))
		body := src[from:to]
		switch {
		case x.how == keep:
			out.WriteString(body)
		case x.how == secret:
			if n.Value == "" {
				out.WriteString(body)
			} else {
				out.WriteString(m.whole(body))
			}
		case quoted && body[1:len(body)-1] == n.Value:
			out.WriteString(body[:1] + m.treat(x.how, n.Value) + body[len(body)-1:])
		case body == n.Value:
			out.WriteString(m.treat(x.how, body))
		case (&Masker{}).render((&Masker{}).treat(x.how, n.Value)) == n.Value:
			out.WriteString(body)
		default:
			out.WriteString(m.whole(body))
		}
		at = to
	}
	out.WriteString(m.comments(src[at:]))
	return out.String(), true
}

func end(src string, from int, n *yaml.Node) (int, bool, bool) {
	rest := src[from:]
	switch {
	case n.Style&yaml.DoubleQuotedStyle != 0:
		for i := 1; i < len(rest); i++ {
			if rest[i] == '\\' {
				i++
			} else if rest[i] == '"' {
				return from + i + 1, true, rest[0] == '"'
			}
		}
		return 0, false, false
	case n.Style&yaml.SingleQuotedStyle != 0:
		for i := 1; i < len(rest); i++ {
			if rest[i] != '\'' {
				continue
			}
			if i+1 < len(rest) && rest[i+1] == '\'' {
				i++
				continue
			}
			return from + i + 1, true, rest[0] == '\''
		}
		return 0, false, false
	case n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return 0, false, false
	}
	return from + len(n.Value), false, strings.HasPrefix(rest, n.Value)
}

func (m *Masker) comments(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if a, b, ok := strings.Cut(l, "#"); ok && strings.TrimSpace(b) != "" {
			trimmed := strings.TrimLeft(b, " #")
			lines[i] = a + "#" + b[:len(b)-len(trimmed)] + m.hide(trimmed)
		}
	}
	return strings.Join(lines, "\n")
}

func (p plan) same(m *Masker, root *yaml.Node, out string) bool {
	safe := m.each(out, func(x mark) string { return strings.NewReplacer("[", "M", " ", "", "]", "M").Replace(x.name) })
	got, err := yamledit.Parse([]byte(safe))
	if err != nil {
		return false
	}
	var match func(a, b *yaml.Node) bool
	match = func(a, b *yaml.Node) bool {
		if a == nil || b == nil {
			return a == b
		}
		if a.Kind != b.Kind || len(a.Content) != len(b.Content) {
			return false
		}
		if a.Kind == yaml.ScalarNode {
			return p.how[a] != secret || a.Value == "" || a.Value != b.Value && strings.HasPrefix(b.Value, "Mhidden")
		}
		for i := range a.Content {
			if !match(a.Content[i], b.Content[i]) {
				return false
			}
		}
		return true
	}
	return match(root, got)
}

func (m *Masker) lines(src string) string {
	out := strings.Split(src, "\n")
	for i, l := range out {
		p := setting.FindStringSubmatch(l)
		if p == nil {
			q := item.FindStringSubmatch(l)
			if !simple.MatchString(q[2]) {
				q[2] = m.whole(q[2])
			}
			out[i] = q[1] + q[2]
			continue
		}
		if !simple.MatchString(p[5]) {
			p[5] = m.whole(p[5])
		}
		out[i] = p[1] + m.clean(p[2]) + p[3] + p[4] + p[5]
	}
	return strings.Join(out, "\n")
}
