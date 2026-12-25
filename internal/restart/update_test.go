package restart

import (
	"encoding/json"
	"testing"
)

func TestRecreatedKeepsWhatCameFromTheUser(t *testing.T) {
	var c container
	var old image
	decode := func(s string, v any) {
		if err := json.Unmarshal([]byte(s), v); err != nil {
			t.Fatal(err)
		}
	}
	decode(`{"Id":"0123456789abcdef","Config":{"Image":"app:1","Hostname":"0123456789ab","User":"5:5","Cmd":["run"],
		"Env":["PATH=/bin","MODE=x"],"Labels":{"org.opencontainers.image.version":"1.0","com.docker.compose.image":"sha256:old","mine":"y"}},
		"HostConfig":{"NetworkMode":"web","Binds":["data:/data:rw"]},
		"Mounts":[{"Type":"volume","Name":"data","Destination":"/data","RW":true},{"Type":"volume","Name":"abc","Destination":"/cache","RW":true}],
		"NetworkSettings":{"Networks":{"web":{"Aliases":["app","0123456789ab"],"IPAddress":"10.0.0.2","IPAMConfig":{"IPv4Address":"10.0.0.2"}}}}}`, &c)
	decode(`{"Config":{"User":"1000","Cmd":["run"],"Env":["PATH=/bin"],"Labels":{"org.opencontainers.image.version":"1.0"}}}`, &old)
	config, endpoints := recreated(c, old, "sha256:new")
	got, _ := json.Marshal(map[string]any{"config": config, "endpoints": endpoints})
	want := `{"config":{"Env":["MODE=x"],"HostConfig":{"Binds":["data:/data:rw","abc:/cache"],"NetworkMode":"web"},"Image":"app:1","Labels":{"com.docker.compose.image":"sha256:new","mine":"y"},"User":"5:5"},"endpoints":{"web":{"Aliases":["app"],"IPAMConfig":{"IPv4Address":"10.0.0.2"}}}}`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestSplitTag(t *testing.T) {
	for ref, want := range map[string][2]string{"traefik:v3.8": {"traefik", "v3.8"}, "traefik": {"traefik", "latest"}, "host:5000/a/b": {"host:5000/a/b", "latest"}} {
		if repo, tag := splitTag(ref); [2]string{repo, tag} != want {
			t.Error(ref, repo, tag)
		}
	}
}
