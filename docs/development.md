# Working on Traefik Manager

One program serves the web page (`web/`, plain HTML, CSS and JavaScript with no
build step) and the JSON [API](api.md) behind it.

The exception is the code editor, Monaco, in `web/editor`. The Docker build
bundles it. Without Docker, run `npm ci --ignore-scripts && npm run build` there
before `go build`; if you don't, the page falls back to plain text boxes. Phones
and tablets always get those, because Monaco doesn't support touch.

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

Every merge into `main` is a release. It runs CI, publishes both images as the
next version and as `latest`, and creates the tag and the release, with the
merged pull requests as its notes. The minor number goes up by one each time.
For a new major version, change the number in `.github/major` in a pull request.

If a release fails, run Actions, Release, Run workflow, or merge the fix, which
releases both.
