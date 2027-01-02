package visits

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestRemembersRecentRequestsAcrossARestart(t *testing.T) {
	dir := t.TempDir()
	file, saved := filepath.Join(dir, "access.log"), filepath.Join(dir, "visits.json")
	now := time.Now().UTC()
	add(t, file, entryLine(now, "git@file", "Git.example.com", "192.168.1.20", "/a?token=secret", 200)+
		entryLine(now, "", "scanner.test", "203.0.113.9", "/.env", 404)+
		entryLine(now, "web-to-websecure@internal", "git.example.com", "203.0.113.9", "/", 301)+
		entryLine(now, "panel@file", "panel.example.com", "203.0.113.9", "/api/me", 200))
	for range 2 {
		r, err := Open(saved)
		if err != nil {
			t.Fatal(err)
		}
		r.Skip = func(q Request) bool { return q.Domain == "panel.example.com" }
		r.Collect(context.Background(), file, nil)
		r.Collect(context.Background(), file, nil)
		l, more, broken := r.Recent(0, "", 10)
		if len(l) != 2 || more || broken != "" || l[0].Domain != "scanner.test" || l[1].Path != "/a" || l[1].Route != "git" {
			t.Fatalf("%+v %v %q", l, more, broken)
		}
		if l, _, _ := r.Recent(400, "", 10); len(l) != 1 || l[0].Status != 404 {
			t.Fatalf("%+v", l)
		}
		if l, _, _ := r.Recent(0, "GIT.example", 10); len(l) != 1 {
			t.Fatalf("%+v", l)
		}
		if l, more, _ := r.Recent(0, "", 1); len(l) != 1 || !more {
			t.Fatal(l, more)
		}
		if l, counts, more, _ := r.Summary("refused", "", 10); len(l) != 1 || more || l[0].Status != 404 || counts["ok"] != 1 || counts["refused"] != 1 {
			t.Fatal(l, counts, more)
		}
		r.Flush()
	}
}

func TestForgetsTheOldestRequests(t *testing.T) {
	r := &Recorder{}
	line := []byte(entryLine(time.Now().UTC(), "git@file", "git.example.com", "192.168.1.20", "/", 200))
	for range 3 * remembered {
		r.remember(line)
	}
	if l, _, _ := r.Recent(0, "", 10*remembered); len(l) != remembered || len(r.recent) > 2*remembered {
		t.Fatal(len(l), len(r.recent))
	}
}
