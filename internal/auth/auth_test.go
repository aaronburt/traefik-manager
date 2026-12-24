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
	// RFC 6238, appendix B, cut to six digits.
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
	now := time.Now()
	l := NewLimiter()
	l.Now = func() time.Time { return now }
	for range 5 {
		l.Fail("a")
	}
	if l.Blocked("a", 5) == 0 || l.Blocked("b", 5) != 0 {
		t.Fatal("limit")
	}
	now = now.Add(window + time.Second)
	if l.Blocked("a", 5) != 0 {
		t.Fatal("never ends")
	}
}
