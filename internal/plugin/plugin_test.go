package plugin

import "testing"

func TestParse(t *testing.T) {
	got, err := Parse("oauth=http://oauth:9100, other=https://other/")
	if err != nil || len(got) != 2 || got[0] != (Plugin{"oauth", "http://oauth:9100"}) || got[1] != (Plugin{"other", "https://other"}) {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"oauth", "http://oauth:9100", "a=ftp://x", "A=http://x", "a=http://x,a=http://y", "a/b=http://x"} {
		if _, err := Parse(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
}
