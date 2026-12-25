package counts

import (
	"strings"
	"testing"
)

func TestEnableAccessLog(t *testing.T) {
	const before = "entryPoints: {}\nlog:\n  filePath: /var/log/traefik/traefik.log\n"
	after, err := EnableAccessLog([]byte(before), true)
	if err != nil {
		t.Fatal(err)
	}
	got := AccessLog(after)
	if !got.JSON || got.File != "/var/log/traefik/"+LogName || !strings.HasPrefix(string(after), before) || !strings.Contains(string(after), "queryParameters") {
		t.Fatal(string(after))
	}
	if old, _ := EnableAccessLog([]byte(before), false); strings.Contains(string(old), "queryParameters") {
		t.Fatal(string(old))
	}
	for _, b := range []string{"entryPoints: {}\n", before + "accessLog: {}\n"} {
		if _, err := EnableAccessLog([]byte(b), true); err == nil {
			t.Fatal(b)
		}
	}
}
