package visits

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func entryLine(at time.Time, router, domain, address, path string, status int) string {
	return fmt.Sprintf(`{"ClientHost":%q,"RequestHost":%q,"RequestPath":%q,"RouterName":%q,"DownstreamStatus":%d,"StartUTC":%q,"request_User-Agent":"curl/8"}`+"\n",
		address, domain, path, router, status, at.Format(time.RFC3339Nano))
}

func add(t *testing.T, file, text string) {
	t.Helper()
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func TestReadsEachLineOnce(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "access.log")
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	r, err := Open(filepath.Join(dir, "visits.json"))
	if err != nil {
		t.Fatal(err)
	}
	r.Now = func() time.Time { return now }
	add(t, file, entryLine(now, "git@file", "Git.example.com", "6.6.6.6, 192.168.1.20", "/a?token=secret", 200)+
		entryLine(now.Add(-3*time.Hour), "git@file", "git.example.com", "203.0.113.7", "/.env", 404)+
		entryLine(now.Add(-8*24*time.Hour), "git@file", "git.example.com", "203.0.113.8", "/old", 200)+
		entryLine(now, "web-to-websecure@internal", "git.example.com", "203.0.113.9", "/", 301)+
		entryLine(now, "", "scanner.test", "203.0.113.9", "/", 404)+
		`{"RequestHost":"git.exa`)
	r.Collect(context.Background(), file, nil)
	r.Collect(context.Background(), file, nil)
	day := r.View(Periods["24h"], "", "git")
	if day.Domain != "git.example.com" || day.Route != "git" || day.Requests != 2 || day.Errors != 1 || len(day.Rows) != 2 {
		t.Fatalf("%+v", day)
	}
	for _, row := range day.Rows {
		if row.Address == "192.168.1.20" && (!row.Local || row.Paths[0].Path != "/a") {
			t.Fatalf("%+v", row)
		}
	}
	if hour := r.View(Periods["1h"], "", ""); hour.Requests != 1 {
		t.Fatalf("%+v", hour)
	}
	r.Flush()
	again, err := Open(filepath.Join(dir, "visits.json"))
	if err != nil {
		t.Fatal(err)
	}
	again.Now = r.Now
	again.Collect(context.Background(), file, nil)
	if n := again.View(Periods["7d"], "git.example.com", "").Requests; n != 2 {
		t.Fatal(n)
	}
}

func TestEmptiesTheLogDaily(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "access.log")
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	r, _ := Open(filepath.Join(dir, "visits.json"))
	r.Now = func() time.Time { return now }
	emptied := 0
	empty := func(context.Context) error { emptied++; return os.Truncate(file, 0) }
	add(t, file, entryLine(now, "a@file", "a.test", "10.0.0.1", "/", 200))
	r.Collect(context.Background(), file, empty)
	if emptied != 0 {
		t.Fatal("emptied too soon")
	}
	now = now.Add(25 * time.Hour)
	r.Collect(context.Background(), file, empty)
	add(t, file, entryLine(now, "a@file", "a.test", "10.0.0.1", "/", 200))
	r.Collect(context.Background(), file, empty)
	if n := r.View(Periods["7d"], "a.test", "").Requests; emptied != 1 || n != 2 {
		t.Fatal(emptied, n)
	}
}

func TestManyClientsAreCapped(t *testing.T) {
	r := &Recorder{Now: time.Now}
	now := time.Now().UTC()
	for i := range 3 * clients {
		r.take([]byte(entryLine(now, "a@file", fmt.Sprintf("%d.a.test", i), fmt.Sprint(i), "/", 200)), now)
	}
	for _, b := range r.d.Buckets {
		if len(b) > clients+102 {
			t.Fatal(len(b))
		}
	}
}
