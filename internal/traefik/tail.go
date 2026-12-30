package traefik

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	tailSize = 2 << 20
	longLine = 8 << 10
)

type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Line struct {
	Time   time.Time `json:"time,omitzero"`
	Level  string    `json:"level"`
	Text   string    `json:"text"`
	Error  string    `json:"error,omitempty"`
	Fields []Field   `json:"fields,omitempty"`
}

var (
	LogLevels = map[string]int{"debug": 0, "info": 1, "warn": 2, "error": 3}

	short    = map[string]string{"TRC": "debug", "DBG": "debug", "INF": "info", "WRN": "warn", "ERR": "error", "FTL": "error", "PNC": "error"}
	long     = map[string]string{"trace": "debug", "debug": "debug", "info": "info", "warn": "warn", "error": "error", "fatal": "error", "panic": "error"}
	starts   = regexp.MustCompile(`^(\d{4}-\d\d-\d\dT\S+) (TRC|DBG|INF|WRN|ERR|FTL|PNC)(?: |$)`)
	caller   = regexp.MustCompile(`^\S+\.go:\d+ > `)
	trailing = regexp.MustCompile(`^(.*?)((?: [A-Za-z][\w.-]*=(?:"(?:[^"\\]|\\.)*"|\[[^\]]*\]|[^\s"]*))*)\s*$`)
	pair     = regexp.MustCompile(` ([A-Za-z][\w.-]*)=("(?:[^"\\]|\\.)*"|\[[^\]]*\]|[^\s"]*)`)
)

func (l *Line) field(name, value string) {
	if name == "error" {
		l.Error = value
	} else if !slices.Contains(l.Fields, Field{name, value}) {
		l.Fields = append(l.Fields, Field{name, value})
	}
}

func parseLine(s string) (Line, bool) {
	if strings.HasPrefix(s, "{") {
		var m map[string]any
		if json.Unmarshal([]byte(s), &m) != nil {
			return Line{}, false
		}
		text := func(name string) string { v, _ := m[name].(string); return v }
		l := Line{Level: long[text("level")], Text: text("message")}
		if l.Level == "" {
			l.Level = "info"
		}
		l.Time, _ = time.Parse(time.RFC3339, text("time"))
		for _, name := range []string{"level", "message", "time", "caller"} {
			delete(m, name)
		}
		names := make([]string, 0, len(m))
		for name := range m {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			if v, ok := m[name].(string); ok {
				l.field(name, v)
			} else if b, err := json.Marshal(m[name]); err == nil {
				l.field(name, string(b))
			}
		}
		return l, true
	}
	m := starts.FindStringSubmatch(s)
	if m == nil {
		return Line{}, false
	}
	l := Line{Level: short[m[2]]}
	l.Time, _ = time.Parse(time.RFC3339, m[1])
	rest := s[len(m[0]):]
	rest = rest[len(caller.FindString(rest)):]
	rest = strings.ReplaceAll(rest, ` ACME CA=`, ` acmeCA=`)
	parts := trailing.FindStringSubmatch(rest)
	if parts == nil {
		l.Text = rest
		return l, true
	}
	l.Text = parts[1]
	for _, f := range pair.FindAllStringSubmatch(parts[2], -1) {
		value := f[2]
		if u, err := strconv.Unquote(value); err == nil {
			value = u
		}
		l.field(f[1], value)
	}
	return l, true
}

func Tail(path string, least int, query string, limit int) ([]Line, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if !st.Mode().IsRegular() {
		return nil, false, fmt.Errorf("%s is not an ordinary file", path)
	}
	cut := st.Size() > tailSize
	if cut {
		if _, err := f.Seek(-tailSize, io.SeekEnd); err != nil {
			return nil, false, err
		}
	}
	b, err := io.ReadAll(io.LimitReader(f, tailSize))
	if err != nil {
		return nil, false, err
	}
	raw := strings.Split(ansi.ReplaceAllString(strings.ToValidUTF8(string(b), ""), ""), "\n")
	if cut {
		raw = raw[1:]
	}
	query = strings.ToLower(query)
	out := []Line{}
	var more []string
	for _, s := range slices.Backward(raw) {
		s = strings.TrimRight(s, "\r")
		if s == "" {
			continue
		}
		if len(s) > longLine {
			s = strings.ToValidUTF8(s[:longLine], "")
		}
		l, ok := parseLine(s)
		if !ok {
			if len(more) < 50 {
				more = append(more, s)
			}
			continue
		}
		whole := s
		if len(more) > 0 {
			slices.Reverse(more)
			l.Text = strings.TrimPrefix(l.Text+"\n"+strings.Join(more, "\n"), "\n")
			whole += "\n" + strings.Join(more, "\n")
			more = nil
		}
		if LogLevels[l.Level] < least || !strings.Contains(strings.ToLower(whole), query) {
			continue
		}
		if len(out) == limit {
			return out, true, nil
		}
		out = append(out, l)
	}
	return out, false, nil
}
