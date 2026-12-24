package traefik

import (
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
)

var (
	ansi    = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	acmeMsg = regexp.MustCompile(`(Error renewing|Unable to obtain) ACME certificate`)
	errText = regexp.MustCompile(`error="((?:[^"\\]|\\.)*)"|error=(\S+)`)
)

// RenewalErrors reads the end of Traefik's log and returns, for each domain
// asked about, the last reason that its certificate could not be issued.
func RenewalErrors(path string, domains []string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > 2<<20 {
		_, _ = f.Seek(-2<<20, io.SeekEnd)
	}
	b, _ := io.ReadAll(io.LimitReader(f, 3<<20))
	for _, l := range strings.Split(ansi.ReplaceAllString(string(b), ""), "\n") {
		if !acmeMsg.MatchString(l) {
			continue
		}
		why := ""
		var j struct{ Error string }
		if json.Unmarshal([]byte(l), &j) == nil {
			why = j.Error
		} else if m := errText.FindStringSubmatch(l); m != nil {
			why = m[1] + m[2]
		}
		for _, d := range domains {
			if why != "" && mentions(l, d) {
				out[d] = strings.ReplaceAll(why, `\"`, `"`)
			}
		}
	}
	return out
}

// mentions looks for the domain as a whole word, so that a.example does not
// pick up errors about www.a.example.
func mentions(line, domain string) bool {
	return regexp.MustCompile(`(^|[^\w.*-])` + regexp.QuoteMeta(domain) + `($|[^\w.-])`).MatchString(line)
}
