package traefik

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleLog = "\x1b[90m2026-12-30T13:00:00Z\x1b[0m \x1b[32mINF\x1b[0m Starting provider *file.Provider\n" +
	`2026-12-30T13:00:01Z ERR github.com/traefik/traefik/v3/pkg/x.go:12 > Error occurred error="can't read \"a.yml\"" providerName=file` + "\n" +
	`2026-12-30T13:00:02Z WRN Odd rule a=b in text routerName=git@file` + "\n" +
	"  second line\n" +
	`{"level":"error","time":"2026-12-30T13:00:03Z","message":"No backend","error":"refused","entryPointName":"web","tries":3}` + "\n"

func TestTailReadsBothFormatsNewestFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traefik.log")
	if err := os.WriteFile(path, []byte(sampleLog), 0o600); err != nil {
		t.Fatal(err)
	}
	l, more, err := Tail(path, 0, "", 10)
	if err != nil || more || len(l) != 4 {
		t.Fatal(l, more, err)
	}
	if l[0].Text != "No backend" || l[0].Error != "refused" || len(l[0].Fields) != 2 || l[0].Fields[1].Value != "3" {
		t.Fatalf("%+v", l[0])
	}
	if l[1].Text != "Odd rule a=b in text\n  second line" || l[1].Level != "warn" || l[1].Fields[0] != (Field{"routerName", "git@file"}) {
		t.Fatalf("%+v", l[1])
	}
	if l[2].Text != "Error occurred" || l[2].Error != `can't read "a.yml"` || l[2].Fields[0].Name != "providerName" {
		t.Fatalf("%+v", l[2])
	}
	if l[3].Level != "info" || l[3].Text != "Starting provider *file.Provider" || l[3].Time.IsZero() {
		t.Fatalf("%+v", l[3])
	}
	if l, _, _ := Tail(path, LogLevels["error"], "PROVIDERNAME=file", 10); len(l) != 1 || l[0].Text != "Error occurred" {
		t.Fatalf("%+v", l)
	}
	if l, more, _ := Tail(path, 0, "", 2); len(l) != 2 || !more {
		t.Fatal(l, more)
	}
}

func TestSummaryGroupsRepeatsAndCountsLevels(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traefik.log")
	again := "2026-12-30T12:0%d:00Z WRN Slow error=\"timeout\" n=%d\n"
	log := fmt.Sprintf(again, 1, 1) + fmt.Sprintf(again, 2, 2) + sampleLog + fmt.Sprintf(again, 3, 3)
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	l, counts, more, err := Summary(path, "warn", "", 10)
	if err != nil || more || len(l) != 2 || counts["warn"] != 2 || counts["error"] != 2 || counts["info"] != 1 {
		t.Fatal(l, counts, more, err)
	}
	if l[0].Times != 3 || l[0].Time.Minute() != 3 || l[0].Since.Minute() != 1 || l[1].Times != 1 {
		t.Fatalf("%+v", l)
	}
	if l, counts, more, _ := Summary(path, "", "", 1); len(l) != 1 || !more || l[0].Times != 3 || counts["error"] != 2 {
		t.Fatal(l, counts, more)
	}
}

func TestReadsAcmeErrorsAndMessagesThatStartOnTheNextLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traefik.log")
	log := `2026-12-30T13:00:00Z ERR Unable to obtain error="no: \"x\"" ACME CA=https://a/dir acmeCA=https://a/dir domains=["a.example"]` + "\n2026-12-30T13:00:01Z INF \nStats are off.\n\n"
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	l, _, err := Tail(path, 0, "", 10)
	if err != nil || len(l) != 2 || l[0].Text != "Stats are off." {
		t.Fatalf("%+v %v", l, err)
	}
	if l[1].Text != "Unable to obtain" || l[1].Error != `no: "x"` || len(l[1].Fields) != 2 {
		t.Fatalf("%+v", l[1])
	}
}

func TestTailReadsOnlyTheEndOfALargeLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traefik.log")
	line := "2026-12-30T13:00:00Z INF " + strings.Repeat("x", 200) + "\n"
	if err := os.WriteFile(path, []byte("2026-12-30T12:00:00Z ERR first\n"+strings.Repeat(line, 3*tailSize/len(line))), 0o600); err != nil {
		t.Fatal(err)
	}
	if l, _, err := Tail(path, LogLevels["error"], "", 10); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
	if l, more, err := Tail(path, 0, "", 5); err != nil || len(l) != 5 || !more {
		t.Fatal(l, more, err)
	}
}
