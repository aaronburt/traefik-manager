// Package yamledit changes values in a YAML file while leaving every other
// line exactly as its author wrote it.
//
// The caller edits a copy of the parsed tree. Apply compares it with the
// original and rewrites only the lines that differ, then parses the result
// again and refuses it unless it means exactly what was asked for.
package yamledit

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v4"
)

// ErrShared means the change touches a value that other entries reuse through
// a YAML anchor, so editing it here would silently change them too.
var ErrShared = errors.New("this value is shared with other entries through a YAML anchor (&name), so it can't be changed on its own")

// Parse returns the root node of a single-document YAML file. The root is nil
// when the file holds nothing but comments.
func Parse(src []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(src))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if len(bytes.TrimSpace(stripComments(src))) == 0 {
			return nil, nil
		}
		return nil, err
	}
	var next yaml.Node
	if err := dec.Decode(&next); err == nil {
		return nil, errors.New("the file holds more than one YAML document")
	}
	if len(doc.Content) == 0 || isNull(doc.Content[0]) {
		return nil, nil
	}
	root := doc.Content[0]
	if _, err := Value(root); err != nil {
		return nil, err // duplicate keys and bad merges only show on decode
	}
	return root, nil
}

func stripComments(src []byte) []byte {
	var out []byte
	for _, l := range bytes.Split(src, []byte("\n")) {
		if t := bytes.TrimSpace(l); len(t) > 0 && t[0] != '#' {
			out = append(out, l...)
		}
	}
	return out
}

// Value decodes a node into plain Go values, following anchors and merges.
func Value(n *yaml.Node) (any, error) {
	if n == nil {
		return nil, nil
	}
	var v any
	err := n.Decode(&v)
	return v, err
}

// Clone copies a tree. Aliases keep pointing at the original anchors, which is
// what lets Apply notice when an edit would reach other entries.
func Clone(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	c := *n
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, x := range n.Content {
		c.Content[i] = Clone(x)
	}
	return &c
}

