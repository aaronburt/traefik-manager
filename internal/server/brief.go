package server

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/aaronburt/traefik-manager/internal/yamledit"
)

const (
	longList = 100
	keptOf   = 5
)

var marker = regexp.MustCompile(`^… (\d+ (more|unchanged)|same entries, new order)$`)

func plainList(v any) ([]any, bool) {
	l, ok := v.([]any)
	if !ok {
		return nil, false
	}
	for _, x := range l {
		switch x.(type) {
		case map[string]any, []any:
			return nil, false
		}
	}
	return l, true
}

func cut(l []any) []any {
	if len(l) <= longList {
		return l
	}
	return append(l[:keptOf:keptOf], fmt.Sprintf("… %d more", len(l)-keptOf))
}

func brief(v map[string]any) (map[string]any, bool) {
	long := false
	var walk func(any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			out := make(map[string]any, len(x))
			for k, c := range x {
				out[k] = walk(c)
			}
			return out
		case []any:
			if l, ok := plainList(x); ok {
				long = long || len(l) > longList
				return cut(l)
			}
			out := make([]any, len(x))
			for i, c := range x {
				out[i] = walk(c)
			}
			return out
		}
		return v
	}
	if v == nil {
		return nil, false
	}
	out := walk(v).(map[string]any)
	return out, long
}

func without(a, b []any) []any {
	n := map[string]int{}
	for _, x := range b {
		n[yamledit.Text(x)]++
	}
	out := []any{}
	for _, x := range a {
		if k := yamledit.Text(x); n[k] > 0 {
			n[k]--
		} else {
			out = append(out, x)
		}
	}
	return out
}

func briefLists(a, b []any) ([]any, []any) {
	gone, added := without(a, b), without(b, a)
	same := len(a) - len(gone)
	note := func(l []any) []any {
		l = cut(l)
		if same > 0 {
			l = append(l, fmt.Sprintf("… %d unchanged", same))
		}
		return l
	}
	before, after := note(gone), note(added)
	if len(gone) == 0 && len(added) == 0 && !slices.Equal(a, b) {
		after = append(after, "… same entries, new order")
	}
	return before, after
}

func briefChange(before, after map[string]any) (map[string]any, map[string]any) {
	var pair func(a, b any) (any, any)
	pair = func(a, b any) (any, any) {
		x, xm := a.(map[string]any)
		y, ym := b.(map[string]any)
		if xm && ym {
			left, right := map[string]any{}, map[string]any{}
			for k, c := range x {
				if d, ok := y[k]; ok {
					left[k], right[k] = pair(c, d)
				} else {
					left[k], _ = pair(c, nil)
				}
			}
			for k, d := range y {
				if _, ok := x[k]; !ok {
					_, right[k] = pair(nil, d)
				}
			}
			return left, right
		}
		l, lok := plainList(a)
		r, rok := plainList(b)
		if lok && rok && (len(l) > longList || len(r) > longList) {
			p, q := briefLists(l, r)
			return p, q
		}
		short := func(v any) any {
			if m, ok := v.(map[string]any); ok {
				out, _ := brief(m)
				return out
			}
			if l, ok := plainList(v); ok {
				return cut(l)
			}
			return v
		}
		return short(a), short(b)
	}
	if before == nil || after == nil {
		a, _ := brief(before)
		b, _ := brief(after)
		return a, b
	}
	a, b := pair(before, after)
	return a.(map[string]any), b.(map[string]any)
}

func shortened(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for _, c := range x {
			if shortened(c) {
				return true
			}
		}
	case []any:
		for _, c := range x {
			if shortened(c) {
				return true
			}
		}
	case string:
		return marker.MatchString(x)
	}
	return false
}
