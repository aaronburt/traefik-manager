// Package version says which release this is and where its source code is.
package version

// Version is set by the image build. Releases have a number, such as 0.1.0.
var Version = "dev"

const repository = "https://github.com/aaronburt/traefik-manager"

// Source is the address of the code this was built from. The licence, AGPL-3.0,
// says that people who use a changed version over a network must be offered its
// code, so a fork that others use has to point this at its own.
func Source() string {
	if Version == "dev" {
		return repository
	}
	return repository + "/tree/v" + Version
}
