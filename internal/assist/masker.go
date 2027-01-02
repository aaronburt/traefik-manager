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

type mark struct{ name, value string }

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
		if x.value == value || m.plain && strings.EqualFold(x.value, value) {
			return m.show(i)
		}
		n++
	}
	m.marks = append(m.marks, mark{fmt.Sprintf("[%s %d]", kind, n+1), value})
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
	var missing bool
	s = marked.ReplaceAllStringFunc(s, func(name string) string {
		i := slices.IndexFunc(m.marks, func(x mark) bool { return x.name == name })
		if i < 0 {
			missing = true
			return name
		}
		return m.marks[i].value
	})
	if missing {
		return "", errors.New("the answer uses a hidden value that wasn't in the question")
	}
	return s, nil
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
