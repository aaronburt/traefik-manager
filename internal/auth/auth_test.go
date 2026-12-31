package auth

import (
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	h := Hash("correct horse battery")
	if !Verify(h, "correct horse battery") || Verify(h, "wrong") || Verify("", "no such person") || Verify("junk", "x") {
		t.Fatal("verify")
	}
}

func TestTOTP(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 20000000000: "353130"} {
		if got := Code(secret, time.Unix(at, 0)); got != want {
			t.Errorf("%d: %s", at, got)
		}
	}
	now := time.Unix(1111111109, 0)
	step, ok := CheckTOTP(secret, "081 804", 0, now)
	if !ok {
		t.Fatal("refused")
	}
	if _, ok := CheckTOTP(secret, "081804", step, now); ok {
		t.Fatal("a code worked twice")
	}
	if _, ok := CheckTOTP("", "000000", 0, now); ok {
		t.Fatal("an empty secret was accepted")
	}
}

func TestLimiter(t *testing.T) {
	now, window := time.Now(), 15*time.Minute
	l := NewLimiter()
	l.Now = func() time.Time { return now }
	a, b := Limit{"a", 5}, Limit{"b", 5}
	for range 5 {
		if _, wait := l.Take(window, a); wait != 0 {
			t.Fatal("stopped early")
		}
		now = now.Add(time.Minute)
	}
	if _, wait := l.Take(window, a, b); wait != 10*time.Minute {
		t.Fatal("limit", wait)
	}
	for range 20 {
		undo, wait := l.Take(window, b)
		if wait != 0 {
			t.Fatal("a right answer was counted")
		}
		undo()
	}
	now = now.Add(10 * time.Minute)
	if _, wait := l.Take(window, a); wait != 0 {
		t.Fatal("never ends")
	}
	if _, wait := l.Take(LongestWait, a); wait == 0 {
		t.Fatal("a longer wait was cut short")
	}
}

func TestLimiterCountsGuessesInFlight(t *testing.T) {
	l, in := NewLimiter(), make(chan bool, 50)
	for range 50 {
		go func() { _, wait := l.Take(time.Minute, Limit{"a", 5}); in <- wait == 0 }()
	}
	n := 0
	for range 50 {
		if <-in {
			n++
		}
	}
	if n != 5 {
		t.Fatal(n, "got in at once")
	}
}
