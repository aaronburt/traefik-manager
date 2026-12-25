package version

var Version = "dev"

const repository = "https://github.com/aaronburt/traefik-manager"

func Source() string {
	if Version == "dev" {
		return repository
	}
	return repository + "/tree/v" + Version
}
