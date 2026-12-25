package version

import "strings"

var Version = "dev"

const repository = "https://github.com/aaronburt/traefik-manager"

func Source() string {
	if Version == "dev" {
		return repository
	}
	if commit, ok := strings.CutPrefix(Version, "sha-"); ok {
		return repository + "/tree/" + commit
	}
	return repository + "/tree/v" + Version
}
