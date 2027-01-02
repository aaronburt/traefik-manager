package assist

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	open  = "\uE000"
	shut  = "\uE001"
	sweep = 8
)

var (
	placeholder = regexp.MustCompile(open + `(\d+)` + shut)
	marked      = regexp.MustCompile(`\[(?:domain|address|email|hidden) \d+\]`)
	reserved    = regexp.MustCompile(`[` + open + shut + `]`)
	escaped     = regexp.MustCompile(`(?i)(?:[a-z0-9_-]+\\\.)+[a-z][a-z0-9-]*[a-z0-9]`)
	matcher     = regexp.MustCompile("([A-Za-z]+)(\\(\\s*)((?:`[^`]*`|\"(?:[^\"\\\\]|\\\\.)*\"|[\\s,])*)(\\))")
	literal     = regexp.MustCompile("`[^`]*`|\"(?:[^\"\\\\]|\\\\.)*\"")
	between     = regexp.MustCompile(`[^\s!()&|]+`)
)

type mark struct {
	name, value string
	whole       bool
	quote       string
}

type Masker struct {
	plain bool
	marks []mark
}

func (m *Masker) stand(kind, value string) string {
	value = m.expand(value)
	n := 0
	for i, x := range m.marks {
		if !strings.HasPrefix(x.name, "["+kind+" ") {
			continue
		}
		if !x.whole && x.value == value || m.plain && strings.EqualFold(x.value, value) {
			return m.show(i)
		}
		n++
	}
	m.marks = append(m.marks, mark{name: fmt.Sprintf("[%s %d]", kind, n+1), value: value})
	return m.show(len(m.marks) - 1)
}

func (m *Masker) show(i int) string {
	if m.plain {
		return m.marks[i].name
	}
	return open + strconv.Itoa(i) + shut
}

func (m *Masker) hide(value string) string {
	if m.plain {
		return hidden
	}
	return m.stand("hidden", value)
}

func (m *Masker) whole(body string) string {
	quote, value := "", m.expand(body)
	if n := len(value); n > 1 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
		quote, value = value[:1], value[1:n-1]
	}
	if value == "" {
		return quote + quote
	}
	n := 0
	for i, x := range m.marks {
		if x.whole && x.quote == quote && x.value == value {
			return quote + m.show(i) + quote
		}
		if strings.HasPrefix(x.name, "[hidden ") {
			n++
		}
	}
	m.marks = append(m.marks, mark{fmt.Sprintf("[hidden %d]", n+1), value, true, quote})
	return quote + m.show(len(m.marks)-1) + quote
}

func (m *Masker) each(s string, f func(mark) string) string {
	return placeholder.ReplaceAllStringFunc(s, func(p string) string {
		i, err := strconv.Atoi(p[len(open) : len(p)-len(shut)])
		if err != nil || i >= len(m.marks) {
			return p
		}
		return f(m.marks[i])
	})
}

func (m *Masker) expand(s string) string { return m.each(s, func(x mark) string { return x.value }) }
func (m *Masker) render(s string) string { return m.each(s, func(x mark) string { return x.name }) }

func (m *Masker) guard(s string) string {
	s = reserved.ReplaceAllStringFunc(s, func(string) string { return " " })
	return marked.ReplaceAllStringFunc(s, m.hide)
}

func (m *Masker) Text(s string) string {
	s = m.guard(s)
	for i, x := range m.marks {
		if strings.HasPrefix(x.name, "[hidden ") && len(x.value) >= sweep {
			s = strings.ReplaceAll(s, x.value, m.show(i))
		}
	}
	return m.render(m.clean(s))
}

func (m *Masker) Rule(s string) string { return m.render(m.rule(m.guard(s))) }

func (m *Masker) Count() int { return len(m.marks) }