// NewMap returns an empty block mapping.
func NewMap() *yaml.Node { return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"} }

// Find returns the index of a key's value in a mapping, or -1.
func Find(m *yaml.Node, key string, fold bool) int {
	if m == nil || m.Kind != yaml.MappingNode {
		return -1
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if k := m.Content[i].Value; k == key || fold && strings.EqualFold(k, key) {
			return i + 1
		}
	}
	return -1
}

// Put sets a key in a mapping, adding it at the end when it is new.
func Put(m *yaml.Node, key string, v *yaml.Node) {
	if i := Find(m, key, false); i >= 0 {
		m.Content[i] = v
		return
	}
	k := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	m.Content = append(m.Content, k, v)
}

// Remove deletes the pair whose value sits at index i.
func Remove(m *yaml.Node, i int) { m.Content = append(m.Content[:i-1:i-1], m.Content[i+1:]...) }

// Apply rewrites src so that it means what want says. want is an edited Clone
// of the tree that Parse returned for src, or nil for an empty file.
func Apply(src []byte, want *yaml.Node) ([]byte, error) {
	crlf := bytes.Contains(src, []byte("\r\n"))
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	if want != nil && want.Kind == yaml.MappingNode && len(want.Content) == 0 {
		want = nil // an empty file and an empty mapping mean the same
	}
	goal, err := Value(want)
	if err != nil {
		return nil, err
	}

	out, err := patch(text, want, goal)
	if err != nil {
		// The layout defeated the line edit. Writing the tree out whole keeps
		// the comments and the meaning, at the cost of tidying the spacing.
		if out, err = render(want, false, 0); err != nil {
			return nil, err
		}
		if !means(out, goal) {
			return nil, ErrShared
		}
	}
	if crlf {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	return []byte(out), nil
}

func means(text string, goal any) bool {
	root, err := Parse([]byte(text))
	if err != nil {
		return false
	}
	v, err := Value(root)
	return err == nil && same(v, goal)
}

func patch(text string, want *yaml.Node, goal any) (string, error) {
	// Each pass makes one edit and parses again, so line numbers are always right.
	for range 500 {
		root, err := Parse([]byte(text))
		if err != nil {
			return "", err
		}
		have, err := Value(root)
		if err != nil {
			return "", err
		}
		if same(have, goal) {
			return text, nil
		}
		next, err := step(text, root, want)
		if err != nil {
			return "", err
		}
		if next == text {
			return "", errors.New("no progress")
		}
		text = next
	}
	return "", errors.New("too many edits")
}

func step(text string, root, want *yaml.Node) (string, error) {
	if root == nil {
		body, err := render(want, false, 0)
		if err != nil {
			return "", err
		}
		return withNewline(text) + body, nil
	}
	if want == nil {
		want = NewMap()
	}
	if root.Kind != yaml.MappingNode || root.Style&yaml.FlowStyle != 0 || want.Kind != yaml.MappingNode {
		return "", errors.New("the file is not a block mapping")
	}
	ls := strings.SplitAfter(withNewline(text), "\n")
	ls = ls[:len(ls)-1]
	return edit(ls, root, want, len(ls)+1)
}

func withNewline(s string) string {
	if s != "" && !strings.HasSuffix(s, "\n") {
		return s + "\n"
	}
	return s
}

func block(n *yaml.Node) bool {
	return n.Kind == yaml.MappingNode && n.Style&yaml.FlowStyle == 0 && len(n.Content) > 0
}

// edit makes the first needed change inside the block mapping m. limit is the
// first line after m.
func edit(ls []string, m, want *yaml.Node, limit int) (string, error) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		end := limit
		if i+2 < len(m.Content) {
			end = m.Content[i+2].Line
		}
		j := Find(want, k.Value, false)
		if j < 0 {
			return cut(ls, k, i == 0, end), nil
		}
		w := want.Content[j]
		if sameNode(v, w) {
			continue
		}
		if block(v) && w.Kind == yaml.MappingNode && len(w.Content) > 0 && v.Line > k.Line {
			return edit(ls, v, w, end)
		}
		return replace(ls, k, v, w, end)
	}
	last := len(m.Content) - 2
	indent := m.Content[0].Column - 1
	for i := 0; i+1 < len(want.Content); i += 2 {
		k, w := want.Content[i], want.Content[i+1]
		if Find(m, k.Value, false) >= 0 {
			continue
		}
		body, err := render(pair(&yaml.Node{Kind: k.Kind, Tag: k.Tag, Style: k.Style, Value: k.Value}, w), false, indent)
		if err != nil {
			return "", err
		}
		at := trim(ls, m.Content[last].Line, limit)
		return strings.Join(ls[:at-1], "") + body + strings.Join(ls[at-1:], ""), nil
	}
	return "", errors.New("nothing to change")
}

// trim moves end back over blank lines and comments, which belong to whatever
// comes next.
func trim(ls []string, start, end int) int {
	for end-1 > start {
		if t := strings.TrimSpace(ls[end-2]); t != "" && t[0] != '#' {
			break
		}
		end--
	}
	return end
}

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

// cut removes a pair, the comment directly above it, and any comments nested in it.
func cut(ls []string, k *yaml.Node, first bool, limit int) string {
	start, end := k.Line, trim(ls, k.Line, limit)
	for end < limit {
		l := ls[end-1]
		if strings.TrimSpace(l) == "" || indentOf(l) < k.Column {
			break
		}
		end++
	}
	if !first {
		for start > 1 && strings.HasPrefix(strings.TrimSpace(ls[start-2]), "#") && indentOf(ls[start-2]) == k.Column-1 {
			start--
		}
		// Keep one blank line, not two, where the entry was.
		if start > 1 && strings.TrimSpace(ls[start-2]) == "" && (end > len(ls) || strings.TrimSpace(ls[end-1]) == "") {
			start--
		}
	}
	return strings.Join(ls[:start-1], "") + strings.Join(ls[end-1:], "")
}

