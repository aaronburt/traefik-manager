package counts

import (
	"errors"
	"path"
	"regexp"
	"strconv"
)

var errNoLogFile = errors.New("Traefik's log has to be written to a file first. The README explains how")

var plain = regexp.MustCompile(`^/[A-Za-z0-9._/-]+$`)

func quote(s string) string {
	if plain.MatchString(s) {
		return s
	}
	return strconv.Quote(s)
}

const LogName = "manager-access.log"

type Logs struct {
	Present bool
	File    string
	JSON    bool
	Dir     string
	Level   string
}

func AccessLog(b []byte) Logs {
	m, err := read(b)
	if err != nil {
		return Logs{}
	}
	var out Logs
	at := func(m map[string]any, name string) string {
		v, _ := key(m, name)
		s, _ := v.(string)
		return s
	}
	if v, ok := key(m, "log"); ok {
		main, _ := v.(map[string]any)
		out.Level = at(main, "level")
		if f := at(main, "filePath"); f != "" {
			out.Dir = path.Dir(f)
		}
	}
	if v, ok := key(m, "accessLog"); ok {
		a, _ := v.(map[string]any)
		out.Present, out.File, out.JSON = true, at(a, "filePath"), at(a, "format") == "json"
	}
	return out
}

func EnableAccessLog(b []byte, dropQuery bool) ([]byte, error) {
	now := AccessLog(b)
	if now.Dir == "" {
		return nil, errNoLogFile
	}
	query := ""
	if dropQuery {
		query = "    queryParameters: {defaultMode: drop}\n"
	}
	file := path.Join(now.Dir, LogName)
	lines := "accessLog:\n  filePath: " + quote(file) + "\n  format: json\n  fields:\n" + query + "    headers:\n      names: {User-Agent: keep}\n"
	took := func(out []byte) bool {
		got := AccessLog(out)
		return got.JSON && got.File == file
	}
	return add(b, "accessLog", lines, took, "Traefik's main config file already has an access log, so the manager leaves it alone. It reads it if it is in JSON and in the same folder as Traefik's log.")
}