func (m *Masker) Restore(s string) (string, error) {
	var out strings.Builder
	at := 0
	for _, p := range marked.FindAllStringIndex(s, -1) {
		i := slices.IndexFunc(m.marks, func(x mark) bool { return x.name == s[p[0]:p[1]] })
		if i < 0 {
			return "", errors.New("the answer uses a hidden value that wasn't in the question")
		}
		x, from, to := m.marks[i], p[0], p[1]
		value := x.value
		if x.whole {
			switch {
			case from > at && to < len(s) && s[from-1] == s[to] && (s[to] == '"' || s[to] == '\''):
				from, to, value = from-1, to+1, x.quote+value+x.quote
			case alone(s[:from], s[to:]):
				value = x.quote + value + x.quote
			}
		}
		out.WriteString(s[at:from] + value)
		at = to
	}
	return out.String() + s[at:], nil
}

func alone(before, after string) bool {
	after = strings.TrimLeft(after, " \t")
	return (before == "" || strings.ContainsAny(before[len(before)-1:], " \t\n[{,")) && (after == "" || strings.ContainsAny(after[:1], "\r\n,]}#"))
}

func group(re *regexp.Regexp, s string, f func([]string) string) string {
	return re.ReplaceAllStringFunc(s, func(x string) string { return f(re.FindStringSubmatch(x)) })
}

func (m *Masker) clean(s string) string {
	second := func(p []string) string { return p[1] + m.hide(p[2]) }
	address := func(v string) string {
		a, err := netip.ParseAddr(v)
		if err != nil || a.IsLoopback() || a.IsUnspecified() {
			return v
		}
		return m.stand("address", v)
	}
	s = pem.ReplaceAllStringFunc(s, m.hide)
	s = group(cookies, s, second)
	s = group(assigned, s, second)
	s = group(bearer, s, second)
	s = hash.ReplaceAllStringFunc(s, m.hide)
	s = group(link, s, m.link)
	s = email.ReplaceAllStringFunc(s, func(x string) string { return m.stand("email", x) })
	s = number4.ReplaceAllStringFunc(s, address)
	s = number6.ReplaceAllStringFunc(s, address)
	if !m.plain {
		s = escaped.ReplaceAllStringFunc(s, func(x string) string {
			if isDomain(strings.ReplaceAll(x, `\.`, ".")) {
				return m.stand("domain", x)
			}
			return x
		})
	}
	s = host.ReplaceAllStringFunc(s, func(x string) string {
		if isDomain(x) {
			return m.stand("domain", x)
		}
		return x
	})
	return random.ReplaceAllStringFunc(s, func(x string) string {
		if looksRandom(x) {
			return m.hide(x)
		}
		return x
	})
}

func (m *Masker) link(p []string) string {
	where, end := p[2], ""
	if i := strings.IndexAny(where, "/?#"); i >= 0 {
		where, end = where[:i], where[i:]
	}
	if end != "" && end != "/" && !(under(strings.ToLower(where), docs) && !strings.Contains(end, "?")) {
		if m.plain {
			end = "/…"
		} else {
			end = end[:1] + m.hide(end[1:])
		}
	}
	user := ""
	if i := strings.LastIndex(where, "@"); i >= 0 {
		if !m.plain {
			user = m.hide(where[:i]) + "@"
		}
		where = where[i+1:]
	}
	return p[1] + user + where + end
}

func (m *Masker) rule(s string) string {
	var out strings.Builder
	at := 0
	rest := func(s string) string { return between.ReplaceAllStringFunc(s, m.hide) }
	for _, x := range matcher.FindAllStringSubmatchIndex(s, -1) {
		out.WriteString(rest(s[at:x[0]]))
		name, n := s[x[2]:x[3]], 0
		args := literal.ReplaceAllStringFunc(s[x[6]:x[7]], func(a string) string {
			n++
			return a[:1] + m.argument(name, n, a[1:len(a)-1]) + a[len(a)-1:]
		})
		out.WriteString(s[x[2]:x[5]] + args + ")")
		at = x[1]
	}
	out.WriteString(rest(s[at:]))
	return out.String()
}

func (m *Masker) argument(name string, n int, v string) string {
	switch strings.ToLower(name) {
	case "host", "hostsni":
		if v != "*" && v != "" {
			return m.stand("domain", v)
		}
		return v
	case "header", "headerregexp", "query", "queryregexp", "headers", "headersregexp":
		if n > 1 && v != "" {
			return m.hide(v)
		}
	}
	return m.clean(v)
}
