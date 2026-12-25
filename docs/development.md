# Working on Traefik Manager

One program serves the web page (`web/`, plain HTML, CSS and JavaScript with no
build step) and the JSON [API](api.md) behind it.

```sh
docker build --target test .
```

With Go installed, on Linux, this also tries it against a real Traefik. It uses
ports 18000, 18080 and 18443:

```sh
go test -tags live ./test -traefik v3.8
```

CI runs the tests on both architectures, and fails on known vulnerabilities:
[govulncheck](https://go.dev/doc/security/vuln/) for the Go code and
[Grype](https://github.com/anchore/grype) for the images. It also runs every
Monday. Dependabot opens a pull request each week for newer dependencies.

`third_party/ext` stands in for an empty module that Traefik never published.

When a new Traefik 3.x comes out, update the module and its `replace` lines in
`go.mod`, `LibraryMinor`, and `internal/traefik/since.json`, which lists the
release that added each setting:

```sh
go run ./tools/since DIR_3.0 DIR_3.1 ... # one unpacked Traefik module per release, writes since.json
```

## Releasing

Add a section on top of `CHANGELOG.md`, headed by the version, such as
`## 0.2.0`. Merging it into `main` runs CI, publishes both images, and creates
the tag and the release with that section as its notes. If that fails, fix the
cause and run Actions, Release, Run workflow.

A version such as `0.2.0-rc.1` is published as a pre-release, and leaves
`latest` and `0.2` alone.