func replace(ls []string, k, v, w *yaml.Node, limit int) (string, error) {
	if out, ok := inline(ls, k, v, w); ok {
		return out, nil
	}
	n := Clone(w)
	if v.Kind == n.Kind && v.Style&yaml.FlowStyle != 0 {
		n.Style |= yaml.FlowStyle
	}
	key := *k
	key.HeadComment, key.FootComment = "", ""
	compact := false
	if v.Kind == yaml.SequenceNode && n.Kind == yaml.SequenceNode {
		compact = v.Style&yaml.FlowStyle == 0 && v.Column == k.Column
		for i, x := range n.Content { // an unchanged item keeps its comments
			for _, o := range v.Content {
				if sameNode(o, x) {
					n.Content[i] = o
					break
				}
			}
		}
	}
	body, err := render(pair(&key, n), compact, k.Column-1)
	if err != nil {
		return "", err
	}
	return strings.Join(ls[:k.Line-1], "") + body + strings.Join(ls[trim(ls, k.Line, limit)-1:], ""), nil
}

// inline swaps a one-line value where it stands, keeping what follows it.
func inline(ls []string, k, v, w *yaml.Node) (string, bool) {
	if v.Kind != yaml.ScalarNode || w.Kind != yaml.ScalarNode || v.Line != k.Line || v.Anchor != "" || strings.Contains(w.Value, "\n") || v.Value == "" {
		return "", false
	}
	line := []rune(strings.TrimSuffix(ls[k.Line-1], "\n"))
	from := v.Column - 1
	if from >= len(line) {
		return "", false
	}
	to := -1
	switch q := line[from]; q {
	case '"', '\'':
		for i := from + 1; i < len(line); i++ {
			if q == '"' && line[i] == '\\' || q == '\'' && line[i] == q && i+1 < len(line) && line[i+1] == q {
				i++
			} else if line[i] == q {
				to = i + 1
				break
			}
		}
	case '|', '>', '!', '&', '*':
	default:
		to = len(line)
		if i := strings.Index(string(line[from:]), " #"); i >= 0 {
			to = from + len([]rune(string(line[from:])[:i]))
		}
		for to > from && line[to-1] == ' ' {
			to--
		}
		if string(line[from:to]) != v.Value {
			return "", false // the value runs on to the next line
		}
	}
	if to < 0 {
		return "", false
	}
	n := &yaml.Node{Kind: yaml.ScalarNode, Tag: w.Tag, Value: w.Value, Style: w.Style}
	if w.Tag == "!!str" || w.Tag == "" {
		n.Style = v.Style
	}
	s, err := render(n, false, 0)
	if err != nil || strings.Count(s, "\n") != 1 {
		return "", false
	}
	ls[k.Line-1] = string(line[:from]) + strings.TrimSuffix(s, "\n") + string(line[to:]) + "\n"
	return strings.Join(ls, ""), true
}

func pair(k, v *yaml.Node) *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{k, v}}
}

func render(n *yaml.Node, compact bool, indent int) (string, error) {
	if n == nil || n.Kind == yaml.MappingNode && len(n.Content) == 0 && indent == 0 {
		return "", nil
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if compact {
		enc.CompactSeqIndent()
	}
	if err := enc.Encode(n); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	if indent == 0 {
		return b.String(), nil
	}
	pad, out := strings.Repeat(" ", indent), ""
	for _, l := range strings.SplitAfter(b.String(), "\n") {
		if strings.TrimSpace(l) != "" {
			l = pad + l
		}
		out += l
	}
	return out, nil
}

func sameNode(a, b *yaml.Node) bool {
	x, err1 := Value(a)
	y, err2 := Value(b)
	return err1 == nil && err2 == nil && same(x, y)
}

// same compares values the way Traefik reads them: every scalar as text.
func same(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !same(v, w) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !same(x[i], y[i]) {
				return false
			}
		}
		return true
	case nil:
		return b == nil
	}
	if b == nil {
		return false
	}
	if k := reflect.TypeOf(b).Kind(); k == reflect.Map || k == reflect.Slice {
		return false
	}
	return Text(a) == Text(b)
}

// Text writes a scalar as Traefik would read it. Numbers that came through
// JSON are floats, and Go prints large ones as 3.1536e+07.
func Text(v any) string {
	if f, ok := v.(float64); ok && f == float64(int64(f)) {
		return fmt.Sprint(int64(f))
	}
	return fmt.Sprint(v)
}

// Same reports whether two decoded values mean the same to Traefik.
func Same(a, b any) bool { return same(a, b) }

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

// Node turns a plain value into a node with ordinary block style.
func Node(v any) (*yaml.Node, error) {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return nil, err
	}
	return &n, nil
}
